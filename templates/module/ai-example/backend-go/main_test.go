package main

import (
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"testing"
)

func TestResource(t *testing.T) {
	r := ai.Reader{IDs: []string{"demo"}}
	if _, e := items(t.Context(), r, query{"foreign"}); e == nil {
		t.Fatal("foreign resource")
	}
	if _, e := items(t.Context(), r, query{"demo"}); e != nil {
		t.Fatal(e)
	}
}

func TestPage(t *testing.T) {
	r := ai.Reader{IDs: []string{"demo"}}
	for _, in := range []pageQuery{{query{"demo"}, 0, ""}, {query{"demo"}, 101, ""}, {query{"foreign"}, 1, ""}, {query{"demo"}, 1, "other"}} {
		if _, err := itemsPage(t.Context(), r, in); err == nil {
			t.Fatal(in)
		}
	}
	out, err := itemsPage(t.Context(), r, pageQuery{query{"demo"}, 1, ""})
	if err != nil || out["as_of"] == nil || out["next_cursor"] != nil {
		t.Fatal(out, err)
	}
}
