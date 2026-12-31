package main

import (
	"context"
	"fmt"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"net/http"
	"time"
)

type markReceipt struct {
	Owner, At, Mark string
	IDs             []string
}

func (r markReceipt) result() ai.Result {
	return ai.Result{"status": "succeeded", "ids": r.IDs, "mark": r.Mark}
}
func (s *service) registerAI(m *http.ServeMux, token string) {
	ai.Actions(m, token, calendarActions, s.calendarAction)
	ai.Business(m, token, "anime.read", "anime.marks.write", []string{"list", "today", "weekly"}, s.aiRead, s.aiMarks)
}
func (s *service) aiRead(_ context.Context, _, name string, q ai.Query) (ai.Result, error) {
	st := s.store.read()
	date := s.now().In(s.zone)
	c := courAt(date)
	items := s.itemsForCour(st, c)
	updated := ""
	if t := st.Cours[c.key()].LastRefreshedAt; t != nil {
		updated = *t
	}
	if name == "weekly" {
		items = st.enrichedWeekly()
		updated = ""
		if st.Weekly != nil {
			updated = st.Weekly.UpdatedAt
		}
	}
	rows := []ai.Result{}
	for _, v := range items {
		if name == "today" && !v.scheduledOn(date) || !matchesQuery(v, itemQuery{Keyword: q.Keyword, IncludeIgnored: true}) {
			continue
		}
		rows = append(rows, ai.Result{"id": v.ID, "title": v.displayTitle(), "weekday": v.Weekday, "air_time": v.AirTime, "provider": v.Provider, "mark": st.Marks[v.ID]})
	}
	out := ai.Page(rows, q.Offset)
	out["timezone"] = s.zone.String()
	out["date"] = date.Format(dateLayout)
	out["source"] = "cache"
	out["updated_at"] = updated
	return out, nil
}
func (s *service) aiMarks(ctx context.Context, owner string, c ai.Command) (ai.Result, error) {
	if c.Operation == "receipt" {
		r := s.store.read().AIReceipts[c.Invocation]
		if r.Owner != owner {
			return nil, ai.ErrQuery
		}
		return r.result(), nil
	}
	labels := map[string]string{"": "未标记", "clear": "未标记", "ignored": "忽略", "watching": "追番"}
	if c.Mark == "" || labels[c.Mark] == "" || len(c.IDs) < 1 || len(c.IDs) > 30 {
		return nil, ai.ErrQuery
	}
	var out ai.Result
	check := func(st *state) error {
		seen := map[string]bool{}
		var ids, lines []string
		var added, ignored, same int
		for _, id := range c.IDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			item, ok := st.findItem(id)
			if !ok {
				return ai.ErrQuery
			}
			old := st.Marks[id]
			switch {
			case labels[old] == labels[c.Mark]:
				same++
			case old == "ignored":
				ignored++
			case old == "":
				added++
			}
			ids = append(ids, id)
			lines = append(lines, fmt.Sprintf("%s (%s) · %s → %s", item.displayTitle(), id, labels[old], labels[c.Mark]))
		}
		lines = append([]string{fmt.Sprintf("全站共享 · 新增 %d · 覆盖忽略 %d · 不变 %d", added, ignored, same)}, lines...)
		if out = c.Check(c.Preview(lines)); out != nil {
			return nil
		}
		for _, id := range ids {
			if c.Mark == "clear" {
				delete(st.Marks, id)
			} else {
				st.Marks[id] = c.Mark
			}
		}
		r := markReceipt{owner, s.now().UTC().Format(time.RFC3339Nano), c.Mark, ids}
		st.AIReceipts = ensureMap(st.AIReceipts)
		st.AIReceipts[c.Invocation] = r
		out = r.result()
		return nil
	}
	var err error
	if c.Operation == "preview" {
		err = check(s.store.read())
	} else {
		err = s.store.update(ctx, check)
	}
	return out, err
}
