package ai

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const UploadPath = "/_toolnest/ai/v2/upload"

// Upload metadata travels separately from the body. Neither filenames nor
// client-supplied paths are ever used for staging.
type Upload struct {
	Publish    bool   `json:"publish,omitempty"`
	Ticket     string `json:"ticket_id,omitempty"`
	Node       string `json:"node_id,omitempty"`
	Field      string `json:"field_id,omitempty"`
	Expected   string `json:"expected_revision,omitempty"`
	Invocation string `json:"invocation_id"`
	Plan       string `json:"plan_id"`
	Deadline   int64  `json:"deadline"`
	Revision   string `json:"revision"`
	Operation  string `json:"operation"`
	Title      string `json:"title"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Digest     string `json:"sha256"`
	Minutes    int64  `json:"duration_minutes"`
	Grants     int64  `json:"max_grants"`
}

func RegisterUpload(mux *http.ServeMux, internal, scope string, limit func() int64, apply WriteBusiness) {
	secret, release := os.Getenv("TOOLNEST_PLUGIN_AI_TOKEN"), os.Getenv("TOOLNEST_PLUGIN_RELEASE_ID")
	mux.HandleFunc("POST "+UploadPath, func(w http.ResponseWriter, r *http.Request) {
		if !matches(r.Header, "X-Toolnest-Internal-Token", internal) || !matches(r.Header, "X-Toolnest-AI-Token", secret) {
			w.WriteHeader(401)
			return
		}
		var c call
		var u Upload
		raw := r.Header.Get("X-Toolnest-Upload")
		if len(raw) > 8192 || len(r.Header.Values("X-Toolnest-Upload")) != 1 {
			w.WriteHeader(400)
			return
		}
		meta, err := base64.RawURLEncoding.Strict().DecodeString(raw)
		if err != nil || decode(bytes.NewReader(meta), &c) != nil || decode(bytes.NewReader(c.Arguments), &u) != nil {
			w.WriteHeader(400)
			return
		}
		owner := strconv.FormatInt(c.Actor.ID, 10)
		target, handler := owner, "upload_v2"
		if scope == "python.packages.upload" && len(c.IDs) == 1 {
			target, handler = c.IDs[0], "package_upload_v2"
		}
		if scope == "workflow.attachments.create" && len(c.IDs) == 1 {
			target, handler = c.IDs[0], "attach_v2"
		}
		if c.Version != 2 || c.Scope != scope || c.Handler != handler || c.Request == "" || release == "" || c.Release != release || !c.Actor.Admin || c.Actor.ID < 1 || len(c.IDs) != 1 || c.IDs[0] != target || target == "" || !matches(r.Header, "X-Toolnest-User-Id", owner) || !matches(r.Header, "X-Toolnest-User-Is-Admin", "true") {
			w.WriteHeader(403)
			return
		}
		if u.Publish && scope != "transfer.drafts.create" || u.Plan == "" || u.Invocation == "" || u.Deadline <= time.Now().Unix() || u.Operation != "preview" && u.Operation != "execute" && u.Operation != "receipt" || u.Operation == "execute" && u.Revision == "" {
			w.WriteHeader(422)
			return
		}
		cmd := Command{Target: target, Ticket: u.Ticket, Node: u.Node, Field: u.Field, Expected: u.Expected, Ref: u.Plan, Plan: u.Plan, Invocation: u.Invocation, Operation: u.Operation, Revision: u.Revision, Deadline: u.Deadline, Title: u.Title, Minutes: u.Minutes, Grants: u.Grants, Name: u.Name, Size: u.Size, Digest: u.Digest}
		cmd.Publish = u.Publish
		if u.Operation != "receipt" {
			if _, err := hex.DecodeString(u.Digest); len(u.Digest) != 64 || err != nil || u.Size < 1 || u.Size > limit() || strings.TrimSpace(u.Name) == "" || u.Name == "." || u.Name == ".." || len(u.Name) > 180 || strings.ContainsAny(u.Name, "/\\\r\n\x00") {
				w.WriteHeader(422)
				return
			}
			if r.ContentLength != u.Size || !matches(r.Header, "Content-Type", "application/octet-stream") {
				w.WriteHeader(400)
				return
			}
			file, err := os.CreateTemp("", "toolnest-upload-*")
			if err != nil {
				w.WriteHeader(503)
				return
			}
			defer os.Remove(file.Name())
			defer file.Close()
			h := sha256.New()
			n, err := io.Copy(io.MultiWriter(file, h), http.MaxBytesReader(w, r.Body, u.Size))
			if err != nil || n != u.Size || fmt.Sprintf("%x", h.Sum(nil)) != u.Digest {
				w.WriteHeader(422)
				return
			}
			if _, err := file.Seek(0, io.SeekStart); err != nil {
				w.WriteHeader(503)
				return
			}
			cmd.Stream = file
		} else if r.ContentLength != 0 {
			w.WriteHeader(400)
			return
		}
		out, err := apply(r.Context(), owner, cmd)
		body, e := json.Marshal(out)
		if err != nil || e != nil || out == nil || len(body) > 64<<10 {
			w.WriteHeader(422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	})
}
