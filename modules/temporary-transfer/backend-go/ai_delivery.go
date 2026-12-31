package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"net/http"
	"strings"
	"time"
)

var deliveryActions = []ai.Action{
	{Name: "files", Scope: "transfer.files.read", Effect: "read", Title: "列出本人投递的文件与进度"},
	{Name: "download", Scope: "transfer.download.read", Effect: "read", Title: "分块读取本人有效投递的文件内容"},
	{Name: "merge", Scope: "transfer.drafts.merge", Effect: "write", Title: "将本人的多个未发布投递合并到首个草稿"},
	{Name: "revoke", Scope: "transfer.revoke", Effect: "write", Title: "撤销本人投递并按模块策略清理"},
	{Name: "text", Scope: "transfer.text.create", Effect: "write", Title: "限时限次发布文本，不返回提取码"},
}

type stagedDelivery struct {
	title                 string
	expires, grants, size int64
	lines                 []string
}

func deliveryDraft(ctx context.Context, tx *sql.Tx, owner, id string) (stagedDelivery, error) {
	var d stagedDelivery
	var count int
	e := tx.QueryRowContext(ctx, `SELECT t.title,t.expires_at,t.max_grants,(SELECT COUNT(*) FROM files WHERE transfer_id=t.id),(SELECT SUM(size) FROM files WHERE transfer_id=t.id) FROM transfers t JOIN ai_transfers a ON a.transfer_id=t.id WHERE t.id=? AND t.owner_id=? AND t.revoked_at IS NULL AND t.expires_at>? AND t.state='uploading' AND a.published IS NULL`, id, owner, nowMS()).Scan(&d.title, &d.expires, &d.grants, &count, &d.size)
	if e != nil || count < 1 || count > 20 {
		return d, ai.ErrQuery
	}
	rows, e := tx.QueryContext(ctx, `SELECT f.id,f.filename,f.size,a.digest FROM files f JOIN ai_transfers a ON a.file_id=f.id WHERE f.transfer_id=? AND f.state='ready' AND a.published IS NULL ORDER BY f.rowid`, id)
	if e != nil {
		return d, e
	}
	defer rows.Close()
	var total int64
	for rows.Next() {
		var file, name, digest string
		var size int64
		if e = rows.Scan(&file, &name, &size, &digest); e != nil {
			return d, e
		}
		total += size
		d.lines = append(d.lines, fmt.Sprintf("%s · %s · %d B · SHA-256 %s", file, name, size, digest))
	}
	if len(d.lines) != count || d.size != total {
		return d, ai.ErrQuery
	}
	return d, rows.Err()
}
func (a *api) aiDelivery(ctx context.Context, r ai.Reader, spec ai.Action, q ai.Request) (ai.Result, error) {
	if !q.Personal(r) {
		return nil, ai.ErrQuery
	}
	owner, id := q.Target, q.Text("transfer_id")
	switch spec.Name {
	case "files":
		rows, e := queryMaps(ctx, a.store.db, `SELECT f.id,f.filename,f.size,f.state FROM files f JOIN transfers t ON t.id=f.transfer_id WHERE t.id=? AND t.owner_id=? AND t.expires_at>? AND t.revoked_at IS NULL ORDER BY f.rowid`, id, owner, nowMS())
		if e != nil || len(rows) == 0 {
			return nil, ai.ErrQuery
		}
		return ai.ActionPage(rows, ai.Hash(rows), q.Offset()), nil
	case "download":
		return a.aiPart(ctx, owner, id, q)
	}
	identity := ai.Hash([]string{owner, spec.Scope, q.Plan})
	if q.Operation != "preview" {
		var prior string
		e := a.store.db.QueryRowContext(ctx, "SELECT transfer_id FROM ai_delivery_receipts WHERE invocation=? AND identity=?", q.Invocation, identity).Scan(&prior)
		if e == nil {
			return transferReceipt(prior), nil
		}
		if !errors.Is(e, sql.ErrNoRows) || q.Operation == "receipt" {
			return nil, ai.ErrQuery
		}
	}
	save := func(tx *sql.Tx, key string) error {
		if time.Now().Unix() >= q.Deadline {
			return ai.ErrQuery
		}
		_, e := tx.ExecContext(ctx, "INSERT INTO ai_delivery_receipts VALUES(?,?,?)", q.Invocation, identity, key)
		return e
	}
	if spec.Name == "text" {
		cfg := a.currentSettings()
		title, text := strings.TrimSpace(q.Text("title")), q.Text("text")
		minutes, grants := int64(q.Number("minutes")), int64(q.Number("grants"))
		if minutes < 1 || minutes > cfg.MaxHours*60 || grants < 1 || grants > cfg.MaxGrantsAllowed || title == "" || strings.TrimSpace(text) == "" || len(text) > 12000 {
			return nil, ai.ErrQuery
		}
		rev := ai.Hash(q.Input)
		if q.Operation == "preview" {
			return q.Preview(rev, spec.Title, title, text, fmt.Sprintf("%d 分钟 · %d 次授权", minutes, grants)), nil
		}
		if rev != q.Revision {
			return nil, ai.ErrQuery
		}
		release, e := a.lockCrypto()
		if e != nil {
			return nil, e
		}
		defer release()
		row, e := a.store.createWithReceipt(ctx, owner, title, "text", &text, nowMS()+minutes*60000, &grants, cfg.MaxTotalBytes, save)
		if e != nil {
			return nil, e
		}
		return transferReceipt(row["id"].(string)), nil
	}
	var out ai.Result
	e := a.store.transaction(ctx, func(tx *sql.Tx) error {
		lines := []string{spec.Title}
		var mutate func() error
		switch spec.Name {
		case "revoke":
			var title, state string
			var grants, expires int64
			if err := tx.QueryRowContext(ctx, "SELECT title,state,grant_count,expires_at FROM transfers WHERE id=? AND owner_id=? AND revoked_at IS NULL", id, owner).Scan(&title, &state, &grants, &expires); err != nil {
				return err
			}
			lines = append(lines, id, title, fmt.Sprintf("已发放 %d 次授权，撤销会阻止后续授权，已签发的外部链接可能延迟失效", grants))
			mutate = func() error {
				ok, err := changed(ctx, tx, "UPDATE transfers SET revoked_at=? WHERE id=? AND owner_id=? AND revoked_at IS NULL", nowMS(), id, owner)
				if err != nil || !ok {
					return ai.ErrQuery
				}
				return nil
			}
		case "merge":
			ids, err := q.IDs(20)
			if err != nil {
				return err
			}
			id = ids[0]
			var count int
			var total, expires, grants int64
			for i, key := range ids {
				d, e := deliveryDraft(ctx, tx, owner, key)
				if e != nil {
					return e
				}
				if i == 0 {
					expires, grants = d.expires, d.grants
				}
				expires, grants = min(expires, d.expires), min(grants, d.grants)
				count += len(d.lines)
				total += d.size
				lines = append(lines, key+" · "+d.title)
				lines = append(lines, d.lines...)
			}
			if count > 20 {
				return ai.ErrQuery
			}
			lines = append(lines, fmt.Sprintf("合并至首项，撤销其他草稿 · %d B · 截止 %s · 最多 %d 次授权", total, time.UnixMilli(expires).UTC().Format(time.RFC3339Nano), grants))
			mutate = func() error {
				for _, key := range ids[1:] {
					if _, e := tx.ExecContext(ctx, "UPDATE files SET transfer_id=? WHERE transfer_id=?", id, key); e != nil {
						return e
					}
					if _, e := tx.ExecContext(ctx, "UPDATE transfers SET revoked_at=?,file_total=0,size_bytes=0 WHERE id=?", nowMS(), key); e != nil {
						return e
					}
				}
				_, e := tx.ExecContext(ctx, "UPDATE transfers SET file_total=?,size_bytes=?,expires_at=?,max_grants=? WHERE id=?", count, total, expires, grants, id)
				return e
			}
		default:
			return ai.ErrQuery
		}
		rev := ai.Hash(lines)
		if q.Operation == "preview" {
			out = q.Preview(rev, lines...)
			return nil
		}
		if rev != q.Revision {
			return ai.ErrQuery
		}
		if e := mutate(); e != nil {
			return e
		}
		out = transferReceipt(id)
		return save(tx, id)
	})
	return out, e
}
func (a *api) aiPart(ctx context.Context, owner, id string, q ai.Request) (ai.Result, error) {
	f, e := a.store.ownedFile(ctx, owner, id, q.Text("file_id"))
	if e != nil || f == nil || f.state != "ready" {
		return nil, ai.ErrQuery
	}
	rev := ai.Hash([]any{id, f.ID, f.size})
	if f.backend == "local" {
		return q.FilePart(a.local.objectPath(f.key), f.filename, rev)
	}
	start, n, e := q.Part(f.size)
	if e != nil {
		return nil, e
	}
	storage, e := a.storage(f.backend)
	if e != nil {
		return nil, e
	}
	address, e := storage.download(ctx, f.key)
	if e != nil || !strings.HasPrefix(address, "https://") {
		return nil, ai.ErrQuery
	}
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, start+n-1))
	resp, e := http.DefaultTransport.RoundTrip(req)
	if e != nil {
		return nil, ai.ErrQuery
	}
	defer resp.Body.Close()
	if resp.StatusCode != 206 || resp.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", start, start+n-1, f.size) {
		return nil, ai.ErrQuery
	}
	return q.PartResult(resp.Body, f.size, f.filename, rev)
}
