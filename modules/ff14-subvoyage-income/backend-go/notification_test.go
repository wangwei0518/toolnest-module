package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNotificationScheduling(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.db.Close() }()
	token, hash, err := newToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.Exec("INSERT INTO webhook(id,token) VALUES(1,?)", hash[:]); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 26, 13, 0, 0, 0, beijing)
	settings, err := readNoticeSettings(ctx, db.db)
	if err != nil || settings.Income.Enabled || settings.Return.Enabled || settings.MergeMinutes != 15 {
		t.Fatalf("unexpected defaults: %+v %v", settings, err)
	}
	settings.Income.Enabled, settings.Return.Enabled = true, true
	if err := db.updateNoticeSettings(ctx, settings, now); err != nil {
		t.Fatal(err)
	}
	timestamp := func(minutes int) *int64 { value := now.Add(time.Duration(minutes) * time.Minute).Unix(); return &value }
	send := func(r snapshot, want string) {
		t.Helper()
		got, err := db.saveReport(ctx, token, r, now)
		if err != nil || got != want {
			t.Fatalf("save report: got %q, %v; want %q", got, err, want)
		}
	}
	claim := func(minutes int, kind noticeKind, contains string) *noticeJob {
		t.Helper()
		job, err := db.claimNotice(ctx, now.Add(time.Duration(minutes)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		if kind == "" {
			if job != nil {
				t.Fatalf("unexpected notification: %+v", job)
			}
			return nil
		}
		if job == nil || job.kind != kind || job.renderError != nil || !strings.Contains(job.message.Body, contains) {
			t.Fatalf("unexpected notice: %+v", job)
		}
		if err := db.finishNotice(ctx, job.id, "processed", ""); err != nil {
			t.Fatal(err)
		}
		return job
	}
	original := snapshot{CompanyID: "101", Date: "2026-11-26", GeneratedAt: now, Items: []item{},
		Vessels: []vessel{
			{Slot: 1, Name: "苍蓝号", Next: timestamp(60)}, {Slot: 2, Name: "深渊号", Next: timestamp(70)},
			{Slot: 3, Name: "潮影号", Next: timestamp(75)}, {Slot: 4, Name: "极光号", Next: timestamp(76)},
		}}
	send(original, "accepted")
	claim(0, "", "")
	report := original
	report.GeneratedAt = now.Add(time.Second)
	price := int64(500)
	report.Total = 1000
	report.Items = []item{{ID: 2, Name: "海底晶簇", Quantity: 1, Price: &price, Subtotal: &price},
		{ID: 1, Name: "珊瑚", Quantity: 1, Price: &price, Subtotal: &price}}
	report.Vessels = nil
	send(report, "accepted")
	send(report, "duplicate")
	send(original, "stale")
	report.GeneratedAt = now.Add(2 * time.Second)
	report.Items[0], report.Items[1] = report.Items[1], report.Items[0]
	send(report, "accepted")
	claim(0, incomeNotice, "+1,000 Gil")
	claim(0, "", "")
	report.Total = 500
	report.Items = report.Items[:1]
	report.GeneratedAt = now.Add(3 * time.Second)
	send(report, "accepted")
	claim(0, incomeNotice, "-500 Gil")
	other := original
	other.CompanyID = "202"
	other.Vessels = []vessel{{Slot: 1, Name: "另一部队", Next: timestamp(61)}}
	send(other, "accepted")
	claim(74, "", "")
	if err := db.db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	job := claim(75, returnNotice, "潮影号")
	if strings.Contains(job.message.Body, "极光号") || strings.Contains(job.message.Body, "另一部队") {
		t.Fatalf("unexpected merged voyage: %+v", job)
	}
	claim(76, returnNotice, "另一部队")
	claim(90, "", "")
	claim(91, returnNotice, "极光号")
	claim(92, "", "")

	// The first report for a new income date has no baseline, even when yesterday has data.
	report.Date = "2026-11-27"
	report.GeneratedAt = now.AddDate(0, 0, 1)
	report.Total = 1400
	lowPrice, highSubtotal := int64(300), int64(900)
	report.Items = []item{
		{ID: 1, Name: "珊瑚", Quantity: 1, Price: &price, Subtotal: &price},
		{ID: 2, Name: "未知道具", Quantity: 1},
		{ID: 3, Name: "海底晶簇", Quantity: 3, Price: &lowPrice, Subtotal: &highSubtotal},
	}
	send(report, "accepted")
	job = claim(24*60, incomeNotice, "较上次快照 **— Gil**")
	body := job.message.Body
	high := strings.Index(body, "海底晶簇")
	low := strings.Index(body, "珊瑚")
	unpriced := strings.Index(body, "未知道具")
	if high < 0 || low <= high || unpriced <= low {
		t.Fatalf("expected items ordered by total value with unpriced items last: %s", body)
	}
	report.GeneratedAt = report.GeneratedAt.Add(time.Minute)
	report.Total = 2300
	newSubtotal := 2 * highSubtotal
	report.Items[2].Quantity = 6
	report.Items[2].Subtotal = &newSubtotal
	send(report, "accepted")
	claim(24*60+1, incomeNotice, "较上次快照 **+900 Gil**")
	claim(24*60+1, "", "")
}

func TestNotificationVoyageChangesAndRecovery(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	token, hash, err := newToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.Exec("INSERT INTO webhook(id,token) VALUES(1,?)", hash[:]); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 26, 13, 0, 0, 0, beijing)
	first, later, expired := now.Unix()+60, now.Unix()+120, now.Unix()+3600
	save := func(r snapshot) {
		t.Helper()
		if _, err := db.saveReport(ctx, token, r, now); err != nil {
			t.Fatal(err)
		}
	}
	original := snapshot{CompanyID: "101", Date: "2026-11-26", GeneratedAt: now, Items: []item{},
		Vessels: []vessel{{Slot: 1, Next: &first}, {Slot: 2, Next: &first}, {Slot: 3, Next: &expired}}}
	save(original) // Seed from a fleet that existed before notifications were enabled.
	settings := defaultNoticeSettings()
	settings.Return.Enabled = true
	settings.MergeMinutes = 0
	if err := db.updateNoticeSettings(ctx, settings, now); err != nil {
		t.Fatal(err)
	}
	revised := original
	revised.GeneratedAt = now.Add(time.Second)
	revised.Vessels = []vessel{{Slot: 1, Next: &later}, {Slot: 2, Next: &later}, {Slot: 3, Next: &expired}, {Slot: 4, Next: &first}}
	save(revised)
	cleared := revised
	cleared.GeneratedAt = now.Add(2 * time.Second)
	cleared.Vessels = []vessel{{Slot: 1, Next: &later}, {Slot: 2, Next: &later}, {Slot: 3, Next: &expired}, {Slot: 4}}
	save(cleared)
	if job, err := db.claimNotice(ctx, now.Add(90*time.Second)); job != nil || err != nil {
		t.Fatalf("old and cleared ETA must be cancelled: %+v %v", job, err)
	}
	// The two equally timed vessels must produce distinct jobs when the window is zero.
	job, err := db.claimNotice(ctx, now.Add(5*time.Minute))
	if err != nil || job == nil || !strings.Contains(job.message.Title, "1 艘") {
		t.Fatalf("first voyage: %+v %v", job, err)
	}
	if err := db.recoverNotices(ctx); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := db.db.QueryRow("SELECT state FROM notification_outbox WHERE id=?", job.id).Scan(&state); err != nil || state != "unknown" {
		t.Fatalf("interrupted send must remain unknown: %q %v", state, err)
	}
	second, err := db.claimNotice(ctx, now.Add(5*time.Minute))
	if err != nil || second == nil || second.id == job.id || !strings.Contains(second.message.Title, "1 艘") {
		t.Fatalf("second voyage: %+v %v", second, err)
	}
	if stale, err := db.claimNotice(ctx, now.Add(26*time.Hour)); stale != nil || err != nil {
		t.Fatalf("an expired voyage must not dispatch: %+v %v", stale, err)
	}
	settings.Return.Enabled = false
	if err := db.updateNoticeSettings(ctx, settings, now); err != nil {
		t.Fatal(err)
	}
}

