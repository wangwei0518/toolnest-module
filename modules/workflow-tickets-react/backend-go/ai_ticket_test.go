package main

import "testing"

func TestAITicket(t *testing.T) {
	s := newState()
	w := defaultWorkflow("处理", "", nil, "2026-01-01", true)
	s.entities["workflows"] = []record{w}
	s.entities["projects"] = []record{{"id": "support", "key": "SUP", "name": "支持"}}
	input := ruleInput{Workflow: "support/" + stringValue(w["id"]), Title: "问题"}
	p, e := s.aiTicket(input, 1, false)
	if e != nil || len(s.entities["tickets"]) != 0 {
		t.Fatal(p, e)
	}
	input.Revision = p["revision"].(string)
	s.entities["automations"] = []record{{"enabled": true, "trigger": "ticket_created"}}
	if _, e = s.aiTicket(input, 1, true); e == nil {
		t.Fatal("automation accepted")
	}
	s.entities["automations"] = []record{}
	result, e := s.aiTicket(input, 1, true)
	if e != nil || result["ticket_id"] == nil || len(s.entities["tickets"]) != 1 {
		t.Fatal(result, e)
	}
}
