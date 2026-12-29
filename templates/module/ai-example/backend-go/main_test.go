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
