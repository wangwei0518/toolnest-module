package main

import (
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
)

func TestAIReceiptAtomicity(t *testing.T) {
	url := os.Getenv("TOOLNEST_WORKFLOW_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx := t.Context()
	schema := "ai_receipt_" + newID()
	repo, err := openRepository(ctx, url, schema, t.TempDir(), 4, historyLimits{100, 100, 100})
	if err != nil {
		t.Fatal(err)
	}
	defer repo.pool.Close()
	defer repo.pool.Exec(ctx, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
	w := defaultWorkflow("测试", "", nil, "now", true)
	v := publishedVersion(w)
	formFields(asRecords(v["nodes"])[0])[0]["type"] = "number"
	if err = repo.update(ctx, func(s *workflowState) error { s.entities["workflows"] = []record{w}; return nil }); err != nil {
		t.Fatal(err)
	}
	wid := stringValue(w["id"])
	actor := ai.Reader{ActorID: 1, Scope: "workflow.draft.write", IDs: []string{wid}}
	n := int64(500)
	in := ruleInput{Operation: "execute", Invocation: "one", Plan: "plan", Deadline: time.Now().Unix() + 60, Workflow: wid, Version: stringValue(v["id"]), Edge: stringValue(asRecords(v["edges"])[0]["id"]), Field: "context", Threshold: &n, Revision: fingerprint(w)}
	// Force the last statement to fail, after graph persistence was attempted.
	if _, err = repo.pool.Exec(ctx, "ALTER TABLE workflow_ai_receipts ADD CONSTRAINT reject_receipt CHECK (false)"); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.workflowAI(ctx, actor, in); err == nil {
		t.Fatal("expected receipt failure")
	}
	if _, err = repo.pool.Exec(ctx, "ALTER TABLE workflow_ai_receipts DROP CONSTRAINT reject_receipt"); err != nil {
		t.Fatal(err)
	}
	check, err := repo.workflowAI(ctx, actor, ruleInput{Operation: "get", Workflow: wid})
	if err != nil || check["revision"] != in.Revision {
		t.Fatal("partial graph persisted", err)
	}
	results := make(chan ai.Result, 8)
	for range 8 {
		go func() { out, _ := repo.workflowAI(ctx, actor, in); results <- out }()
	}
	var id any
	for range 8 {
		out := <-results
		if out["status"] != "succeeded" || id != nil && out["version_id"] != id {
			t.Fatal("duplicate submission", out)
		}
		id = out["version_id"]
	}
	n = 600
	if _, err = repo.workflowAI(ctx, actor, in); err == nil {
		t.Fatal("same invocation accepted new arguments")
	}
	actor.IDs = []string{"another"}
	if _, err = repo.workflowAI(ctx, actor, in); err == nil {
		t.Fatal("cross-workflow receipt")
	}
}
