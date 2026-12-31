package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
)

type actionSpec struct {
	name, scope, resource, title string
	write                        bool
}

var workflowActions = []actionSpec{
	{"project_create", "workflow.projects.create", "shared", "创建共享项目", true},
	{"project_get", "workflow.projects.read", "project", "查看项目资料和修订", false},
	{"project_update", "workflow.projects.write", "project", "更新项目名称和目标", true},
	{"project_analytics", "workflow.analytics.read", "project", "统计授权范围内的项目积压和优先级", false},
	{"milestones", "workflow.milestones.read", "project", "列出项目里程碑和修订", false},
	{"milestone_create", "workflow.milestones.create", "project", "添加项目里程碑", true},
	{"milestone_update", "workflow.milestones.write", "project", "更新里程碑名称和目标", true},
	{"ticket_form", "workflow.forms.read", "ticket_node", "查询节点可填写字段和工单修订", false},
	{"node_save", "workflow.forms.write", "ticket_node", "保存可见表单字段", true},
	{"node_complete", "workflow.nodes.complete", "ticket_node", "完成节点并按条件流转", true},
	{"node_block", "workflow.nodes.block", "ticket_node", "阻塞节点并记录原因", true},
	{"node_rollback", "workflow.nodes.rollback", "ticket_node", "回退到指定节点", true},
	{"ticket_cancel", "workflow.tickets.cancel", "ticket", "取消工单", true},
	{"ticket_reopen", "workflow.tickets.reopen", "ticket", "重新开启工单", true},
	{"ticket_update", "workflow.tickets.write", "ticket", "修改工单标题和优先级", true},
	{"ticket_bulk_priority", "workflow.tickets.bulk", "project", "批量调整工单优先级", true},
	{"flow_create", "workflow.flows.create", "shared", "创建流程草稿", true},
	{"flow_versions", "workflow.versions.read", "flow", "查询工作流版本与修订", false},
	{"flow_compare", "workflow.versions.read", "flow", "对比工作流节点和连线", false},
	{"flow_draft", "workflow.versions.create", "flow", "从指定版本复制草稿", true},
	{"flow_simulate", "workflow.versions.read", "flow", "模拟指定版本的分支条件", false},
	{"flow_publish", "workflow.versions.publish", "flow", "发布指定流程版本", true},
	{"automation_list", "workflow.automations.read", "project", "查询项目自动化规则摘要", false},
	{"automation_disable", "workflow.automations.disable", "project", "停用项目自动化规则", true},
}

type actionCall struct {
	attachment record
	Operation  string   `json:"operation"`
	Target     string   `json:"workflow_id"`
	Revision   string   `json:"revision"`
	Plan       string   `json:"plan_id"`
	Invocation string   `json:"invocation_id"`
	Deadline   int64    `json:"deadline"`
	Input      record   `json:"input"`
	Allowed    []string `json:"allowed"`
	Excluded   []string `json:"excluded"`
	Snapshot   bool     `json:"snapshot"`
}

func (repo *repository) registerV2(m *http.ServeMux, token string) {
	reads, writes := map[string]map[string]ai.Handler{}, map[string]map[string]ai.Handler{}
	for _, spec := range workflowActions {
		group := reads
		if spec.write {
			group = writes
		}
		if group[spec.scope] == nil {
			group[spec.scope] = map[string]ai.Handler{}
		}
		group[spec.scope][spec.name+"_v2"] = ai.Bind(func(ctx context.Context, r ai.Reader, in actionCall) (ai.Result, error) {
			return repo.runAction(ctx, spec, r, in)
		})
	}
	ai.RegisterReadsV2(m, token, reads)
	ai.RegisterActionsV2(m, token, writes)
}

