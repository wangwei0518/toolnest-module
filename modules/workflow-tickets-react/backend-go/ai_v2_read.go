package main

import (
	"maps"
	"slices"

	"github.com/wangwei0518/toolnest-module/sdk/ai"
)

func safeVersion(v record) bool {
	if v == nil {
		return false
	}
	for _, definition := range asRecords(v["nodes"]) {
		if len(asRecords(definition["actions"])) > 0 {
			return false
		}
		for _, f := range formFields(definition) {
			if f["type"] == "script" {
				return false
			}
		}
	}
	return true
}
func (s *workflowState) safeTicketAction(ticket record) bool {
	if !safeVersion(s.ticketVersion(ticket)) {
		return false
	}
	for _, rule := range s.entities["automations"] {
		if !truthy(rule["enabled"]) {
			continue
		}
		cond := asRecord(rule["conditions"])
		p, w := stringValue(cond["project_id"]), stringValue(cond["workflow_id"])
		if (p == "" || p == ticket["project_id"]) && (w == "" || w == ticket["workflow_id"]) {
			return false
		}
	}
	return true
}
func writableField(f record) bool {
	return f != nil && !truthy(f["hidden"]) && !truthy(f["readonly"]) && stringValue(asRecord(f["reference"])["path"]) == "" && slices.Contains([]string{"text", "textarea", "number", "select", "radio", "date", "datetime", "switch", "boolean"}, stringValue(f["type"]))
}
func (s *workflowState) actionValues(ticket record, id string, changes []record) (record, error) {
	node := nodeByDefinition(ticket, id)
	version := s.ticketVersion(ticket)
	definition := findRecord(asRecords(version["nodes"]), id)
	if node == nil || definition == nil || len(changes) < 1 || len(changes) > 64 {
		return nil, ai.ErrQuery
	}
	values := maps.Clone(asRecord(node["values"]))
	if values == nil {
		values = record{}
	}
	changed := map[string]bool{}
	for _, edit := range changes {
		key := stringValue(edit["id"])
		field := findRecord(formFields(definition), key)
		if key == "" || changed[key] || !writableField(field) {
			return nil, ai.ErrQuery
		}
		switch edit["value"].(type) {
		case float64:
			if field["type"] != "number" {
				return nil, ai.ErrQuery
			}
		case bool:
			if field["type"] != "switch" && field["type"] != "boolean" {
				return nil, ai.ErrQuery
			}
		case string:
			if field["type"] == "switch" || field["type"] == "boolean" {
				return nil, ai.ErrQuery
			}
		default:
			return nil, ai.ErrQuery
		}
		changed[key] = true
		values[key] = edit["value"]
	}
	for k := range conditionalHiddenFields(ticket, version, node, values) {
		if changed[k] {
			return nil, ai.ErrQuery
		}
	}
	return values, nil
}

func (s *workflowState) actionRead(spec actionSpec, c actionCall, ticket, project, flow record) ([]record, error) {
	in := c.Input
	items := []record{}
	switch spec.name {
	case "project_get":
		items = append(items, projection(project, "id", "key", "name", "status", "goal", "updated_at"))
	case "milestones":
		for _, m := range matchingRecords(s.entities["milestones"], "project_id", c.Target) {
			row := projection(m, "id", "name", "status", "target_at", "goal")
			row["revision"] = fingerprint(m)
			items = append(items, row)
		}
	case "project_analytics":
		filtered := []record{}
		for _, item := range matchingRecords(s.entities["tickets"], "project_id", c.Target) {
			if c.allows(stringValue(item["id"])) {
				filtered = append(filtered, item)
			}
		}
		items = append(items, record{"total": len(filtered), "by_status": stateCounts(filtered, "status"), "by_priority": stateCounts(filtered, "priority")})
	case "ticket_form":
		id := stringValue(in["node_id"])
		v := s.ticketVersion(ticket)
		node := nodeByDefinition(ticket, id)
		definition := findRecord(asRecords(v["nodes"]), id)
		if node == nil || definition == nil {
			return nil, ai.ErrQuery
		}
		hidden := conditionalHiddenFields(ticket, v, node, asRecord(node["values"]))
		for _, f := range formFieldsForValidation(definition, hidden) {
			if writableField(f) || f["type"] == "file" || f["type"] == "image" {
				items = append(items, projection(f, "id", "label", "type", "required"))
			}
		}
	case "automation_list":
		for _, rule := range s.entities["automations"] {
			if asRecord(rule["conditions"])["project_id"] != c.Target {
				continue
			}
			row := projection(rule, "id", "name", "enabled", "trigger")
			row["revision"] = fingerprint(rule)
			items = append(items, row)
		}
	case "flow_versions":
		for _, v := range asRecords(flow["versions"]) {
			items = append(items, record{"id": v["id"], "version": v["version"], "status": v["status"], "graph": ruleOverview(flow, v)})
		}
	case "flow_compare":
		diff, err := compareVersions(flow, stringValue(in["base_id"]), stringValue(in["target_id"]))
		if err != nil {
			return nil, err
		}
		for _, k := range []string{"added_nodes", "removed_nodes", "changed_nodes", "added_edges", "removed_edges"} {
			for _, entry := range asRecords(diff[k]) {
				items = append(items, record{"change": k, "id": entry["id"], "name": entry["name"], "from": entry["source_node_id"], "to": entry["target_node_id"]})
			}
		}
	case "flow_simulate":
		version := findRecord(asRecords(flow["versions"]), stringValue(in["version_id"]))
		id := stringValue(in["node_id"])
		if version == nil || !safeVersion(version) {
			return nil, ai.ErrQuery
		}
		nodes := []record{}
		for _, d := range asRecords(version["nodes"]) {
			nodes = append(nodes, newTicketNode(d))
		}
		sample := record{"workflow_id": c.Target, "workflow_version_id": version["id"], "node_instances": nodes}
		source := nodeByDefinition(sample, id)
		if source == nil {
			return nil, ai.ErrQuery
		}
		if changes := asRecords(in["fields"]); len(changes) > 0 {
			values, err := s.actionValues(sample, id, changes)
			if err != nil {
				return nil, err
			}
			source["values"] = values
		}
		source["status"] = "completed"
		for _, edge := range asRecords(version["edges"]) {
			if edge["source_node_id"] == id {
				items = append(items, record{"edge_id": edge["id"], "target": edge["target_node_id"], "matched": s.edgeMatches(edge, sample, version, source), "actions_executed": false})
			}
		}
	default:
		return nil, ai.ErrQuery
	}
	return items, nil
}
