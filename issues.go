package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// Issue is one work item from a Jira or GitHub CSV export, normalized to one schema.
type Issue struct {
	Key       string
	Title     string
	Status    string
	Owner     string
	Due       string
	Priority  string
	BlockedBy []string
}

// Header names used by Jira and GitHub exports, mapped to our fields.
var fieldAliases = map[string][]string{
	"key":        {"issue key", "key", "number", "id"},
	"title":      {"summary", "title"},
	"status":     {"status", "state"},
	"owner":      {"assignee", "owner"},
	"due":        {"due date", "due", "milestone"},
	"priority":   {"priority", "labels"},
	"blocked_by": {"blocked by", "blocked_by", "depends on", "depends_on"},
}

// LoadIssues reads a CSV export and returns normalized issues.
func LoadIssues(path string) ([]Issue, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("%s has no issue rows", path)
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		h = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\uFEFF")))
		for field, names := range fieldAliases {
			for _, n := range names {
				if h == n {
					if _, seen := col[field]; !seen {
						col[field] = i
					}
				}
			}
		}
	}
	get := func(row []string, field string) string {
		i, ok := col[field]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	var out []Issue
	for _, row := range rows[1:] {
		is := Issue{
			Key: get(row, "key"), Title: get(row, "title"), Status: get(row, "status"),
			Owner: get(row, "owner"), Due: get(row, "due"), Priority: get(row, "priority"),
		}
		for _, b := range strings.FieldsFunc(get(row, "blocked_by"), func(r rune) bool { return r == ';' || r == ',' || r == ' ' }) {
			is.BlockedBy = append(is.BlockedBy, strings.TrimSpace(b))
		}
		if is.Title != "" {
			out = append(out, is)
		}
	}
	return out, nil
}

func isDone(status string) bool {
	s := strings.ToLower(status)
	return s == "done" || s == "closed" || s == "resolved"
}

// Metrics are the deterministic program health numbers. The model never invents these.
type Metrics struct {
	Total, Done, InProgress, Todo int
	Overdue, Blocked, Unassigned  []Issue
	CriticalPath                  []string
	PercentDone                   float64
}

// ComputeMetrics derives status counts, overdue, blocked and unassigned work, and the critical path.
func ComputeMetrics(issues []Issue, today time.Time) Metrics {
	m := Metrics{Total: len(issues)}
	open := map[string]bool{}
	for _, is := range issues {
		if !isDone(is.Status) {
			open[is.Key] = true
		}
	}
	for _, is := range issues {
		s := strings.ToLower(is.Status)
		switch {
		case isDone(s):
			m.Done++
			continue
		case strings.Contains(s, "progress") || strings.Contains(s, "review"):
			m.InProgress++
		default:
			m.Todo++
		}
		if is.Owner == "" {
			m.Unassigned = append(m.Unassigned, is)
		}
		if d, err := time.Parse("2006-01-02", is.Due); err == nil && d.Before(today) {
			m.Overdue = append(m.Overdue, is)
		}
		for _, b := range is.BlockedBy {
			if open[b] {
				m.Blocked = append(m.Blocked, is)
				break
			}
		}
	}
	if m.Total > 0 {
		m.PercentDone = 100 * float64(m.Done) / float64(m.Total)
	}
	m.CriticalPath = criticalPath(issues)
	return m
}

// criticalPath returns the longest chain of open issues linked by blocked_by.
func criticalPath(issues []Issue) []string {
	byKey := map[string]Issue{}
	for _, is := range issues {
		if !isDone(is.Status) && is.Key != "" {
			byKey[is.Key] = is
		}
	}
	memo := map[string][]string{}
	var longest func(k string, seen map[string]bool) []string
	longest = func(k string, seen map[string]bool) []string {
		if p, ok := memo[k]; ok {
			return p
		}
		seen[k] = true
		best := []string{}
		for _, b := range byKey[k].BlockedBy {
			if _, ok := byKey[b]; ok && !seen[b] {
				if p := longest(b, seen); len(p) > len(best) {
					best = p
				}
			}
		}
		delete(seen, k)
		path := append(append([]string{}, best...), k)
		memo[k] = path
		return path
	}
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var best []string
	for _, k := range keys {
		if p := longest(k, map[string]bool{}); len(p) > len(best) {
			best = p
		}
	}
	if len(best) < 2 {
		return nil
	}
	return best
}

// IssuesText is a compact view of the issues for the model prompt.
func IssuesText(issues []Issue) string {
	var b strings.Builder
	for _, is := range issues {
		owner := is.Owner
		if owner == "" {
			owner = "UNASSIGNED"
		}
		fmt.Fprintf(&b, "[%s] %s | status=%s | owner=%s", is.Key, is.Title, is.Status, owner)
		if is.Due != "" {
			fmt.Fprintf(&b, " | due=%s", is.Due)
		}
		if is.Priority != "" {
			fmt.Fprintf(&b, " | priority=%s", is.Priority)
		}
		if len(is.BlockedBy) > 0 {
			fmt.Fprintf(&b, " | blocked_by=%s", strings.Join(is.BlockedBy, ","))
		}
		b.WriteString("\n")
	}
	return b.String()
}
