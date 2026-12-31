package main

import (
	"crypto/sha256"
	"fmt"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"net/http"
	"testing"
	"time"
)

func TestAIUploadAndPublishUseOnePlan(t *testing.T) {
	a, _ := testAPI(t)
	ctx := t.Context()
	mux := a.handler().(*http.ServeMux)
	c := ai.Command{
		Publish: true, Operation: "preview", Title: "report", Target: "1", Invocation: "combined",
		Name: "report.txt", Data: []byte("report"), Size: 6, Minutes: 60, Grants: 2,
		Deadline: time.Now().Unix() + 60,
	}
	c.Digest = fmt.Sprintf("%x", sha256.Sum256(c.Data))
	preview, err := a.aiPrepare(ctx, mux, "1", c)
	if err != nil {
		t.Fatal(err)
	}
	c.Operation = "execute"
	c.Revision = preview["revision"].(string)
	c.Publish = false
	if res, err := a.aiPrepare(ctx, mux, "1", c); err != nil || res["status"] != "revision_conflict" {
		t.Fatal(res, err)
	}
	c.Publish = true
	out, err := a.aiPrepare(ctx, mux, "1", c)
	if err != nil {
		t.Fatal(err)
	}
	var state, published string
	err = a.store.db.QueryRowContext(ctx, `SELECT t.state,a.published FROM transfers t JOIN ai_transfers a ON a.transfer_id=t.id WHERE t.id=?`, out["transfer_id"]).Scan(&state, &published)
	if err != nil || state != "ready" || published != c.Invocation {
		t.Fatal(state, published, err)
	}
}

func TestAIPublishRequiresExactCompletedFile(t *testing.T) {
	a, _ := testAPI(t)
	ctx := t.Context()
	db := a.store.db
	must := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	grants := int64(2)
	row, err := a.store.create(ctx, "1", "test", "files", nil, nowMS()+600000, &grants, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	id := row["id"].(string)
	must("INSERT INTO files(id,transfer_id,object_key,filename,size,state) VALUES ('file',?,'key','file',1,'pending')", id)
	must("INSERT INTO ai_transfers(transfer_id,file_id,digest,prepared) VALUES(?,'file','hash','prepared')", id)
	c := ai.Command{Operation: "preview", Transfer: id, Target: "1"}
	if _, e := a.aiPublish(ctx, "1", c); e == nil {
		t.Fatal("unfinished file accepted")
	}
	must("UPDATE files SET state='ready'")
	if _, e := a.aiPublish(ctx, "2", c); e == nil {
		t.Fatal("foreign transfer accepted")
	}
	out, e := a.aiPublish(ctx, "1", c)
	if e != nil {
		t.Fatal(e)
	}
	c.Operation = "execute"
	c.Invocation = "published"
	c.Revision = out["revision"].(string)
	c.Deadline = time.Now().Unix() + 60
	must("UPDATE transfers SET max_grants=10")
	if out, e := a.aiPublish(ctx, "1", c); e != nil || out["status"] != "revision_conflict" {
		t.Fatal(out, e)
	}
	must("UPDATE transfers SET max_grants=2")
	must("INSERT INTO files(id,transfer_id,object_key,filename,size,state) VALUES ('extra',?,'second','extra',1,'ready')", id)
	if _, e := a.aiPublish(ctx, "1", c); e == nil {
		t.Fatal("unexpected attachment accepted")
	}
}
