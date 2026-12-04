package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

const statusSystem = `You are a technical program manager writing a weekly status report.
You get program FACTS (computed, always correct), the issue list and the open RAID log.
Write two sections in Markdown:
## Executive summary
Exactly 3 lines: overall health (On track / At risk / Off track) with the reason, the top risk with its owner, and the decision or help needed from leadership.
## Engineering detail
Progress, critical path, blocked and overdue work with owners and issue keys, and next steps.
Rules: use only numbers from FACTS. Only cite issue keys that appear in the issue list. Name an owner for every risk; write UNASSIGNED if there is none. No filler.`

// Facts renders the deterministic metrics the model must rely on.
func Facts(m Metrics, unowned []RaidEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "total=%d done=%d in_progress=%d todo=%d percent_done=%.0f%%\n", m.Total, m.Done, m.InProgress, m.Todo, m.PercentDone)
	list := func(name string, xs []Issue) {
		keys := []string{}
		for _, x := range xs {
			keys = append(keys, x.Key)
		}
		fmt.Fprintf(&b, "%s(%d)=%s\n", name, len(xs), strings.Join(keys, ","))
	}
	list("overdue", m.Overdue)
	list("blocked", m.Blocked)
	list("unassigned", m.Unassigned)
	fmt.Fprintf(&b, "critical_path=%s\n", strings.Join(m.CriticalPath, " -> "))
	fmt.Fprintf(&b, "raid_items_without_owner=%d\n", len(unowned))
	return b.String()
}

// Health is a simple, explainable rule so the call is consistent week to week.
func Health(m Metrics) (string, string) {
	open := m.Total - m.Done
	if open == 0 {
		return "On track", "all work is done"
	}
	riskySet := map[string]bool{}
	for _, x := range append(append([]Issue{}, m.Overdue...), m.Blocked...) {
		riskySet[x.Key] = true
	}
	risky := len(riskySet)
	switch {
	case float64(risky) >= 0.3*float64(open):
		return "Off track", fmt.Sprintf("%d of %d open items are overdue or blocked", risky, open)
	case risky > 0 || len(m.Unassigned) > 0:
		return "At risk", fmt.Sprintf("%d overdue, %d blocked, %d unassigned", len(m.Overdue), len(m.Blocked), len(m.Unassigned))
	default:
		return "On track", "no overdue, blocked or unassigned work"
	}
}

// DraftStatus writes the report with Claude, or a template when offline.
func DraftStatus(c *Claude, issues []Issue, raid RaidLog, today time.Time) (string, string, error) {
	m := ComputeMetrics(issues, today)
	facts := Facts(m, raid.OpenUnowned())
	if c == nil {
		return templateStatus(m, raid), "template", nil
	}
	user := "FACTS\n" + facts + "\nISSUES\n" + IssuesText(issues) + "\nOPEN RAID LOG\n" + raid.Markdown()
	out, err := c.Ask(statusSystem, user, 1500)
	if err != nil {
		return "", "", err
	}
	return out, "claude:" + c.Model, nil
}

func templateStatus(m Metrics, raid RaidLog) string {
	h, why := Health(m)
	var b strings.Builder
	b.WriteString("## Executive summary\n")
	fmt.Fprintf(&b, "- Health: %s (%s). %.0f%% of %d items done.\n", h, why, m.PercentDone, m.Total)
	top := "none logged"
	for _, x := range raid.Entries {
		if x.Type == "risk" && x.Status == "open" {
			top = fmt.Sprintf("%s (owner: %s)", x.Text, x.Owner)
			break
		}
	}
	fmt.Fprintf(&b, "- Top risk: %s.\n", top)
	ask := "no decision needed this week"
	if len(m.Unassigned) > 0 {
		ask = fmt.Sprintf("assign owners for %d unowned items", len(m.Unassigned))
	}
	fmt.Fprintf(&b, "- Ask: %s.\n\n## Engineering detail\n", ask)
	section := func(title string, xs []Issue) {
		fmt.Fprintf(&b, "**%s (%d)**\n", title, len(xs))
		for _, x := range xs {
			owner := x.Owner
			if owner == "" {
				owner = "UNASSIGNED"
			}
			fmt.Fprintf(&b, "- [%s] %s (owner: %s, due: %s)\n", x.Key, x.Title, owner, x.Due)
		}
	}
	section("Overdue", m.Overdue)
	section("Blocked", m.Blocked)
	section("Unassigned", m.Unassigned)
	if len(m.CriticalPath) > 0 {
		fmt.Fprintf(&b, "**Critical path:** %s\n", strings.Join(m.CriticalPath, " -> "))
	}
	return b.String()
}

var reKey = regexp.MustCompile(`\b[A-Z][A-Z0-9]*-\d+\b`)

// CheckStatus flags issue keys in the report that do not exist (hallucinated) and
// overdue or blocked keys the report never mentions (missed).
func CheckStatus(report string, issues []Issue, m Metrics) (invented, missed []string) {
	known := map[string]bool{}
	for _, is := range issues {
		known[is.Key] = true
	}
	cited := map[string]bool{}
	for _, k := range reKey.FindAllString(report, -1) {
		cited[k] = true
		if !known[k] {
			invented = append(invented, k)
		}
	}
	for _, xs := range [][]Issue{m.Overdue, m.Blocked} {
		for _, x := range xs {
			if !cited[x.Key] {
				missed = append(missed, x.Key)
			}
		}
	}
	sort.Strings(invented)
	return dedupe(invented), dedupe(missed)
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}
