package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/wangwei0518/toolnest-module/sdk/ai"
)

// The model never supplies a graph, action, URL or arbitrary expression.
type ruleInput struct {
	Title      string `json:"title,omitempty"`
	Incident   string `json:"incident,omitempty"`
	Notify     bool   `json:"notify,omitempty"`
	Operation  string `json:"operation"`
	Workflow   string `json:"workflow_id"`
	Version    string `json:"version_id"`
	Edge       string `json:"edge_id"`
	Field      string `json:"field_id"`
	Threshold  *int64 `json:"threshold"`
	Revision   string `json:"revision"`
	Invocation string `json:"invocation_id"`
	Plan       string `json:"plan_id"`
	Deadline   int64  `json:"deadline"`
}

func fingerprint(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (repo *repository) workflowAI(ctx context.Context, r ai.Reader, in ruleInput) (ai.Result, error) {
	ticket := r.Scope == "workflow.tickets.create"
	if (!ticket && !resourceKey.MatchString(in.Workflow)) || !slices.Contains(r.IDs, in.Workflow) {
		return nil, ai.ErrQuery
	}
	publish := r.Scope == "workflow.publish"
	var result ai.Result
	if in.Operation == "get" || in.Operation == "preview" {
		err := repo.read(ctx, func(state *workflowState) error {
			var err error
			if ticket {
				result, err = state.aiTicket(in, r.ActorID, false)
			} else {
				result, err = state.ruleChange(in, publish, false)
			}
			return err
		})
		return result, err
	}
	if (in.Operation != "execute" && in.Operation != "receipt") || !resourceKey.MatchString(in.Invocation) || !resourceKey.MatchString(in.Plan) {
		return nil, ai.ErrQuery
	}
	err := pgx.BeginFunc(ctx, repo.pool, func(tx pgx.Tx) error {
		if err := repo.lockWrites(ctx, tx); err != nil {
			return err
		}
		var prior string
		var data []byte
		err := tx.QueryRow(ctx, `SELECT request_digest,result FROM workflow_ai_receipts WHERE invocation_id=$1 AND plan_id=$2 AND actor_id=$3 AND workflow_id=$4 AND scope=$5`, in.Invocation, in.Plan, r.ActorID, in.Workflow, r.Scope).Scan(&prior, &data)
		if err == nil {
			if in.Operation == "execute" && prior != fingerprint(in) {
				return ai.ErrQuery
			}
			return json.Unmarshal(data, &result)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if in.Operation == "receipt" {
			result = ai.Result{"status": "unknown"}
			return nil
		}
		if in.Deadline <= time.Now().Unix() {
			result = ai.Result{"status": "expired"}
			return nil
		}
		state, before, err := loadState(ctx, tx)
		if err != nil {
			return err
		}
		if ticket {
			if in.Incident != "" {
				var priorWorkflow string
				var old []byte
				e := tx.QueryRow(ctx, `SELECT workflow_id,result FROM workflow_ai_receipts WHERE scope=$1 AND result->>'incident'=$2 LIMIT 1`, r.Scope, in.Incident).Scan(&priorWorkflow, &old)
				if e == nil {
					if e = json.Unmarshal(old, &result); e != nil {
						return e
					}
					preview, checkErr := state.aiTicket(in, r.ActorID, false)
					if checkErr != nil || priorWorkflow != in.Workflow || preview["revision"] != in.Revision {
						return ai.ErrQuery
					}
					result["reused"] = true
					result["notify"] = in.Notify
				} else if !errors.Is(e, pgx.ErrNoRows) {
					return e
				}
			}
			if result == nil {
				result, err = state.aiTicket(in, r.ActorID, true)
			}
		} else {
			result, err = state.ruleChange(in, publish, true)
		}
		if err != nil {
			result = ai.Result{"status": "revision_conflict"}
			return nil
		}
		if err = persistState(ctx, tx, before, state); err != nil {
			return err
		}
		if time.Now().Unix() >= in.Deadline {
			return ai.ErrQuery
		}
		_, err = tx.Exec(ctx, `INSERT INTO workflow_ai_receipts(invocation_id,plan_id,actor_id,workflow_id,scope,request_digest,result) VALUES($1,$2,$3,$4,$5,$6,$7)`, in.Invocation, in.Plan, r.ActorID, in.Workflow, r.Scope, fingerprint(in), result)
		return err
	})
	return result, err
}

func ruleOverview(w, v record) ai.Result {
	nodes := []record{}
	edges := []record{}
	for _, n := range asRecords(v["nodes"]) {
		fields := []record{}
		for _, f := range formFields(n) {
			if f["type"] == "number" && f["hidden"] != true {
				fields = append(fields, record{"id": f["id"], "label": f["label"]})
			}
		}
		nodes = append(nodes, record{"id": n["id"], "name": n["name"], "number_fields": fields})
	}
	for _, e := range asRecords(v["edges"]) {
		info := record{"id": e["id"], "from": e["source_node_id"], "to": e["target_node_id"], "mode": e["condition_mode"]}
		if rule := asRecord(e["condition"]); rule["kind"] == "value_compare" && rule["operator_value"] == ">" {
			info["field_id"] = rule["field_id"]
			info["threshold"] = numberOrZero(rule["value"])
		}
		edges = append(edges, info)
	}
	return ai.Result{"workflow_id": w["id"], "name": w["name"], "version_id": v["id"], "status": v["status"], "nodes": nodes, "edges": edges, "revision": fingerprint(w)}
}

// Only one numeric route may differ from the current published graph.
// This also prevents publishing unrelated Web edits under a narrower diff.
func checkRuleGraph(v, base record, edgeID string) (record, record, error) {
	nodes, edges := asRecords(v["nodes"]), asRecords(v["edges"])
	if validateGraph(nodes, edges) != nil || validateVisibilityRules(nodes, edges) != nil || fingerprint(nodes) != fingerprint(base["nodes"]) {
		return nil, nil, ai.ErrQuery
	}
	for _, node := range nodes {
		if len(asRecords(node["actions"])) > 0 {
			return nil, nil, ai.ErrQuery
		}
		for _, f := range formFields(node) {
			if f["type"] == "script" || f["reference"] != nil {
				return nil, nil, ai.ErrQuery
			}
		}
	}
	old := asRecords(base["edges"])
	if len(old) != len(edges) {
		return nil, nil, ai.ErrQuery
	}
	var selected, source record
	for i, e := range edges {
		a, b := maps.Clone(e), maps.Clone(old[i])
		if e["id"] == edgeID {
			if selected != nil || edgeID == "" {
				return nil, nil, ai.ErrQuery
			}
			selected, source = e, old[i]
			for _, k := range []string{"condition_mode", "condition"} {
				delete(a, k)
				delete(b, k)
			}
		}
		if fingerprint(a) != fingerprint(b) {
			return nil, nil, ai.ErrQuery
		}
	}
	if selected == nil {
		return nil, nil, ai.ErrQuery
	}
	return selected, source, nil
}

func numericRule(field string, n int64) record {
	return record{"type": "rule", "kind": "value_compare", "field_id": field, "operator_value": ">", "value": n}
}

func describeRule(edge record, field string) (string, error) {
	cond := asRecord(edge["condition"])
	if len(cond) == 0 && (edge["condition_mode"] == nil || edge["condition_mode"] == "unconditional" || edge["condition_mode"] == "") {
		return "无条件", nil
	}
	n := int64(numberOrZero(cond["value"]))
	if edge["condition_mode"] != "conditional" || fingerprint(cond) != fingerprint(numericRule(field, n)) {
		return "", ai.ErrQuery
	}
	return fmt.Sprintf("大于 %d", n), nil
}

func (state *workflowState) ruleChange(in ruleInput, publish, execute bool) (ai.Result, error) {
	w, err := state.workflow(in.Workflow)
	if err != nil || w["status"] == "archived" {
		return nil, ai.ErrQuery
	}
	current := stringValue(w["current_version_id"])
	v := findRecord(asRecords(w["versions"]), current)
	if v == nil {
		return nil, ai.ErrQuery
	}
	if in.Operation == "get" {
		return ruleOverview(w, v), nil
	}
	revision := fingerprint(w)
	if revision == "" || in.Revision != revision || current != in.Version || in.Version == "" {
		return nil, ai.ErrQuery
	}
	base := publishedVersion(w)
	if base == nil || (v["status"] != "draft" && v["status"] != "published") || publish && v["status"] != "draft" {
		return nil, ai.ErrQuery
	}
	// Build candidates on detached JSON, including the edge maps shared by addDraft.
	var candidate record
	raw, err := json.Marshal(v)
	if err != nil || decodeJSON(raw, &candidate) != nil {
		return nil, ai.ErrQuery
	}
	edge, original, err := checkRuleGraph(candidate, base, in.Edge)
	if err != nil {
		return nil, err
	}
	nodes := asRecords(candidate["nodes"])
	source := findRecord(nodes, stringValue(edge["source_node_id"]))
	target := findRecord(nodes, stringValue(edge["target_node_id"]))
	if publish {
		in.Field = stringValue(asRecord(edge["condition"])["field_id"])
	}
	field := findRecord(formFields(source), in.Field)
	if in.Field == "" || field == nil || field["type"] != "number" || field["hidden"] == true {
		return nil, ai.ErrQuery
	}
	previous := edge
	if publish {
		previous = original
	}
	before, err := describeRule(previous, in.Field)
	if err != nil {
		return nil, err
	}
	if !publish {
		if in.Threshold == nil || *in.Threshold < 0 || *in.Threshold > 1000000000000 {
			return nil, ai.ErrQuery
		}
		edge["condition_mode"] = "conditional"
		edge["condition"] = numericRule(in.Field, *in.Threshold)
	}
	after, err := describeRule(edge, in.Field)
	if err != nil || after == before {
		return nil, ai.ErrQuery
	}
	if _, _, err = checkRuleGraph(candidate, base, in.Edge); err != nil {
		return nil, err
	}
	n := int64(numberOrZero(asRecord(edge["condition"])["value"]))
	tests := []record{}
	for _, value := range []any{n - 1, n, n + 1, nil} {
		node := record{"node_id": source["id"], "values": record{in.Field: value}, "status": "completed"}
		match := state.edgeMatches(edge, record{"node_instances": []record{node}}, candidate, node)
		tests = append(tests, record{"value": value, "matches": match})
	}
	matched, known := state.evaluateFormRule(asRecord(edge["condition"]), record{}, record{}, map[string]bool{in.Field: true}, false)
	if matched || known {
		return nil, ai.ErrQuery
	}
	if !execute {
		return ai.Result{"name": w["name"], "workflow_id": in.Workflow, "version_id": in.Version, "revision": revision, "published_id": base["id"], "source": source["name"], "target": target["name"], "field": field["label"], "field_id": in.Field, "edge_id": in.Edge, "before": before, "after": after, "tests": tests, "hidden": "unknown", "impact": "仅校验该连线与完整图结构，不模拟整个流程。不会迁移旧工单或执行节点动作。"}, nil
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if publish {
		if _, err := state.publishWorkflow(w, record{"version_id": in.Version, "publish_note": "AI 计划经管理员审批"}, now); err != nil {
			return nil, err
		}
	} else {
		if v["status"] == "published" {
			v = addDraft(w, v, "AI 计划经管理员审批", now)
		}
		v["edges"] = candidate["edges"]
		w["updated_at"] = now
	}
	return ai.Result{"status": "succeeded", "version_id": v["id"], "version_status": v["status"], "workflow_id": w["id"], "revision": fingerprint(w)}, nil
}
