package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvocation(t *testing.T) {
	t.Setenv("TOOLNEST_PLUGIN_AI_TOKEN", "private")
	t.Setenv("TOOLNEST_PLUGIN_RELEASE_ID", "v1")
	mux := http.NewServeMux()
	Register(mux, "internal", "demo.read", map[string]Handler{
		"list_v1": Bind(func(ctx context.Context, r Reader, _ struct{}) (Result, error) {
			return Result{"items": r.IDs}, nil
		}),
	})
	const body = `{"handler":"list_v1","arguments":{},"actor":{"id":1,"admin":true},"scope":"demo.read","resource_ids":["one"],"expected_release":"v1","contract_version":1,"request_id":"abc"}`
	for _, tc := range []struct {
		internal, secret, old, next string
		want                        int
	}{
		{"internal", "private", "", "", 200},
		{"internal", "", "", "", 401},
		{"", "private", "", "", 401},
		{"internal", "private", "true", "false", 403},
		{"internal", "private", "list_v1", "other", 403},
		{"internal", "private", "demo.read", "demo.write", 403},
		{"internal", "private", `"v1"`, `"v2"`, 403},
		{"internal", "private", "[\"one\"]", "[]", 403},
		{"internal", "private", "{}", `{"path":"/settings"}`, 422},
	} {
		req := httptest.NewRequest("POST", Path, strings.NewReader(strings.Replace(body, tc.old, tc.next, 1)))
		req.Header.Set("X-Toolnest-Internal-Token", tc.internal)
		req.Header.Set("X-Toolnest-AI-Token", tc.secret)
		req.Header.Set("X-Toolnest-User-Is-Admin", "true")
		req.Header.Set("X-Toolnest-User-Id", "1")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("case %s: %d", tc.old, w.Code)
		}
	}
}
