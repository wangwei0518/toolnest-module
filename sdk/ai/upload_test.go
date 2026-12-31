package ai

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestUploadIsolation(t *testing.T) {
	t.Setenv("TOOLNEST_PLUGIN_AI_TOKEN", "secret")
	t.Setenv("TOOLNEST_PLUGIN_RELEASE_ID", "r")
	mux := http.NewServeMux()
	calls := 0
	RegisterUpload(mux, "internal", "transfer.drafts.create", func() int64 { return 4 }, func(_ context.Context, owner string, c Command) (Result, error) {
		data, err := io.ReadAll(c.Stream)
		if err != nil || string(data) != "test" || owner != "1" || c.Plan != "p" {
			t.Fatal("bad binding")
		}
		calls++
		return Result{"status": "succeeded"}, nil
	})
	for _, tc := range []struct {
		change string
		code   int
	}{{"", 200}, {"secret", 401}, {"owner", 403}, {"release", 403}, {"scope", 403}, {"hash", 422}, {"deadline", 422}, {"path", 422}, {"length", 400}, {"quota", 422}} {
		t.Run(tc.change, func(t *testing.T) {
			u := Upload{Plan: "p", Invocation: "i", Deadline: time.Now().Unix() + 60, Operation: "execute", Revision: "rev", Name: "test.txt", Digest: fmt.Sprintf("%x", sha256.Sum256([]byte("test"))), Size: 4}
			c := call{Version: 2, Release: "r", Request: "req", Scope: "transfer.drafts.create", Handler: "upload_v2", IDs: []string{"1"}}
			c.Actor.Admin = true
			c.Actor.ID = 1
			r := httptest.NewRequest("POST", UploadPath, strings.NewReader("test"))
			r.Header.Set("X-Toolnest-Internal-Token", "internal")
			r.Header.Set("X-Toolnest-AI-Token", "secret")
			r.Header.Set("X-Toolnest-User-Id", "1")
			r.Header.Set("X-Toolnest-User-Is-Admin", "true")
			r.Header.Set("Content-Type", "application/octet-stream")
			switch tc.change {
			case "secret":
				r.Header.Del("X-Toolnest-AI-Token")
			case "owner":
				c.IDs[0] = "2"
			case "release":
				c.Release = "other"
			case "scope":
				c.Scope = "transfer.publish"
			case "hash":
				u.Digest = strings.Repeat("0", 64)
			case "deadline":
				u.Deadline = 1
			case "path":
				u.Name = "../file"
			case "length":
				r.ContentLength = -1
			case "quota":
				u.Size = 5
			}
			c.Arguments, _ = json.Marshal(u)
			raw, _ := json.Marshal(c)
			r.Header.Set("X-Toolnest-Upload", base64.RawURLEncoding.EncodeToString(raw))
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.code {
				t.Fatalf("got %d", w.Code)
			}
		})
	}
	if calls != 1 {
		t.Fatalf("%d calls", calls)
	}
}
