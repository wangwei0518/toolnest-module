package ai

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"
)

// Action is the closed contract selected by the module manifest and host policy.
type Action struct{ Name, Scope, Effect, Title string }
type Request struct {
	Operation  string `json:"operation"`
	Target     string `json:"workflow_id"`
	Revision   string `json:"revision"`
	Plan       string `json:"plan_id"`
	Invocation string `json:"invocation_id"`
	Deadline   int64  `json:"deadline"`
	Input      Result `json:"input"`
}

func (q Request) Text(k string) string { v, _ := q.Input[k].(string); return v }
func (q Request) Offset() int          { n, _ := q.Input["offset"].(float64); return int(n) }
func Hash(v any) string                { raw, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(raw)) }
func ActionPage(items []Result, rev string, offset int) Result {
	var cursor any
	if offset < 0 || offset > len(items) {
		offset = len(items)
	}
	if len(items) > offset+25 {
		cursor = fmt.Sprint(offset + 25)
	}
	return Result{"revision": rev, "as_of": time.Now().UTC().Format(time.RFC3339), "items": append([]Result{}, items[offset:min(offset+25, len(items))]...), "next_cursor": cursor}
}
func (q Request) Preview(rev string, lines ...string) Result {
	return Result{"workflow_id": q.Target, "revision": rev, "lines": lines}
}

type ActionHandler func(context.Context, Reader, Action, Request) (Result, error)

func Actions(m *http.ServeMux, token string, specs []Action, fn ActionHandler) {
	reads, writes := map[string]map[string]Handler{}, map[string]map[string]Handler{}
	for _, s := range specs {
		if s.Effect == "upload" {
			continue
		}
		group := reads
		if s.Effect == "write" {
			group = writes
		}
		if group[s.Scope] == nil {
			group[s.Scope] = map[string]Handler{}
		}
		group[s.Scope][s.Name+"_v2"] = Bind(func(ctx context.Context, r Reader, q Request) (Result, error) {
			ids := []string{q.Target}
			if s.Scope == "subvoyage.analytics.read" {
				raw, ok := q.Input["company_ids"].([]any)
				if !ok || len(raw) < 2 || len(raw) > 8 || raw[0] != q.Target {
					return nil, ErrQuery
				}
				ids = nil
				for _, v := range raw {
					id, ok := v.(string)
					if !ok || id == "" || slices.Contains(ids, id) {
						return nil, ErrQuery
					}
					ids = append(ids, id)
				}
			}
			if q.Target == "" || r.Scope != s.Scope || !slices.Equal(r.IDs, ids) || q.Input == nil && q.Operation != "receipt" {
				return nil, ErrQuery
			}
			switch q.Operation {
			case "read":
				if s.Effect != "read" {
					return nil, ErrQuery
				}
			case "preview":
				if s.Effect != "write" {
					return nil, ErrQuery
				}
			case "execute", "receipt":
				if s.Effect != "write" || q.Plan == "" || q.Invocation == "" || q.Operation == "execute" && (q.Deadline <= time.Now().Unix() || len(q.Revision) != 64) {
					return nil, ErrQuery
				}
			default:
				return nil, ErrQuery
			}
			return fn(ctx, r, s, q)
		})
	}
	RegisterReadsV2(m, token, reads)
	RegisterActionsV2(m, token, writes)
}
