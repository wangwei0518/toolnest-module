package main

import "testing"

func TestAITicketWithoutProject(t *testing.T) {
	s := newState()
	w := defaultWorkflow("反馈", "", nil, "2025-01-01", true)
	s.entities["workflows"] = []record{w}
	in := ruleInput{Workflow: "/" + stringValue(w["id"]), Title: "独立工单"}
	preview, err := s.aiTicket(in, 1, false)
	if err != nil || preview["lines"].([]string)[1] != "不归属项目" {
		t.Fatal(preview, err)
	}
	in.Revision = preview["revision"].(string)
	out, err := s.aiTicket(in, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	row := findRecord(s.entities["tickets"], stringValue(out["ticket_id"]))
	if row == nil || row["project_id"] != nil || row["milestone_id"] != nil {
		t.Fatal(row)
	}
	in.Workflow = "missing" + in.Workflow
	if _, err := s.aiTicket(in, 1, false); err == nil {
		t.Fatal("unknown project silently dropped")
	}
}

func TestAIRules(t *testing.T) {
	s := newState()
	w := defaultWorkflow("费用审批", "", nil, "2025-01-01", true)
	s.entities["workflows"] = []record{w}
	v := publishedVersion(w)
	nodes := asRecords(v["nodes"])
	formFields(nodes[0])[0]["type"] = "number"
	edge := asRecords(v["edges"])[0]
	n := int64(500)
	in := ruleInput{Workflow: stringValue(w["id"]), Version: stringValue(v["id"]), Field: "context", Edge: stringValue(edge["id"]), Threshold: &n, Revision: fingerprint(w)}
	preview, err := s.ruleChange(in, false, false)
	if err != nil || fingerprint(w) != in.Revision {
		t.Fatal("preview", err)
	}
	tests := asRecords(preview["tests"])
	for i, expect := range []bool{false, false, true, false} {
		if tests[i]["matches"] != expect {
			t.Fatal(tests)
		}
	}
	if preview["hidden"] != "unknown" {
		t.Fatal("hidden field outcome")
	}
	saved, err := s.ruleChange(in, false, true)
	if err != nil || publishedVersion(w)["id"] != v["id"] || edge["condition"] != nil {
		t.Fatal("draft changed base", err)
	}
	if _, err := s.ruleChange(in, false, true); err == nil {
		t.Fatal("stale baseline")
	}
	in.Version = stringValue(saved["version_id"])
	in.Revision = fingerprint(w)
	if _, err := s.ruleChange(in, true, false); err != nil {
		t.Fatal(err)
	}
	draft := findRecord(asRecords(w["versions"]), in.Version)
	asRecord(asRecords(draft["edges"])[0]["condition"])["value"] = 501
	if _, err := s.ruleChange(in, true, true); err == nil {
		t.Fatal("accepted stale publish")
	}
	in.Revision = fingerprint(w)
	if _, err := s.ruleChange(in, true, true); err != nil || publishedVersion(w)["id"] != in.Version {
		t.Fatal("publish", err)
	}
}