func (repo *repository) runAction(ctx context.Context, spec actionSpec, r ai.Reader, in actionCall) (ai.Result, error) {
	if r.Scope != spec.scope || !resourceKey.MatchString(in.Target) || !slices.Equal(r.IDs, []string{in.Target}) {
		return nil, ai.ErrQuery
	}
	var out ai.Result
	if !spec.write && in.Operation == "read" || spec.write && in.Operation == "preview" {
		err := repo.read(ctx, func(s *workflowState) error {
			var err error
			out, err = s.applyAction(spec, r.ActorID, in)
			return err
		})
		return out, err
	}
	if !spec.write || in.Operation != "execute" && in.Operation != "receipt" || !resourceKey.MatchString(in.Plan) || !resourceKey.MatchString(in.Invocation) {
		return nil, ai.ErrQuery
	}
	err := pgx.BeginFunc(ctx, repo.pool, func(tx pgx.Tx) error {
		if err := repo.lockWrites(ctx, tx); err != nil {
			return err
		}
		var prior string
		var raw []byte
		err := tx.QueryRow(ctx, `SELECT request_digest,result FROM workflow_ai_receipts WHERE invocation_id=$1 AND plan_id=$2 AND actor_id=$3 AND workflow_id=$4 AND scope=$5`, in.Invocation, in.Plan, r.ActorID, in.Target, spec.scope).Scan(&prior, &raw)
		if err == nil {
			if in.Operation == "execute" && prior != fingerprint(in) {
				return ai.ErrQuery
			}
			return json.Unmarshal(raw, &out)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if in.Operation == "receipt" {
			out = ai.Result{"status": "unknown"}
			return nil
		}
		if in.Deadline <= time.Now().Unix() {
			out = ai.Result{"status": "expired"}
			return nil
		}
		s, before, err := loadState(ctx, tx)
		if err != nil {
			return err
		}
		out, err = s.applyAction(spec, r.ActorID, in)
		if err != nil || len(s.afterCommit) > 0 {
			out = ai.Result{"status": "revision_conflict"}
			return nil
		}
		// External notifications require their own permission and approval. Never
		// dispatch the interactive notification queue from an MCP mutation.
		s.notifications = nil
		if err = persistState(ctx, tx, before, s); err != nil {
			return err
		}
		if time.Now().Unix() >= in.Deadline {
			return ai.ErrQuery
		}
		_, err = tx.Exec(ctx, `INSERT INTO workflow_ai_receipts(invocation_id,plan_id,actor_id,workflow_id,scope,request_digest,result) VALUES($1,$2,$3,$4,$5,$6,$7)`, in.Invocation, in.Plan, r.ActorID, in.Target, spec.scope, fingerprint(in), out)
		return err
	})
	return out, err
}

func projection(item record, keys ...string) record {
	out := record{}
	for _, key := range keys {
		out[key] = item[key]
	}
	return out
}

func (c actionCall) allows(id string) bool {
	return resourceKey.MatchString(id) && !slices.Contains(c.Excluded, id) && (!c.Snapshot || slices.Contains(c.Allowed, id))
}

func (s *workflowState) applyAction(spec actionSpec, actor int64, c actionCall) (ai.Result, error) {
	in := c.Input
	if in == nil {
		return nil, ai.ErrQuery
	}
	p := c.Target
	now := time.Now().UTC()
	at := timestamp(now)
	owner := fmt.Sprintf("AI · %d", actor)
	var project, ticket, flow, milestone, rule record
	var subjects []record
	var rev string
	switch spec.resource {
	case "shared":
		if p != "shared" {
			return nil, ai.ErrQuery
		}
		rev = fingerprint([]string{p, spec.name})
	case "flow":
		flow = findRecord(s.entities["workflows"], p)
		if flow == nil || in["flow_id"] != p {
			return nil, ai.ErrQuery
		}
		rev = fingerprint(flow)
	default:
		project = findRecord(s.entities["projects"], p)
		if project == nil || in["project_id"] != p {
			return nil, ai.ErrQuery
		}
		rev = fingerprint(project)
		if spec.resource == "ticket_node" || spec.resource == "ticket" {
			id := stringValue(in["ticket_id"])
			ticket = findRecord(s.entities["tickets"], id)
			if !c.allows(id) || ticket == nil || ticket["project_id"] != p {
				return nil, ai.ErrQuery
			}
			rev = fingerprint([]any{ticket, s.ticketVersion(ticket)})
		}
		if spec.name == "milestone_update" {
			milestone = findRecord(s.entities["milestones"], stringValue(in["milestone_id"]))
			if milestone == nil || milestone["project_id"] != p {
				return nil, ai.ErrQuery
			}
			rev = fingerprint(milestone)
		}
		if spec.name == "automation_disable" {
			rule = findRecord(s.entities["automations"], stringValue(in["rule_id"]))
			if rule == nil || asRecord(rule["conditions"])["project_id"] != p {
				return nil, ai.ErrQuery
			}
			rev = fingerprint(rule)
		}
		if spec.name == "ticket_bulk_priority" {
			ids := normalizeStrings(in["ticket_ids"])
			if len(ids) == 0 || len(ids) > 50 || len(ids) != len(array(in["ticket_ids"])) {
				return nil, ai.ErrQuery
			}
			seen := map[string]bool{}
			for _, id := range ids {
				item := findRecord(s.entities["tickets"], id)
				if seen[id] || !c.allows(id) || item == nil || item["project_id"] != p || terminalTicket(item["status"]) {
					return nil, ai.ErrQuery
				}
				seen[id] = true
				subjects = append(subjects, item)
			}
			rev = fingerprint(subjects)
		}
	}
	if !spec.write {
		rows, err := s.actionRead(spec, c, ticket, project, flow)
		if err != nil {
			return nil, err
		}
		if rows == nil {
			rows = []record{}
		}
		return ai.Result{"revision": rev, "items": rows, "as_of": at, "next_cursor": nil}, nil
	}
	if client, ok := in["revision"]; ok && client != rev {
		return nil, ai.ErrQuery
	}
	approval := fingerprint([]any{rev, spec.name, in, s.entities["automations"]})
	if c.Operation == "execute" && c.Revision != approval {
		return nil, ai.ErrQuery
	}
	if c.Operation != "preview" && c.Operation != "execute" {
		return nil, ai.ErrQuery
	}
	lines := []string{spec.title, "目标 " + p, "仅更新模块数据，不发送通知"}
	for _, key := range []string{"ticket_id", "node_id", "target_node_id", "milestone_id", "rule_id", "version_id", "name", "title", "goal", "reason", "priority", "description"} {
		if value := stringValue(in[key]); value != "" {
			lines = append(lines, actionLabels[key]+" · "+value)
		}
	}
	if ticket != nil && !s.safeTicketAction(ticket) {
		return nil, ai.ErrQuery
	}
	out := ai.Result{"status": "succeeded"}
	var err error
	var item record
	switch spec.name {
	case "project_create":
		item, err = s.createProject(projection(in, "name", "goal"), owner, now)
		out["project_id"] = item["id"]
	case "project_update":
		if stringValue(in["name"]) == "" {
			return nil, ai.ErrQuery
		}
		updateProject(project, in, at)
		out["project_id"] = p
	case "milestone_create":
		item, err = s.createMilestone(p, projection(in, "name", "goal"), at)
		out["milestone_id"] = item["id"]
	case "milestone_update":
		if stringValue(in["name"]) == "" {
			return nil, ai.ErrQuery
		}
		updateMilestone(milestone, in, at)
		out["milestone_id"] = milestone["id"]
	case "automation_disable":
		rule["enabled"], rule["updated_at"] = false, at
		out["rule_id"] = rule["id"]
	case "ticket_bulk_priority":
		if !validPriority(stringValue(in["priority"])) {
			return nil, ai.ErrQuery
		}
		results := []record{}
		for _, t := range subjects {
			lines = append(lines, fmt.Sprintf("%s · %s", t["id"], t["title"]))
			results = append(results, record{"ticket_id": t["id"], "status": "succeeded"})
		}
		_, err = s.bulkUpdateTickets(projection(in, "ticket_ids", "priority"), at)
		out["items"] = results
	case "flow_create":
		item, err = s.createWorkflow(projection(in, "name", "description"), at)
		out["flow_id"] = item["id"]
	case "flow_draft", "flow_publish":
		version := findRecord(asRecords(flow["versions"]), stringValue(in["version_id"]))
		if version == nil || !safeVersion(version) {
			return nil, ai.ErrQuery
		}
		if spec.name == "flow_draft" {
			_, err = s.createVersion(flow, record{"source_version_id": version["id"]}, at)
		} else {
			_, err = s.publishWorkflow(flow, record{"version_id": version["id"], "publish_note": in["reason"]}, at)
		}
		out["flow_id"], out["version_id"] = p, flow["current_version_id"]
	default:
		if ticket == nil {
			return nil, ai.ErrQuery
		}
		id, node := stringValue(ticket["id"]), stringValue(in["node_id"])
		switch spec.name {
		case "ticket_update":
			if !validPriority(stringValue(in["priority"])) {
				return nil, ai.ErrQuery
			}
			_, err = s.updateTicket(ticket, projection(in, "priority", "title"), at)
		case "attach":
			lines = append(lines, fmt.Sprintf("字段 %v · %v (%v 字节) SHA256 %v", in["field_id"], in["name"], in["size"], in["sha256"]))
			out["attachment_id"], err = s.attachAI(c, ticket, at)
		case "ticket_reopen":
			_, err = s.reopenTicket(id, at)
		case "ticket_cancel":
			_, err = s.cancelTicket(id, stringValue(in["reason"]), at)
		case "node_block":
			_, err = s.blockNode(id, node, stringValue(in["reason"]), at)
		case "node_rollback":
			_, err = s.rollbackNode(id, node, stringValue(in["target_node_id"]), stringValue(in["reason"]), at)
		case "node_complete":
			_, err = s.completeNode(id, node, at)
		case "node_save":
			var values record
			values, err = s.actionValues(ticket, node, asRecords(in["fields"]))
			if err == nil {
				for _, f := range asRecords(in["fields"]) {
					lines = append(lines, fmt.Sprintf("字段 %s · %v", f["id"], f["value"]))
				}
				_, err = s.saveNode(id, node, values, at)
			}
		default:
			return nil, ai.ErrQuery
		}
		out["ticket_id"], out["ticket_status"] = id, ticket["status"]
		active := []string{}
		for _, n := range asRecords(ticket["node_instances"]) {
			if n["status"] == "ready" {
				active = append(active, stringValue(n["node_id"]))
			}
		}
		out["ready_nodes"] = active
		lines = append(lines, fmt.Sprintf("可处理节点 %d 个", len(active)))
	}
	if err != nil || len(s.afterCommit) > 0 {
		return nil, ai.ErrQuery
	}
	if c.Operation == "preview" {
		return ai.Result{"workflow_id": p, "revision": approval, "lines": lines}, nil
	}
	return out, nil
}

var actionLabels = map[string]string{"ticket_id": "工单", "node_id": "节点", "target_node_id": "回退目标", "milestone_id": "里程碑", "rule_id": "规则", "version_id": "版本", "name": "名称", "title": "标题", "goal": "目标", "reason": "原因", "priority": "优先级", "description": "说明"}
