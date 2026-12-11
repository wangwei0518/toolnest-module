package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestQQNotificationDelivery(t *testing.T) {
	for _, tc := range []struct {
		name, deliveries, want string
	}{
		{"success", `[{"channel":"qqbot","status":"success"}]`, "QQ Bot 文字测试已发送。"},
		{"failed", `[{"channel":"qqbot","status":"failed"}]`, "QQ Bot 投递失败，请查看通知中心的失败原因。"},
		{"skipped", `[{"channel":"qqbot","status":"skipped"}]`, "QQ Bot 渠道未启用，测试未发送。"},
		{"disabled", `[]`, "本次测试未投递，请检查平台通知系统和 QQ Bot 设置。"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/internal/modules/receipt-printer/notifications" || r.Header.Get("X-ToolNest-Internal-Token") != "test-token" {
					t.Error("invalid platform notification request")
				}
				var body struct{ Channels []string }
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Channels) != 1 || body.Channels[0] != "qqbot" {
					t.Error("test must target QQ Bot only")
				}
				_, _ = fmt.Fprintf(w, `{"deliveries":%s}`, tc.deliveries)
			}))
			defer platform.Close()
			recorder := httptest.NewRecorder()
			notificationTest(platform.URL, "test-token").ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/notifications/test", nil))
			var result map[string]string
			if err := json.NewDecoder(recorder.Body).Decode(&result); err != nil || result["message"] != tc.want {
				t.Fatalf("got %q, want %q", result["message"], tc.want)
			}
		})
	}
}
