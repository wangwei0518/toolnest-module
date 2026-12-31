package main

import (
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"testing"
	"time"
)

func TestAICalendar(t *testing.T) {
	s, p := runtimeFixture(time.Now)
	c := courAt(time.Now().UTC())
	r := ai.Reader{ActorID: 1}
	q := ai.Request{Operation: "read", Target: "shared", Input: ai.Result{"year": float64(c.Year), "month": float64(c.Month)}}
	for _, i := range []int{1, 2} {
		if _, err := s.calendarAction(t.Context(), r, calendarActions[i], q); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.cours) > 0 {
		t.Fatal("implicit refresh")
	}
	for _, i := range []int{3, 4} {
		spec := calendarActions[i]
		q.Plan = spec.Name
		q.Invocation = spec.Name
		q.Operation = "preview"
		out, e := s.calendarAction(t.Context(), r, spec, q)
		if e != nil || len(p.cours) > i-3 {
			t.Fatal(e)
		}
		q.Operation = "execute"
		q.Revision = out["revision"].(string)
		q.Deadline = time.Now().Unix() + 30
		for range 2 {
			res, e := s.calendarAction(t.Context(), r, spec, q)
			if e != nil || res["status"] != "succeeded" {
				t.Fatal(res, e)
			}
		}
		if len(p.cours) != i-2 {
			t.Fatal("refresh count", len(p.cours))
		}
	}
}
