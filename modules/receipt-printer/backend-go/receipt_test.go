package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDraft(t *testing.T) {
	dir := t.TempDir()
	c := draftCommand{receipt: receipt{1, "咖啡店", "CNY", []line{{"拿铁", 3, 1010}, {"茶", 2, 1}}}, Target: "1", Operation: "preview"}
	p, e := c.apply(dir, "1")
	if e != nil {
		t.Fatal(e)
	}
	c.Operation = "execute"
	c.Deadline = time.Now().Unix() + 60
	c.Invocation = "i"
	c.Plan = "p"
	c.Revision = p["revision"].(string)
	c.Items[0].Price++
	if _, e = c.apply(dir, "1"); e == nil {
		t.Fatal("price changed")
	}
	c.Items[0].Price--
	if _, e = c.apply(dir, "2"); e == nil {
		t.Fatal("owner")
	}
	out, e := c.apply(dir, "1")
	if e != nil {
		t.Fatal(e)
	}
	again, e := c.apply(dir, "1")
	if e != nil || again["draft_id"] != out["draft_id"] || again["printed"] != false {
		t.Fatal("replay")
	}
	m := http.NewServeMux()
	registerReceipts(m, "token", dir)
	for _, user := range []string{"", "2", "1"} {
		req := httptest.NewRequest("GET", "/drafts/"+out["draft_id"].(string), nil)
		req.Header.Set("X-Toolnest-User-Id", user)
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)
		if user != "1" {
			if w.Code != 404 {
				t.Fatal("disclosure")
			}
			continue
		}
		var d draft
		if json.Unmarshal(w.Body.Bytes(), &d) != nil || d.Total != 3032 || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(w.Body.String())
		}
	}
}
func TestInvalidReceipts(t *testing.T) {
	for _, v := range []receipt{{1, "A", "EUR", []line{{"a", 1, 1}}}, {1, "a\nb", "CNY", []line{{"a", 1, 1}}}, {1, "shop", "CNY", nil}, {1, "shop", "CNY", []line{{"x", 1000, 1}}}, {1, "shop", "CNY", []line{{"x", 1, -1}}}, {1, "shop", "CNY", []line{{"x", 1, 1 << 61}}}} {
		if _, e := v.validate(); e == nil {
			t.Fatal("invalid receipt")
		}
	}
}
