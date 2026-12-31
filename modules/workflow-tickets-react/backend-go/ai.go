package main

import (
	"context"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
)

type aiTicketSummary struct {
	ID      string `json:"id"`
	Project string `json:"project_id"`
	Number  string `json:"number"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Version string `json:"workflow_version_id"`
	Updated string `json:"updated_at"`
}
type aiNode struct {
	ID     string `json:"node_id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Reason string `json:"blocked_reason,omitempty"`
}
type aiTicketDetail struct {
	aiTicketSummary
	Nodes []aiNode `json:"node_instances"`
}

type aiTicketList struct {
	Project string `json:"project_id"`
	Page    int    `json:"page,omitempty" jsonschema:"从 1 开始"`
	Size    int    `json:"page_size,omitempty" jsonschema:"1 至 50，默认 20"`
	Status  string `json:"status,omitempty"`
}
type aiTicketInput struct {
	Project string `json:"project_id"`
	ID      string `json:"ticket_id"`
}

func (r aiReader) tickets(ctx context.Context, in aiTicketList) (aiResult, error) {
	if !slices.Contains(r.IDs, in.Project) || in.Project == "" {
		return nil, errAIQuery
	}
	if in.Page == 0 {
		in.Page = 1
	}
	if in.Size == 0 {
		in.Size = 20
	}
	if in.Page < 1 || in.Page > 1000000 || in.Size < 1 || in.Size > 50 || len(in.Status) > 32 {
		return nil, errAIQuery
	}
	q := url.Values{"project_id": {in.Project}, "page": {strconv.Itoa(in.Page)}, "page_size": {strconv.Itoa(in.Size)}, "status": {in.Status}}
	var result struct {
		Data struct {
			Items []aiTicketSummary
			Total int
		}
	}
	if err := r.Get(ctx, "/tickets", q, &result); err != nil {
		return nil, err
	}
	if result.Data.Items == nil {
		return nil, errAIQuery
	}
	for _, item := range result.Data.Items {
		if item.Project != in.Project || item.ID == "" {
			return nil, errAIQuery
		}
	}
	out := aiResult{"items": result.Data.Items, "total": result.Data.Total, "page": in.Page}
	if in.Page*in.Size < result.Data.Total {
		out["next_page"] = in.Page + 1
	}
	return out, nil
}

func (r aiReader) readTicket(ctx context.Context, in aiTicketInput) (aiTicketDetail, error) {
	var response struct{ Data aiTicketDetail }
	if !resourceKey.MatchString(in.ID) || in.Project == "" || !slices.Contains(r.IDs, in.Project) {
		return aiTicketDetail{}, errAIQuery
	}
	// Project ownership, bound workflow version and node states must come from
	// the same snapshot. The legacy diagnostics response has no project ID.
	if err := r.Get(ctx, "/tickets/"+in.ID, nil, &response); err != nil {
		return aiTicketDetail{}, err
	}
	if response.Data.ID != in.ID || response.Data.Project != in.Project {
		return aiTicketDetail{}, errAIQuery
	}
	return response.Data, nil
}
func (r aiReader) ticket(ctx context.Context, in aiTicketInput) (aiResult, error) {
	ticket, err := r.readTicket(ctx, in)
	if err != nil {
		return nil, err
	}
	return aiResult{"ticket": ticket.aiTicketSummary}, nil
}
func (r aiReader) diagnose(ctx context.Context, in aiTicketInput) (aiResult, error) {
	ticket, err := r.readTicket(ctx, in)
	if err != nil || ticket.Version == "" {
		return nil, errAIQuery
	}
	for i, node := range ticket.Nodes {
		if node.Status != "blocked" {
			ticket.Nodes[i].Reason = ""
		}
	}
	type event struct {
		Project string `json:"project_id"`
		Ticket  string `json:"ticket_id"`
		Node    string `json:"node_id"`
		Kind    string `json:"type"`
		At      string `json:"created_at"`
	}
	var history struct{ Data []event }
	q := url.Values{"project_id": {in.Project}, "ticket_id": {in.ID}, "limit": {"30"}}
	timelineErr := r.Get(ctx, "/timeline", q, &history)
	events := []event{}
	// A moved ticket may have events recorded under another project.
	if timelineErr == nil {
		for _, e := range history.Data {
			if e.Project == in.Project && e.Ticket == in.ID {
				events = append(events, e)
			}
		}
	}
	return aiResult{"ticket": ticket.aiTicketSummary, "nodes": ticket.Nodes, "recent_events": events, "timeline_available": timelineErr == nil,
		"unknowns": []string{"未提供分支条件实际求值记录，不能仅凭节点等待状态判断条件未满足。", "时间线仅包含当前项目近期事件，不包含完整动作输入、输出或执行详情。"}}, nil
}

type aiResult = ai.Result
type aiReader struct{ ai.Reader }

var errAIQuery = ai.ErrQuery
var resourceKey = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")

func registerAI(mux *http.ServeMux, token string, store stateRepository, dataDir string) {
	scopes := map[string]map[string]ai.Handler{"workflow.tickets.read": {
		"projects_v1": ai.Bind(func(ctx context.Context, r ai.Reader, args struct{}) (ai.Result, error) {
			return (aiReader{r}).list(ctx, args)
		}),
		"ticket_list_v1": ai.Bind(func(ctx context.Context, r ai.Reader, args aiTicketList) (ai.Result, error) {
			return (aiReader{r}).tickets(ctx, args)
		}),
		"ticket_get_v1": ai.Bind(func(ctx context.Context, r ai.Reader, args aiTicketInput) (ai.Result, error) {
			return (aiReader{r}).ticket(ctx, args)
		}),
		"ticket_diagnose_v1": ai.Bind(func(ctx context.Context, r ai.Reader, args aiTicketInput) (ai.Result, error) {
			return (aiReader{r}).diagnose(ctx, args)
		}),
	}}
	if repo, ok := store.(*repository); ok {
		repo.registerV2(mux, token)
		repo.registerAttachment(mux, token, dataDir)
		scopes["workflow.tickets.create"] = map[string]ai.Handler{"ticket_create_v1": ai.Bind(repo.workflowAI)}
		for _, scope := range []string{"workflow.draft.write", "workflow.publish"} {
			scopes[scope] = map[string]ai.Handler{"workflow_rules_v1": ai.Bind(repo.workflowAI)}
		}
	}
	ai.RegisterScopes(mux, token, scopes)
}
func (r aiReader) list(ctx context.Context, _ struct{}) (aiResult, error) {
	type option struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	items := []option{}
	var projects struct{ Data []option }
	if err := r.Get(ctx, "/projects", nil, &projects); err != nil {
		return nil, err
	}
	for _, p := range projects.Data {
		if slices.Contains(r.IDs, p.ID) {
			items = append(items, p)
		}
	}
	return aiResult{"items": items}, nil
}
