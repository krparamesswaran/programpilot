package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var day = time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)

func sampleIssues() []Issue {
	return []Issue{
		{Key: "A-1", Title: "done", Status: "Done", Owner: "x"},
		{Key: "A-2", Title: "late", Status: "In Progress", Owner: "y", Due: "2026-11-30"},
		{Key: "A-3", Title: "blocked", Status: "To Do", Owner: "z", BlockedBy: []string{"A-2"}},
		{Key: "A-4", Title: "no owner", Status: "To Do", BlockedBy: []string{"A-3"}},
		{Key: "A-5", Title: "unblocked", Status: "To Do", Owner: "q", BlockedBy: []string{"A-1"}},
	}
}

func TestMetrics(t *testing.T) {
	m := ComputeMetrics(sampleIssues(), day)
	if m.Total != 5 || m.Done != 1 || m.InProgress != 1 || m.Todo != 3 {
		t.Fatalf("counts wrong: %+v", m)
	}
	if len(m.Overdue) != 1 || m.Overdue[0].Key != "A-2" {
		t.Fatalf("overdue wrong: %+v", m.Overdue)
	}
	if len(m.Blocked) != 2 { // A-3 and A-4; A-5 depends on a done item
		t.Fatalf("blocked wrong: %+v", m.Blocked)
	}
	if len(m.Unassigned) != 1 || m.Unassigned[0].Key != "A-4" {
		t.Fatalf("unassigned wrong: %+v", m.Unassigned)
	}
	want := []string{"A-2", "A-3", "A-4"}
	if len(m.CriticalPath) != 3 || m.CriticalPath[0] != want[0] || m.CriticalPath[2] != want[2] {
		t.Fatalf("critical path wrong: %v", m.CriticalPath)
	}
}

func TestHealthCountsEachItemOnce(t *testing.T) {
	m := ComputeMetrics(sampleIssues(), day)
	h, why := Health(m) // risky unique = A-2, A-3, A-4 = 3 of 4 open
	if h != "Off track" || why != "3 of 4 open items are overdue or blocked" {
		t.Fatalf("got %s, %s", h, why)
	}
}

func TestCheckStatusFlagsInventedAndMissed(t *testing.T) {
	is := sampleIssues()
	m := ComputeMetrics(is, day)
	invented, missed := CheckStatus("A-2 is late and ZZ-9 needs help", is, m)
	if len(invented) != 1 || invented[0] != "ZZ-9" {
		t.Fatalf("invented: %v", invented)
	}
	if len(missed) != 2 { // A-3 and A-4 are blocked but not mentioned
		t.Fatalf("missed: %v", missed)
	}
}

func TestHeuristicExtract(t *testing.T) {
	e := HeuristicExtract("- Decision: ship it\n- Action: @Asha to verify DNS by Friday\n- Risk: email may slip. Ravi owns it. Mitigation: ship download-only\nsome chatter")
	if len(e.Decisions) != 1 || len(e.Actions) != 1 || len(e.Risks) != 1 {
		t.Fatalf("got %+v", e)
	}
	if e.Actions[0].Owner != "Asha" || e.Actions[0].Due != "Friday" {
		t.Fatalf("action: %+v", e.Actions[0])
	}
	if e.Risks[0].Owner != "Ravi" || e.Risks[0].Mitigation != "ship download-only" || e.Risks[0].Risk != "email may slip. Ravi owns it." {
		t.Fatalf("risk: %+v", e.Risks[0])
	}
}

func TestEvalScoring(t *testing.T) {
	gold := Extraction{Actions: []Action{{Task: "Verify sender domain for SendGrid", Owner: "Asha"}, {Task: "Send survey to leads", Owner: "Param"}}}
	pred := Extraction{Actions: []Action{{Task: "verify the SendGrid sender domain", Owner: "@asha"}, {Task: "order pizza", Owner: "Bob"}}}
	a, _ := EvalExtraction(gold, pred)
	if a.Matched != 1 || a.OwnerCorrect != 1 || a.Precision() != 0.5 || a.Recall() != 0.5 {
		t.Fatalf("score: %+v", a)
	}
}

func TestRaidMergeDedupesAndCloses(t *testing.T) {
	var r RaidLog
	e := Extraction{Meeting: "m1", Actions: []Action{{Task: "Do X", Owner: "A"}}, Risks: []Risk{{Risk: "Y may slip"}}}
	if n := r.Merge(e, day); n != 2 {
		t.Fatalf("first merge added %d", n)
	}
	if n := r.Merge(e, day); n != 0 {
		t.Fatalf("duplicate merge added %d", n)
	}
	if len(r.OpenUnowned()) != 1 {
		t.Fatalf("unowned: %+v", r.OpenUnowned())
	}
	if !r.Close("A-001") || r.Entries[0].Status != "closed" {
		t.Fatalf("close failed: %+v", r.Entries)
	}
	path := filepath.Join(t.TempDir(), "raid.json")
	if err := r.Save(path); err != nil {
		t.Fatal(err)
	}
	back, err := LoadRaid(path)
	if err != nil || len(back.Entries) != 2 {
		t.Fatalf("reload: %v %+v", err, back)
	}
}

func TestLoadIssuesGitHubHeaders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gh.csv")
	os.WriteFile(path, []byte("\uFEFFnumber,title,state,assignee,milestone,depends_on\n12,Fix login,open,ana,2026-12-01,10 11\n"), 0o644)
	is, err := LoadIssues(path)
	if err != nil || len(is) != 1 || is[0].Key != "12" || is[0].Owner != "ana" || len(is[0].BlockedBy) != 2 {
		t.Fatalf("got %v %+v", err, is)
	}
}

func TestClaudeExtractWithMockServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test" || r.URL.Path != "/v1/messages" {
			t.Errorf("bad request: %s %v", r.URL.Path, r.Header)
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["model"] != "test-model" {
			t.Errorf("model not sent: %v", body["model"])
		}
		w.Write([]byte(`{"content":[{"type":"text","text":"Here you go:\n{\"decisions\":[\"ship\"],\"actions\":[{\"task\":\"verify DNS\",\"owner\":\"Asha\",\"due\":\"Dec 3\"}],\"risks\":[{\"risk\":\"email slips\",\"owner\":\"Param\",\"mitigation\":\"\"}]}"}]}`))
	}))
	defer srv.Close()
	c := &Claude{APIKey: "test", Model: "test-model", BaseURL: srv.URL, HTTP: srv.Client()}
	e, engine, err := ExtractNotes(c, "m", "notes")
	if err != nil || engine != "claude:test-model" || len(e.Actions) != 1 || e.Actions[0].Owner != "Asha" || len(e.Risks) != 1 {
		t.Fatalf("got %v %s %+v", err, engine, e)
	}
}
