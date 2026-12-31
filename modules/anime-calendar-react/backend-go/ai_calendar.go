package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"time"
)

var calendarActions = []ai.Action{
	{Name: "detail", Scope: "anime.details.read", Effect: "read", Title: "查询缓存中的番剧详情"},
	{Name: "season", Scope: "anime.seasons.read", Effect: "read", Title: "搜索季度缓存，不触发刷新"},
	{Name: "season_stats", Scope: "anime.statistics.read", Effect: "read", Title: "按季度统计追番、忽略和播出分布"},
	{Name: "refresh", Scope: "anime.catalog.refresh", Effect: "write", Title: "强制刷新指定季度共享缓存"},
	{Name: "refresh_long", Scope: "anime.long.refresh", Effect: "write", Title: "更新全站长篇动画缓存"},
	{Name: "notification_preview", Scope: "anime.notifications.read", Effect: "read", Title: "查看全站动画提醒状态，不发送"},
	{Name: "notification_update", Scope: "anime.notifications.write", Effect: "write", Title: "切换全站动画提醒，不立即发送"},
}

func season(q ai.Request) cour {
	year, _ := q.Input["year"].(float64)
	month, _ := q.Input["month"].(float64)
	return cour{int(year), int(month)}
}
func (s *service) calendarAction(ctx context.Context, r ai.Reader, spec ai.Action, q ai.Request) (ai.Result, error) {
	if q.Target != "shared" {
		return nil, ai.ErrQuery
	}
	st := s.store.read()
	c := season(q)
	if q.Operation != "receipt" && (spec.Name == "season" || spec.Name == "season_stats" || spec.Name == "refresh") && (!c.valid() || c.Year < 1900 || c.Year > s.now().Year()+2) {
		return nil, ai.ErrQuery
	}
	items := []ai.Result{}
	switch spec.Name {
	case "detail":
		v, ok := st.findItem(q.Text("item_id"))
		if !ok {
			return nil, ai.ErrQuery
		}
		summary := []rune(v.Summary)
		items = append(items, ai.Result{"id": v.ID, "title": v.displayTitle(), "studio": v.Studio, "summary": string(summary[:min(600, len(summary))]), "status": v.Status, "weekday": v.Weekday, "air_date": v.AirDate, "mark": st.Marks[v.ID], "source": "cache"})
	case "season", "season_stats":
		var watching, ignored, total int
		days := [8]int{}
		for _, v := range s.itemsForCour(st, c) {
			if !matchesQuery(v, itemQuery{Keyword: q.Text("keyword"), IncludeIgnored: true}) {
				continue
			}
			total++
			if v.Weekday >= 1 && v.Weekday <= 7 {
				days[v.Weekday]++
			} else {
				days[0]++
			}
			switch st.Marks[v.ID] {
			case "watching":
				watching++
			case "ignored":
				ignored++
			}
			if spec.Name == "season" {
				items = append(items, ai.Result{"id": v.ID, "title": v.displayTitle(), "mark": st.Marks[v.ID], "weekday": v.Weekday, "status": v.Status, "source": "cache"})
			}
		}
		if spec.Name == "season_stats" {
			items = append(items, ai.Result{"total": total, "watching": watching, "ignored": ignored, "weekday_counts_from_unknown": days, "cache_state": st.Cours[c.key()].Status, "last_refresh": st.Cours[c.key()].LastRefreshedAt})
		}
	default:
		return s.calendarChange(ctx, r, spec, q, c)
	}
	return ai.ActionPage(items, ai.Hash(items), q.Offset()), nil
}
func (s *service) calendarChange(ctx context.Context, r ai.Reader, spec ai.Action, q ai.Request, c cour) (ai.Result, error) {
	identity := ai.Hash([]any{r.ActorID, spec.Scope, q.Plan})
	st := s.store.read()
	if rec, ok := st.AIReceipts[q.Invocation]; ok || q.Operation == "receipt" {
		if !ok || rec.Owner != identity {
			return nil, ai.ErrQuery
		}
		return ai.Result{"status": rec.Mark}, nil
	}
	revision := func(v *state) string {
		switch spec.Name {
		case "refresh":
			return ai.Hash([]any{v.Settings, c, v.Cours[c.key()]})
		case "refresh_long":
			return ai.Hash([]any{v.Settings, v.LongRunning})
		}
		return ai.Hash([]any{v.Settings, q.Text("kind")})
	}
	rev := revision(st)
	var updated json.RawMessage
	lines := []string{spec.Title, "影响所有用户"}
	switch spec.Name {
	case "notification_preview", "notification_update":
		cfg, e := decodeSettings(st.Settings)
		if e != nil {
			return nil, e
		}
		var rule *notificationRule
		switch q.Text("kind") {
		case "cour":
			rule = &cfg.Notifications.Cour.notificationRule
		case "watching":
			rule = &cfg.Notifications.Watching.notificationRule
		default:
			return nil, ai.ErrQuery
		}
		if spec.Effect == "read" {
			return ai.ActionPage([]ai.Result{{"kind": q.Text("kind"), "enabled": rule.Enabled, "send_time": rule.SendTime, "channel_count": len(rule.Channels), "shared": true}}, rev, 0), nil
		}
		enabled, ok := q.Input["enabled"].(bool)
		if !ok || q.Text("revision") != rev {
			return nil, ai.ErrQuery
		}
		lines = append(lines, fmt.Sprintf("%s · %t → %t，影响后续推送", q.Text("kind"), rule.Enabled, enabled))
		rule.Enabled = enabled
		if cfg.validate() != nil {
			return nil, ai.ErrQuery
		}
		updated, e = json.Marshal(cfg)
		if e != nil {
			return nil, e
		}
	case "refresh":
		lines = append(lines, c.label(), "将访问已配置的数据源")
	case "refresh_long":
		lines = append(lines, "将访问已配置的数据源")
	default:
		return nil, ai.ErrQuery
	}
	approval := ai.Hash([]any{rev, spec.Name, q.Input})
	if q.Operation == "preview" {
		return q.Preview(approval, lines...), nil
	}
	if q.Operation != "execute" || q.Revision != approval {
		return ai.Result{"status": "revision_conflict"}, nil
	}
	rec := markReceipt{Owner: identity, At: s.now().UTC().Format(time.RFC3339Nano), Mark: "unknown"}
	err := s.store.update(ctx, func(next *state) error {
		if _, ok := next.AIReceipts[q.Invocation]; ok || revision(next) != rev || time.Now().Unix() >= q.Deadline {
			return ai.ErrQuery
		}
		if updated != nil {
			next.Settings = updated
			rec.Mark = "succeeded"
		}
		next.AIReceipts = ensureMap(next.AIReceipts)
		next.AIReceipts[q.Invocation] = rec
		return nil
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		var result map[string]any
		if spec.Name == "refresh" {
			result, err = s.refresh(ctx, c, true, false)
		} else {
			result, err = s.refreshLongRunning(ctx)
		}
		rec.Mark = "succeeded"
		if err != nil || result["cache_status"] == "failed" || result["refresh_status"] == "failed" {
			rec.Mark = "failed"
		}
		err = s.store.update(ctx, func(next *state) error { next.AIReceipts[q.Invocation] = rec; return nil })
	}
	return ai.Result{"status": rec.Mark}, err
}
