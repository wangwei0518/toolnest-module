package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

func (a *api) registerAI(m *http.ServeMux, token string) {
	apply := func(ctx context.Context, owner string, c ai.Command) (ai.Result, error) {
		if c.Operation == "receipt" {
			var id string
			err := a.store.db.QueryRowContext(ctx, "SELECT t.id FROM transfers t JOIN ai_transfers a ON t.id=a.transfer_id WHERE t.owner_id=? AND (a.prepared=? OR a.published=?)", owner, c.Invocation, c.Invocation).Scan(&id)
			return transferReceipt(id), err
		}
		if c.Ref == "" {
			return a.aiPublish(ctx, owner, c)
		}
		return a.aiPrepare(ctx, m, owner, c)
	}
	ai.Actions(m, token, deliveryActions, a.aiDelivery)
	ai.Business(m, token, "transfer.read", "transfer.publish", []string{"list", "status"}, a.aiRead, apply)
	ai.RegisterUpload(m, token, "transfer.drafts.create", func() int64 { cfg := a.currentSettings(); return min(cfg.MaxFileBytes, cfg.MaxTotalBytes) }, apply)
}
func transferReceipt(id string) ai.Result { return ai.Result{"status": "succeeded", "transfer_id": id} }
func (a *api) aiRead(ctx context.Context, owner, name string, q ai.Query) (ai.Result, error) {
	id := ""
	if name == "status" {
		id = q.ID
	}
	rows, err := queryMaps(ctx, a.store.db, `SELECT id,title,expires_at,revoked_at,exhausted_at,max_grants,grant_count,state,file_total,size_bytes FROM transfers WHERE owner_id=? AND (?='' OR id=?) ORDER BY created_at DESC,id LIMIT 26 OFFSET ?`, owner, id, id, q.Offset)
	if err != nil || name == "status" && len(rows) == 0 {
		return nil, ai.ErrQuery
	}
	out := ai.Page(rows, 0)
	if len(rows) > 25 {
		out["next_page"] = q.Offset + 25
	}
	return out, nil
}
func (a *api) aiPublish(ctx context.Context, owner string, c ai.Command) (ai.Result, error) {
	var out ai.Result
	err := a.store.transaction(ctx, func(tx *sql.Tx) error {
		d, e := deliveryDraft(ctx, tx, owner, c.Transfer)
		if e != nil {
			return e
		}
		lines := []string{"发布投递 · " + d.title, c.Transfer, fmt.Sprintf("截止 %s · 最多发放 %d 次授权", time.UnixMilli(d.expires).UTC().Format(time.RFC3339Nano), d.grants)}
		lines = append(lines, d.lines...)
		out = c.Check(c.Preview(lines))
		if out != nil {
			return nil
		}
		ok, e := changed(ctx, tx, "UPDATE transfers SET state='ready' WHERE id=? AND owner_id=? AND state='uploading' AND expires_at>?", c.Transfer, owner, nowMS())
		if e != nil || !ok {
			return ai.ErrQuery
		}
		_, e = tx.ExecContext(ctx, "UPDATE ai_transfers SET published=? WHERE transfer_id=?", c.Invocation, c.Transfer)
		out = transferReceipt(c.Transfer)
		return e
	})
	return out, err
}
func (a *api) aiPrepare(ctx context.Context, m *http.ServeMux, owner string, c ai.Command) (ai.Result, error) {
	cfg := a.currentSettings()
	if c.Minutes < 1 || c.Minutes > cfg.MaxHours*60 || c.Grants < 1 || c.Grants > cfg.MaxGrantsAllowed || c.Size > cfg.MaxFileBytes || c.Size > cfg.MaxTotalBytes || strings.TrimSpace(c.Title) == "" || len(c.Title) > 180 {
		return nil, ai.ErrQuery
	}
	backend := "本地"
	if cfg.R2 != nil {
		backend = "R2"
	}
	title := "暂存投递 · "
	if c.Publish {
		title = "上传并发布投递 · "
	}
	if out := c.Check(c.Preview([]string{title + c.Title, fmt.Sprintf("%s · %s · %d B", backend, c.Name, c.Size), "SHA-256 " + c.Digest, fmt.Sprintf("自创建起 %d 分钟 · 最多发放 %d 次授权", c.Minutes, c.Grants)})); out != nil {
		return out, nil
	}
	// Reuse the owner endpoints in-process. Signed URLs and pickup credentials stay inside this module.
	post := func(path string, in ai.Result) (ai.Result, error) {
		data, _ := json.Marshal(in)
		req := httptest.NewRequestWithContext(ctx, "POST", path, bytes.NewReader(data))
		req.Header.Set("X-ToolNest-User-Id", owner)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)
		var result ai.Result
		if w.Code/100 != 2 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			return nil, ai.ErrQuery
		}
		return result, nil
	}
	tr, e := post("/transfers", ai.Result{"title": c.Title, "kind": "files", "durationMinutes": c.Minutes, "maxGrants": c.Grants})
	if e != nil {
		return nil, e
	}
	id, ok := tr["id"].(string)
	if !ok {
		return nil, ai.ErrQuery
	}
	done := false
	defer func() {
		if !done {
			_, _ = a.store.revoke(context.WithoutCancel(ctx), owner, id)
		}
	}()
	fileID := uuid.NewString()
	base := "/transfers/" + id + "/files"
	if _, e = post(base, ai.Result{"filename": c.Name, "size": c.Size, "clientId": fileID}); e != nil {
		return nil, e
	}
	base += "/" + fileID
	src := c.Stream
	if src == nil {
		src = bytes.NewReader(c.Data)
	}
	for i := 1; i <= countParts(c.Size); i++ {
		signed, e := post(fmt.Sprintf("%s/parts/%d", base, i), ai.Result{})
		if e != nil {
			return nil, e
		}
		address, _ := signed["url"].(string)
		length := min(partSize, c.Size-int64(i-1)*partSize)
		chunk := io.LimitReader(src, length)
		if cfg.R2 == nil && strings.HasPrefix(address, publicBase+"/local-upload?") {
			req := httptest.NewRequestWithContext(ctx, "PUT", "/public"+strings.TrimPrefix(address, publicBase), chunk)
			req.ContentLength = length

			req.Header.Set("Content-Type", "application/octet-stream")
			w := httptest.NewRecorder()
			m.ServeHTTP(w, req)
			if w.Code != 204 {
				return nil, ai.ErrQuery
			}
		} else if cfg.R2 != nil && strings.HasPrefix(address, "https://") {
			req, e := http.NewRequestWithContext(ctx, "PUT", address, chunk)
			if e != nil {
				return nil, e
			}
			req.ContentLength = length
			res, e := http.DefaultTransport.RoundTrip(req)
			if e != nil {
				return nil, e
			}
			res.Body.Close()
			if res.StatusCode/100 != 2 {
				return nil, ai.ErrQuery
			}
		} else {
			return nil, ai.ErrQuery
		}
	}
	if _, e = post(base+"/complete", ai.Result{}); e != nil {
		return nil, e
	}
	e = a.store.transaction(ctx, func(tx *sql.Tx) error {
		var published any
		if c.Publish {
			if time.Now().Unix() >= c.Deadline {
				return ai.ErrQuery
			}
			ok, err := changed(ctx, tx, `UPDATE transfers SET state='ready' WHERE id=? AND owner_id=?
				AND state='uploading' AND revoked_at IS NULL AND expires_at>?
				AND EXISTS(SELECT 1 FROM files WHERE transfer_id=? AND id=? AND state='ready')
				AND NOT EXISTS(SELECT 1 FROM files WHERE transfer_id=? AND (id<>? OR state<>'ready'))`, id, owner, nowMS(), id, fileID, id, fileID)
			if err != nil {
				return err
			}
			if !ok {
				return ai.ErrQuery
			}
			published = c.Invocation
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO ai_transfers(transfer_id,file_id,digest,prepared,published) VALUES(?,?,?,?,?)", id, fileID, c.Digest, c.Invocation, published)
		return err
	})
	done = e == nil
	return transferReceipt(id), e
}
