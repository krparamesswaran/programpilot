package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"sort"
	"strings"
	"time"
)

// UsageEvent is one run of the tool, logged for adoption and retention tracking.
type UsageEvent struct {
	Time    string `json:"time"`
	User    string `json:"user"`
	Command string `json:"command"`
	Engine  string `json:"engine"`
}

func currentUser() string {
	if u := os.Getenv("PP_USER"); u != "" {
		return u
	}
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return "unknown"
}

func LogUsage(path, command, engine string) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(UsageEvent{Time: time.Now().Format(time.RFC3339), User: currentUser(), Command: command, Engine: engine})
	f.Write(append(b, '\n'))
}

// AdoptionReport summarizes users, runs, active days and week-over-week retention.
func AdoptionReport(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	runs := map[string]int{}
	days := map[string]map[string]bool{}
	weeks := map[string]map[string]bool{} // ISO week -> users
	cmds := map[string]int{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e UsageEvent
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		t, err := time.Parse(time.RFC3339, e.Time)
		if err != nil {
			continue
		}
		runs[e.User]++
		cmds[e.Command]++
		if days[e.User] == nil {
			days[e.User] = map[string]bool{}
		}
		days[e.User][t.Format("2006-01-02")] = true
		y, w := t.ISOWeek()
		wk := fmt.Sprintf("%d-W%02d", y, w)
		if weeks[wk] == nil {
			weeks[wk] = map[string]bool{}
		}
		weeks[wk][e.User] = true
	}
	var b strings.Builder
	returning := 0
	for _, d := range days {
		if len(d) >= 2 {
			returning++
		}
	}
	fmt.Fprintf(&b, "# Adoption\nUsers: %d | Returning users (2+ active days): %d | Runs: %d\n\n", len(runs), returning, total(runs))
	b.WriteString("| User | Runs | Active days |\n|---|---|---|\n")
	users := keysOf(runs)
	for _, u := range users {
		fmt.Fprintf(&b, "| %s | %d | %d |\n", u, runs[u], len(days[u]))
	}
	b.WriteString("\n| Week | Active users | Retained from prior week |\n|---|---|---|\n")
	wks := keysOfSet(weeks)
	for i, wk := range wks {
		retained := "-"
		if i > 0 {
			kept := 0
			for u := range weeks[wks[i-1]] {
				if weeks[wk][u] {
					kept++
				}
			}
			retained = fmt.Sprintf("%d of %d", kept, len(weeks[wks[i-1]]))
		}
		fmt.Fprintf(&b, "| %s | %d | %s |\n", wk, len(weeks[wk]), retained)
	}
	b.WriteString("\n| Command | Runs |\n|---|---|\n")
	for _, c := range keysOf(cmds) {
		fmt.Fprintf(&b, "| %s | %d |\n", c, cmds[c])
	}
	return b.String(), nil
}

func total(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

func keysOf(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func keysOfSet(m map[string]map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
