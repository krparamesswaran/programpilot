package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// RaidEntry is one row of the RAID log (Risks, Actions, Issues, Decisions).
type RaidEntry struct {
	ID         string `json:"id"`
	Type       string `json:"type"` // risk | action | decision
	Text       string `json:"text"`
	Owner      string `json:"owner,omitempty"`
	Due        string `json:"due,omitempty"`
	Mitigation string `json:"mitigation,omitempty"`
	Status     string `json:"status"` // open | closed
	Source     string `json:"source"` // meeting it came from
	Added      string `json:"added"`
}

// RaidLog is the single source of truth, stored as JSON.
type RaidLog struct {
	Entries []RaidEntry `json:"entries"`
}

func LoadRaid(path string) (RaidLog, error) {
	var r RaidLog
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(b, &r)
}

func (r RaidLog) Save(path string) error {
	b, _ := json.MarshalIndent(r, "", "  ")
	return os.WriteFile(path, b, 0o644)
}

func normalize(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// Merge adds new items from a meeting, skipping ones already logged. Returns how many were added.
func (r *RaidLog) Merge(e Extraction, today time.Time) int {
	seen := map[string]bool{}
	for _, x := range r.Entries {
		seen[x.Type+"|"+normalize(x.Text)] = true
	}
	added := 0
	add := func(x RaidEntry) {
		k := x.Type + "|" + normalize(x.Text)
		if seen[k] || strings.TrimSpace(x.Text) == "" {
			return
		}
		seen[k] = true
		x.ID = fmt.Sprintf("%s-%03d", strings.ToUpper(x.Type[:1]), len(r.Entries)+1)
		x.Status, x.Source, x.Added = "open", e.Meeting, today.Format("2006-01-02")
		r.Entries = append(r.Entries, x)
		added++
	}
	for _, d := range e.Decisions {
		add(RaidEntry{Type: "decision", Text: d})
	}
	for _, a := range e.Actions {
		add(RaidEntry{Type: "action", Text: a.Task, Owner: a.Owner, Due: a.Due})
	}
	for _, k := range e.Risks {
		add(RaidEntry{Type: "risk", Text: k.Risk, Owner: k.Owner, Mitigation: k.Mitigation})
	}
	return added
}

// Close marks an entry closed by ID.
func (r *RaidLog) Close(id string) bool {
	for i := range r.Entries {
		if strings.EqualFold(r.Entries[i].ID, id) {
			r.Entries[i].Status = "closed"
			return true
		}
	}
	return false
}

// Markdown renders the open log grouped by type, plus actions with no owner.
func (r RaidLog) Markdown() string {
	var b strings.Builder
	b.WriteString("# RAID log\n")
	for _, t := range []string{"risk", "action", "decision"} {
		var rows []RaidEntry
		for _, x := range r.Entries {
			if x.Type == t && x.Status == "open" {
				rows = append(rows, x)
			}
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
		fmt.Fprintf(&b, "\n## Open %ss (%d)\n", t, len(rows))
		if t == "decision" {
			for _, x := range rows {
				fmt.Fprintf(&b, "- %s %s (%s)\n", x.ID, x.Text, x.Source)
			}
			continue
		}
		b.WriteString("| ID | Item | Owner | Due | Mitigation | Source |\n|---|---|---|---|---|---|\n")
		for _, x := range rows {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n", x.ID, x.Text, x.Owner, x.Due, x.Mitigation, x.Source)
		}
	}
	return b.String()
}

// OpenUnowned lists open actions and risks without a DRI.
func (r RaidLog) OpenUnowned() []RaidEntry {
	var out []RaidEntry
	for _, x := range r.Entries {
		if x.Status == "open" && x.Type != "decision" && (x.Owner == "" || strings.EqualFold(x.Owner, "unassigned")) {
			out = append(out, x)
		}
	}
	return out
}
