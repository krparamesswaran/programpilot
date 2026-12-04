# ProgramPilot

An AI assistant that runs a technical program manager's own operations. It drafts status reports, turns meeting notes into actions and risks with owners, keeps a RAID log as the single source of truth, scores its own output against hand-labeled notes, and tracks its own adoption.

Built in Go on the Claude API. No dependencies beyond the Go standard library.

## Why it exists
Most program management time goes to coordination work: writing status, chasing owners, keeping a risk log current. ProgramPilot automates that work so the TPM spends time on decisions. Because AI output is not deterministic, it also measures itself: every report runs a self-check, and extraction quality is scored against hand-labeled meetings.

## What it does

| Command | What it does |
|---|---|
| `status` | Reads a Jira or GitHub CSV export and writes a status report with a 3-line executive summary and an engineering detail section. Health, counts, overdue, blocked, unassigned and the critical path are computed in code, never by the model. A self-check flags any issue key the model invented and any overdue or blocked item it left out. |
| `notes` | Turns meeting notes into decisions, action items with one owner (DRI) and due date, and risks with owner and mitigation. New items merge into the RAID log without duplicates. |
| `raid` | Shows the open RAID log and how many items have no owner. `--close ID` closes an item. |
| `eval` | Scores extraction against hand-labeled gold files: precision, recall, F1 and owner accuracy for actions and risks. Compares the Claude version with a rule-based baseline. |
| `adoption` | Reports users, runs, active days, returning users and week-over-week retention from the usage log. |

## Quick start
```bash
go build -o programpilot .
go test ./...

# Offline (rule-based baseline, no API key needed)
for f in data/notes/*.md; do ./programpilot notes --file "$f"; done
./programpilot raid
./programpilot status --issues data/sample_issues.csv --today 2026-12-03
./programpilot eval
./programpilot adoption

# With Claude
export ANTHROPIC_API_KEY=your_key
export PP_MODEL=claude-sonnet-5-5   # optional
./programpilot eval
```

`PP_USER` sets the user name in the usage log when several people share one machine.

## How evaluation works
Each file in `data/notes/` has a hand-labeled answer in `data/gold/` with the same name. A predicted item matches a gold item when their word overlap (Jaccard, stop words removed) is at least 0.35. Owner accuracy is measured on matched items. Run `eval` with and without an API key to compare Claude against the baseline.

Baseline on the included sample meetings: actions and risks both at 100% precision and 43% recall. The baseline only reads lines tagged `Action:`, `Risk:` or `Decision:`, so it misses anything said in plain language. That gap is what the model is for.

## Using it on a real program
1. Export your issues from Jira or GitHub as CSV. Common header names are detected automatically.
2. After each meeting, save the notes as Markdown and run `notes`.
3. Run `status` before each status update and edit the draft before sending.
4. Hand-label 5 to 10 real meetings in `data/gold/` and run `eval` to measure quality on your own data.
5. Run `adoption` after 2 weeks to see who keeps using it.

## Honesty notes
- The issues and meeting notes in `data/` are a sample program written to demonstrate and test the tool. They are not real company data.
- Do not put confidential meeting notes into a model your organization has not approved.
- The status report is a draft for the TPM to review, not something to send without reading.
