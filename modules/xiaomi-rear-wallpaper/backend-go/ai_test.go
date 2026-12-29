package main

import (
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"testing"
)

func TestAIAssetBinding(t *testing.T) {
	id := "before"
	r := record{ID: "one", JobID: &id}
	sig := assetSignature("1", r, "preview", 100)
	if sig == assetSignature("2", r, "preview", 100) || sig == assetSignature("1", r, "export", 100) || sig == assetSignature("1", r, "preview", 101) {
		t.Fatal("unbound asset")
	}
	id = "after"
	if sig == assetSignature("1", r, "preview", 100) {
		t.Fatal("stale asset")
	}
}
func TestAIDecodingBudget(t *testing.T) {
	s := new(store)
	if _, e := s.aiRender(t.Context(), "1", ai.Command{Operation: "preview", Ref: "ref", Data: []byte("not a PNG"), Title: "test"}); e == nil {
		t.Fatal("invalid image accepted")
	}
}
