package main

import (
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"testing"
	"time"
)

func TestAICacheAtQuarterBoundary(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*3600)
	now := time.Date(2026, 9, 30, 15, 59, 0, 0, time.UTC)
	st := &state{Cours: map[string]courCache{"2026-07": {LastRefreshedAt: nullable("old")}}}
	svc := service{store: readOnlyStore{st}, zone: zone, now: func() time.Time { return now }}
	for _, date := range []string{"2026-09-30", "2026-10-01"} {
		for _, name := range []string{"today", "weekly", "list"} {
			out, err := svc.aiRead(t.Context(), "1", name, ai.Query{})
			if err != nil || out["date"] != date || out["timezone"] != "UTC+8" || len(out["items"].([]ai.Result)) != 0 {
				t.Fatal(name, out, err)
			}
		}
		now = now.Add(time.Minute)
	}
}
func TestAISharedConflict(t *testing.T) {
	st := &state{Items: []animeItem{{listItem: listItem{ID: "one"}}}, Marks: map[string]string{"one": "ignored"}}
	svc := service{store: readOnlyStore{st}}
	cmd := ai.Command{Operation: "preview", Target: "shared", IDs: []string{"one", "one"}, Mark: "watching"}
	a, err := svc.aiMarks(t.Context(), "1", cmd)
	if err != nil || len(a["lines"].([]string)) != 2 || st.Marks["one"] != "ignored" {
		t.Fatal(a, err)
	}
	delete(st.Marks, "one")
	b, err := svc.aiMarks(t.Context(), "1", cmd)
	if err != nil || a["revision"] == b["revision"] {
		t.Fatal("missed shared state conflict")
	}
	cmd.IDs = []string{"absent"}
	if _, err := svc.aiMarks(t.Context(), "1", cmd); err == nil {
		t.Fatal("accepted unknown id")
	}
}