func TestNotificationDraftThroughRoutes(t *testing.T) {
	db, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.db.Close()
	var message map[string]string
	var requests int
	deliveryCode := http.StatusOK
	sdk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/api/v1/internal/modules/ff14-subvoyage-income/notifications" ||
			r.Header.Get("X-ToolNest-Internal-Token") != "internal" {
			t.Errorf("incorrect SDK endpoint or authentication")
		}
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			t.Error(err)
		}
		if _, ok := message["channels"]; ok {
			t.Error("should inherit platform default channels")
		}
		w.WriteHeader(deliveryCode)
		if deliveryCode == http.StatusOK {
			_, _ = io.WriteString(w, `{"notification_id":"test", "deliveries":[{"channel":"web_internal","status":"sent"},{"channel":"email","status":"failed"}]}`)
		}
	}))
	defer sdk.Close()
	s := &server{store: db, token: "internal", now: time.Now, notifier: newNoticeClient(sdk.URL+"/api/v1", noticeModuleID, "internal")}
	handler := s.routes()
	call := func(path, data string, admin bool, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/notification-settings/"+path, strings.NewReader(data))
		req.Header.Set("X-ToolNest-Internal-Token", "internal")
		if admin {
			req.Header.Set("X-ToolNest-User-Is-Admin", "true")
		}
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s: got HTTP %d %s", path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	payload := `{"kind":"return","template":{"title":"{{companyName}}","body":"**{{vesselCount}} 艘**\n\n{{vesselList}}"}}`
	call("test", payload, false, 403)
	call("preview", strings.Replace(payload, "companyName", "unknown", 1), true, 400)
	if body := call("preview", payload, true, 200); !strings.Contains(body, "深渊号") || requests != 0 {
		t.Fatalf("preview should render without sending: %s", body)
	}
	if body := call("test", payload, true, 200); !strings.Contains(body, "failed") || requests != 1 ||
		!strings.HasPrefix(message["title"], "【测试】") || message["event_type"] != "subvoyage.return.test" {
		t.Fatalf("unexpected test notification: %s %+v", body, message)
	}
	deliveryCode = http.StatusBadGateway
	if body := call("test", payload, true, 200); !strings.Contains(body, `"state":"unknown"`) {
		t.Fatal(body)
	}
	var pending int
	if err := db.db.QueryRow("SELECT COUNT(*) FROM notification_outbox").Scan(&pending); err != nil || pending > 0 {
		t.Fatalf("draft endpoint should not queue notifications: %d %v", pending, err)
	}
}

func TestNotificationTemplateEscapesSnapshotNames(t *testing.T) {
	name := "[链接](https://example.com)"
	values := noticeCompany("101", "", profile{Name: &name})
	message, err := renderNotice(noticeTemplate{Title: "{{companyName}}", Body: "{{companyName}}"}, values)
	if err != nil || message.Title != name || !strings.HasPrefix(message.Body, `\[链接\]\(`) {
		t.Fatalf("unexpected rendering: %+v %v", message, err)
	}
}
