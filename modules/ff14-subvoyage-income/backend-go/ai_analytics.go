package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"net/http"
	"slices"
	"time"
)

var analytics = []ai.Action{
	{Name: "compare_companies", Scope: "subvoyage.analytics.read", Effect: "read", Title: "比较授权部队同期收益，缺报不按零计算"},
	{Name: "missing_days", Scope: "subvoyage.gaps.read", Effect: "read", Title: "逐日列出未上报日期"},
	{Name: "item_contribution", Scope: "subvoyage.items.read", Effect: "read", Title: "汇总已上报物品数量与已知估值，标注缺价"},
	{Name: "notification_preview", Scope: "subvoyage.notifications.read", Effect: "read", Title: "仅使用样例预览全站部队通知"},
	{Name: "notification_update", Scope: "subvoyage.notifications.write", Effect: "write", Title: "调整全站潜航通知开关，不发送测试消息"},
}

func registerAnalytics(m *http.ServeMux, s *server) { ai.Actions(m, s.token, analytics, s.analyze) }

type contribution struct {
	ID                      uint32
	Name                    string
	Quantity, Gil, Unpriced int64
}

func (s *server) analyze(ctx context.Context, r ai.Reader, spec ai.Action, q ai.Request) (ai.Result, error) {
	if q.Target == "shared" {
		return s.noticeAction(ctx, r, spec, q)
	}
	period := voyageRange{From: q.Text("from"), To: q.Text("to")}
	today := s.now().In(aiBeijing).Format(time.DateOnly)
	if period.days(today) == 0 || !validCompanyID(q.Target) || spec.Name != "compare_companies" && q.Text("company_id") != q.Target {
		return nil, ai.ErrQuery
	}
	var items []ai.Result
	tx, e := s.store.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	for _, id := range r.IDs {
		if !validCompanyID(id) {
			return nil, ai.ErrQuery
		}
		var exists bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM companies WHERE id=?)", id).Scan(&exists); e != nil || !exists {
			return nil, ai.ErrQuery
		}
		rows, e := tx.QueryContext(ctx, `SELECT day,total,CASE WHEN ? THEN payload END FROM daily WHERE company=? AND day BETWEEN ? AND ? ORDER BY day`, spec.Name == "item_contribution", id, period.From, period.To)
		if e != nil {
			return nil, e
		}
		points := []voyagePoint{}
		byID := map[uint32]*contribution{}
		for rows.Next() {
			var point voyagePoint
			var data []byte
			if e = rows.Scan(&point.Date, &point.Total, &data); e != nil {
				rows.Close()
				return nil, e
			}
			points = append(points, point)
			if spec.Name == "item_contribution" {
				var report snapshot
				if json.Unmarshal(data, &report) != nil || report.CompanyID != id || report.Date != point.Date {
					rows.Close()
					return nil, ai.ErrQuery
				}
				for _, v := range report.Items {
					if byID[v.ID] == nil {
						byID[v.ID] = &contribution{ID: v.ID, Name: v.Name}
					}
					c := byID[v.ID]
					c.Quantity += v.Quantity
					if v.Subtotal == nil {
						c.Unpriced += v.Quantity
					} else {
						c.Gil += *v.Subtotal
					}
				}
			}
		}
		rows.Close()
		if e = rows.Err(); e != nil {
			return nil, e
		}
		summary, e := summarizeVoyage(period, today, points)
		if e != nil {
			return nil, e
		}
		switch spec.Name {
		case "compare_companies":
			items = append(items, ai.Result{"company_id": id, "summary": summary})
		case "missing_days":
			for _, day := range summary.Missing {
				items = append(items, ai.Result{"company_id": id, "date": day, "unfinished": day == today})
			}
		case "item_contribution":
			var loot []*contribution
			for _, v := range byID {
				loot = append(loot, v)
			}
			slices.SortFunc(loot, func(a, b *contribution) int {
				if a.Gil > b.Gil {
					return -1
				}
				if a.Gil < b.Gil {
					return 1
				}
				return int(a.ID) - int(b.ID)
			})
			for _, v := range loot {
				items = append(items, ai.Result{"item_id": v.ID, "name": v.Name, "quantity": v.Quantity, "unpriced_quantity": v.Unpriced, "known_gil": v.Gil, "reported_days": summary.Reported, "missing_days": len(summary.Missing)})
			}
		default:
			return nil, ai.ErrQuery
		}
	}
	return ai.ActionPage(items, ai.Hash(items), q.Offset()), nil
}
func (s *server) noticeAction(ctx context.Context, r ai.Reader, spec ai.Action, q ai.Request) (ai.Result, error) {
	tx, e := s.store.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	identity := ai.Hash([]any{r.ActorID, spec.Scope, q.Plan})
	if q.Operation == "receipt" || q.Operation == "execute" {
		var old string
		e = tx.QueryRowContext(ctx, "SELECT identity FROM ai_notice_receipts WHERE invocation=?", q.Invocation).Scan(&old)
		if e == nil && old == identity {
			return ai.Result{"status": "succeeded"}, nil
		}
		if e != sql.ErrNoRows || q.Operation == "receipt" {
			return nil, ai.ErrQuery
		}
	}
	cfg, e := readNoticeSettings(ctx, tx)
	if e != nil {
		return nil, e
	}
	kind := noticeKind(q.Text("kind"))
	if kind != incomeNotice && kind != returnNotice {
		return nil, ai.ErrQuery
	}
	t := cfg.template(kind)
	rev := ai.Hash([]any{kind, cfg})
	if q.Operation == "read" {
		sample, e := renderNotice(t, sampleNotice(kind))
		if e != nil {
			return nil, e
		}
		return ai.ActionPage([]ai.Result{{"kind": kind, "enabled": t.Enabled, "sample": sample, "shared": true}}, rev, 0), nil
	}
	enabled, ok := q.Input["enabled"].(bool)
	if !ok || q.Text("revision") != rev || spec.Name != "notification_update" {
		return nil, ai.ErrQuery
	}
	if kind == incomeNotice {
		cfg.Income.Enabled = enabled
	} else {
		cfg.Return.Enabled = enabled
	}
	if cfg.validate() != nil {
		return nil, ai.ErrQuery
	}
	digest := ai.Hash([]any{rev, enabled})
	if q.Operation == "preview" {
		return q.Preview(digest, spec.Title, fmt.Sprintf("全部部队 %s · %t → %t", kind, t.Enabled, enabled), "关闭会取消待发送通知，开启会影响后续推送"), nil
	}
	if q.Revision != digest || time.Now().Unix() >= q.Deadline {
		return ai.Result{"status": "revision_conflict"}, nil
	}
	if e = writeNoticeSettings(ctx, tx, cfg, s.now()); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO ai_notice_receipts VALUES(?,?)", q.Invocation, identity); e != nil {
		return nil, e
	}
	return ai.Result{"status": "succeeded"}, tx.Commit()
}
