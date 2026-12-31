// Package ai provides the private ToolNest AI APIs.
package ai

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
)

const Path = "/_toolnest/ai/v1/invoke"
const ReadPathV2 = "/_toolnest/ai/v2/read"
const ActionPathV2 = "/_toolnest/ai/v2/action"

var ErrQuery = errors.New("invalid or unavailable")

type Result = map[string]any
type call struct {
	Handler   string          `json:"handler"`
	Arguments json.RawMessage `json:"arguments"`
	Actor     struct {
		ID    int64 `json:"id"`
		Admin bool  `json:"admin"`
	} `json:"actor"`
	Scope   string   `json:"scope"`
	IDs     []string `json:"resource_ids"`
	Request string   `json:"request_id"`
	Release string   `json:"expected_release"`
	Version int      `json:"contract_version"`
}

type Reader struct {
	mux     http.Handler
	IDs     []string
	ActorID int64
	Scope   string
}
type Handler func(context.Context, Reader, json.RawMessage) (Result, error)

func Bind[T any](fn func(context.Context, Reader, T) (Result, error)) Handler {
	return func(ctx context.Context, r Reader, raw json.RawMessage) (Result, error) {
		var args T
		if len(raw) == 0 || raw[0] != '{' || decode(bytes.NewReader(raw), &args) != nil {
			return nil, ErrQuery
		}
		return fn(ctx, r, args)
	}
}
func decode(src io.Reader, v any) error {
	d := json.NewDecoder(src)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return ErrQuery
	}
	return nil
}
func matches(h http.Header, key, secret string) bool {
	return secret != "" && len(h.Values(key)) == 1 && subtle.ConstantTimeCompare([]byte(h.Get(key)), []byte(secret)) == 1
}

// Register installs exactly one private endpoint. The outer module middleware
// remains in place. No browser credentials or request headers reach readers.
func Register(mux *http.ServeMux, internal, scope string, handlers map[string]Handler) {
	RegisterScopes(mux, internal, map[string]map[string]Handler{scope: handlers})
}

func RegisterScopes(mux *http.ServeMux, internal string, scopes map[string]map[string]Handler) {
	registerRPC(mux, internal, Path, 1, scopes)
}

// RegisterReadsV2 has no execution or approval endpoint. Keep state-changing
// handlers on their dedicated routes.
func RegisterReadsV2(mux *http.ServeMux, internal string, scopes map[string]map[string]Handler) {
	registerRPC(mux, internal, ReadPathV2, 2, scopes)
}

// Only the host can request an approved execution or look up its receipt.
func RegisterActionsV2(mux *http.ServeMux, internal string, scopes map[string]map[string]Handler) {
	registerRPC(mux, internal, ActionPathV2, 2, scopes)
}

func registerRPC(mux *http.ServeMux, internal, path string, version int, scopes map[string]map[string]Handler) {
	secret, release := os.Getenv("TOOLNEST_PLUGIN_AI_TOKEN"), os.Getenv("TOOLNEST_PLUGIN_RELEASE_ID")
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		if !matches(r.Header, "X-Toolnest-Internal-Token", internal) || !matches(r.Header, "X-Toolnest-AI-Token", secret) {
			w.WriteHeader(401)
			return
		}
		var c call
		limit := int64(128 << 10)
		if scopes["transfer.publish"] != nil || scopes["wallpaper.write"] != nil {
			limit = 9 << 20
		}
		if decode(http.MaxBytesReader(w, r.Body, limit), &c) != nil || c.Actor.ID < 1 || !c.Actor.Admin ||
			!matches(r.Header, "X-Toolnest-User-Id", strconv.FormatInt(c.Actor.ID, 10)) || !matches(r.Header, "X-Toolnest-User-Is-Admin", "true") ||
			c.Request == "" || c.Version != version || release == "" || c.Release != release ||
			len(c.IDs) == 0 || len(c.IDs) > 100 || slices.Contains(c.IDs, "") || scopes[c.Scope][c.Handler] == nil {
			w.WriteHeader(403)
			return
		}
		result, err := scopes[c.Scope][c.Handler](r.Context(), Reader{mux, c.IDs, c.Actor.ID, c.Scope}, c.Arguments)
		data, e := json.Marshal(result)
		if err != nil || e != nil || result == nil || len(data) > 64<<10 {
			w.WriteHeader(422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	})
}

// Get runs a compiled local GET handler in-process. Only handlers select a
// route. The wire protocol never accepts URLs, HTTP methods or headers.
func (r Reader) Get(ctx context.Context, path string, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
	if err != nil {
		return err
	}
	req.URL.Path, req.URL.RawQuery = path, q.Encode()
	reply := &response{header: make(http.Header)}
	r.mux.ServeHTTP(reply, req)
	if reply.code != 200 || reply.overflow {
		return ErrQuery
	}
	return json.Unmarshal(reply.buf.Bytes(), out)
}

type response struct {
	header   http.Header
	code     int
	buf      bytes.Buffer
	overflow bool
}

func (w *response) Header() http.Header { return w.header }
func (w *response) WriteHeader(status int) {
	if w.code == 0 {
		w.code = status
	}
}
func (w *response) Write(p []byte) (int, error) {
	w.WriteHeader(200)
	if w.buf.Len()+len(p) > 4<<20 {
		w.overflow = true
		return 0, ErrQuery
	}
	return w.buf.Write(p)
}
