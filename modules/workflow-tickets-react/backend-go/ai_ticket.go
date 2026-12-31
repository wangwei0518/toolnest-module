package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/wangwei0518/toolnest-module/sdk/ai"
)

// No implicit notifications on this path. Reject automation and executable
// fields rather than allowing the approval to trigger unreviewed effects.
func (s *workflowState) aiTicket(in ruleInput, actor int64, execute bool) (ai.Result, error) {
	projectID, wid, ok := strings.Cut(in.Workflow, "/")
	if !ok || projectID != "" && !resourceKey.MatchString(projectID) || !resourceKey.MatchString(wid) || strings.TrimSpace(in.Title) == "" || len(in.Title) > 240 {
		return nil, ai.ErrQuery
	}
	project, _, err := s.resolveScope(projectID, "")
	if err != nil {
		return nil, err
	}
	w, err := s.workflow(wid)
	if err != nil {
		return nil, err
	}
	v := publishedVersion(w)
	if v == nil {
		return nil, ai.ErrQuery
	}
	for _, a := range s.entities["automations"] {
		if !truthy(a["enabled"]) {
			continue
		}
		conditions := objectOrEmpty(a["conditions"])
		p, f := stringValue(conditions["project_id"]), stringValue(conditions["workflow_id"])
		if (p == "" || p == projectID) && (f == "" || f == wid) {
			return nil, ai.ErrQuery
		}
	}
	for _, node := range asRecords(v["nodes"]) {
		if len(asRecords(node["actions"])) != 0 {
			return nil, ai.ErrQuery
		}
		for _, field := range formFields(node) {
			if field["type"] == "script" {
				return nil, ai.ErrQuery
			}
		}
	}
	revision := fingerprint([]any{project, v, s.entities["automations"], in.Title, in.Incident, in.Notify})
	if !execute {
		assignment := "不归属项目"
		if projectID != "" {
			assignment = fmt.Sprintf("项目 %s · %s", project["name"], projectID)
		}
		lines := []string{"创建工单 · " + in.Title, assignment, fmt.Sprintf("流程 %s · 已发布版本 %s", w["name"], v["id"]), "无匹配的启用自动化，不发送模块通知"}
		if in.Notify {
			lines = append(lines, "另向全站共享通知中心发送工单编号，不发送失败日志")
		}
		return ai.Result{"workflow_id": in.Workflow, "revision": revision, "lines": lines}, nil
	}
	if in.Revision != revision {
		return nil, ai.ErrQuery
	}
	actorName := fmt.Sprintf("AI · %d", actor)
	ticket, err := s.createTicketFromVersion(w, v, record{"title": in.Title, "project_id": projectID, "owner_name": actorName}, actorName, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil || len(s.notifications) != 0 || len(s.afterCommit) != 0 {
		return nil, ai.ErrQuery
	}
	return ai.Result{"status": "succeeded", "ticket_id": ticket["id"], "number": ticket["number"], "incident": in.Incident, "notify": in.Notify}, nil
}
