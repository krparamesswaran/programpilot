package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Extraction is what one meeting produced.
type Extraction struct {
	Meeting   string   `json:"meeting"`
	Decisions []string `json:"decisions"`
	Actions   []Action `json:"actions"`
	Risks     []Risk   `json:"risks"`
}

// Action is a follow-up with a directly responsible individual (DRI).
type Action struct {
	Task  string `json:"task"`
	Owner string `json:"owner"`
	Due   string `json:"due"`
}

// Risk is a threat to the plan, with an owner and mitigation when stated.
type Risk struct {
	Risk       string `json:"risk"`
	Owner      string `json:"owner"`
	Mitigation string `json:"mitigation"`
}

const notesSystem = `You are a technical program manager's assistant. Extract from meeting notes:
- decisions: things the group agreed.
- actions: follow-ups with exactly one owner (DRI). Use "UNASSIGNED" if no owner was named. Include a due date only if stated.
- risks: threats to scope, schedule or quality, with the mitigation if stated. The owner is the person explicitly named as owning the risk, not someone who raised it or is blocked by it. Use "UNASSIGNED" if no owner was named.
Reply with JSON only: {"decisions":[...],"actions":[{"task","owner","due"}],"risks":[{"risk","owner","mitigation"}]}`

// ExtractNotes uses Claude when available, otherwise a rule-based baseline.
func ExtractNotes(c *Claude, meeting, text string) (Extraction, string, error) {
	if c == nil {
		e := HeuristicExtract(text)
		e.Meeting = meeting
		return e, "heuristic", nil
	}
	reply, err := c.Ask(notesSystem, text, 2000)
	if err != nil {
		return Extraction{}, "", err
	}
	var e Extraction
	if err := json.Unmarshal([]byte(extractJSON(reply)), &e); err != nil {
		return Extraction{}, "", fmt.Errorf("could not parse model reply: %w", err)
	}
	e.Meeting = meeting
	return e, "claude:" + c.Model, nil
}

var (
	reAction   = regexp.MustCompile(`(?i)^\s*[-*]?\s*(action|ai|todo|follow[- ]up)\s*[:\-]\s*(.+)$`)
	reDecision = regexp.MustCompile(`(?i)^\s*[-*]?\s*(decision|decided|agreed)\s*[:\-]\s*(.+)$`)
	reRisk     = regexp.MustCompile(`(?i)^\s*[-*]?\s*(risk|blocker|concern)\s*[:\-]\s*(.+)$`)
	reOwnerAt  = regexp.MustCompile(`@([A-Za-z][\w.\-]*)`)
	reOwnerWll = regexp.MustCompile(`^([A-Z][a-z]+) (?:will|to) `)
	reDue      = regexp.MustCompile(`(?i)\b(?:by|due)\s+(\d{4}-\d{2}-\d{2}|mon(?:day)?|tue(?:sday)?|wed(?:nesday)?|thu(?:rsday)?|fri(?:day)?|eod|eow)\b`)
	reMitigate = regexp.MustCompile(`(?i)\s*\bmitigation\s*[:\-]\s*(.+)$`)
	reOwns     = regexp.MustCompile(`([A-Z][a-z]+) owns (?:it|this)`)
)

func findOwner(s string) string {
	if m := reOwnerAt.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	if m := reOwnerWll.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
		return m[1]
	}
	if m := reOwns.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return "UNASSIGNED"
}

// HeuristicExtract is a rule-based baseline that only reads explicitly tagged lines.
// It is what the AI version is measured against in `programpilot eval`.
func HeuristicExtract(text string) Extraction {
	var e Extraction
	for _, line := range strings.Split(text, "\n") {
		if m := reAction.FindStringSubmatch(line); m != nil {
			a := Action{Task: strings.TrimSpace(m[2]), Owner: findOwner(m[2])}
			if d := reDue.FindStringSubmatch(m[2]); d != nil {
				a.Due = d[1]
			}
			e.Actions = append(e.Actions, a)
		} else if m := reDecision.FindStringSubmatch(line); m != nil {
			e.Decisions = append(e.Decisions, strings.TrimSpace(m[2]))
		} else if m := reRisk.FindStringSubmatch(line); m != nil {
			r := Risk{Risk: strings.TrimSpace(m[2]), Owner: findOwner(m[2])}
			if mm := reMitigate.FindStringSubmatchIndex(m[2]); mm != nil {
				r.Mitigation = strings.TrimSpace(m[2][mm[2]:mm[3]])
				r.Risk = strings.TrimSpace(m[2][:mm[0]])
			}
			e.Risks = append(e.Risks, r)
		}
	}
	return e
}
