// Example native runtime. No network calls, database or module writes.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/wangwei0518/toolnest-module/sdk/ai"
)

type query struct {
	Resource string `json:"resource_id"`
}

func items(_ context.Context, r ai.Reader, q query) (ai.Result, error) {
	if q.Resource == "" || !slices.Contains(r.IDs, q.Resource) {
		return nil, ai.ErrQuery
	}
	return ai.Result{"items": []ai.Result{{"id": q.Resource}}}, nil
}

func main() {
	token, id := os.Getenv("TOOLNEST_PLUGIN_TOKEN"), os.Getenv("TOOLNEST_PLUGIN_ID")
	if token == "" || id == "" {
		return
	}
	m := http.NewServeMux()
	ai.Register(m, token, id+".read", map[string]ai.Handler{"items_v1": ai.Bind(items)})
	ai.RegisterReadsV2(m, token, map[string]map[string]ai.Handler{id + ".read": {"items_page_v2": ai.Bind(itemsPage)}})
	m.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(ai.Result{"ready": true, "module_id": id, "release_id": os.Getenv("TOOLNEST_PLUGIN_RELEASE_ID")})
	})
	server := &http.Server{Addr: "127.0.0.1:" + os.Getenv("TOOLNEST_PLUGIN_PORT"), ReadHeaderTimeout: 5 * time.Second}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Toolnest-Internal-Token")), []byte(token)) != 1 {
			w.WriteHeader(401)
			return
		}
		m.ServeHTTP(w, r)
	})
	m.HandleFunc("POST /health/shutdown", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(204)
		go server.Shutdown(context.Background())
	})
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		panic(err)
	}
}

type pageQuery struct {
	query
	Limit  int    `json:"limit"`
	Cursor string `json:"cursor"`
}

func itemsPage(ctx context.Context, r ai.Reader, q pageQuery) (ai.Result, error) {
	if q.Limit < 1 || q.Limit > 100 || q.Cursor != "" {
		return nil, ai.ErrQuery
	}
	out, err := items(ctx, r, q.query)
	if err != nil {
		return nil, err
	}
	out["next_cursor"] = nil
	out["as_of"] = time.Now().UTC().Format(time.RFC3339)
	return out, nil
}
