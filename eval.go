package main

import (
	"fmt"
	"strings"
)

// Score holds precision and recall for one item type, plus owner accuracy on matched items.
type Score struct {
	Gold, Predicted, Matched, OwnerCorrect int
}

func (s Score) Precision() float64 { return ratio(s.Matched, s.Predicted) }
func (s Score) Recall() float64    { return ratio(s.Matched, s.Gold) }
func (s Score) OwnerAcc() float64  { return ratio(s.OwnerCorrect, s.Matched) }
func (s Score) F1() float64 {
	p, r := s.Precision(), s.Recall()
	if p+r == 0 {
		return 0
	}
	return 2 * p * r / (p + r)
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

var stop = map[string]bool{"the": true, "a": true, "an": true, "to": true, "and": true, "of": true, "for": true,
	"on": true, "in": true, "by": true, "with": true, "will": true, "is": true, "be": true, "at": true, "we": true}

func tokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
			if !stop[w] && len(w) > 1 && !allDigits(w) {
			out[w] = true
		}
	}
	return out
}

func allDigits(w string) bool {
	return strings.Trim(w, "0123456789") == ""
}

// similar is the overlap coefficient: shared tokens over the shorter description's tokens.
// Jaccard penalized correct predictions that add context such as issue numbers.
func similar(a, b string) float64 {
	ta, tb := tokens(a), tokens(b)
	inter := 0
	for w := range ta {
		if tb[w] {
			inter++
		}
	}
	return ratio(inter, min(len(ta), len(tb)))
}

const matchThreshold = 0.5

// normOwner treats a blank owner as UNASSIGNED and drops a leading @.
func normOwner(s string) string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "@")
	if s == "" {
		return "UNASSIGNED"
	}
	return s
}

// sameOwner compares first names, so "Ben" matches "Ben Sternthal".
func sameOwner(a, b string) bool {
	return strings.EqualFold(strings.Fields(normOwner(a))[0], strings.Fields(normOwner(b))[0])
}

// match greedily pairs each gold item with its most similar unused prediction.
func match(gold, pred []string, goldOwner, predOwner []string) Score {
	s := Score{Gold: len(gold), Predicted: len(pred)}
	used := make([]bool, len(pred))
	for i, g := range gold {
		best, bestJ := 0.0, -1
		for j, p := range pred {
			if used[j] {
				continue
			}
			if sim := similar(g, p); sim > best {
				best, bestJ = sim, j
			}
		}
		if bestJ >= 0 && best >= matchThreshold {
			used[bestJ] = true
			s.Matched++
			if sameOwner(goldOwner[i], predOwner[bestJ]) {
				s.OwnerCorrect++
			}
		}
	}
	return s
}

// EvalExtraction compares a predicted extraction with a hand-labeled gold one.
func EvalExtraction(gold, pred Extraction) (actions, risks Score) {
	var ga, gao, pa, pao, gr, gro, pr, pro []string
	for _, a := range gold.Actions {
		ga, gao = append(ga, a.Task), append(gao, a.Owner)
	}
	for _, a := range pred.Actions {
		pa, pao = append(pa, a.Task), append(pao, a.Owner)
	}
	for _, r := range gold.Risks {
		gr, gro = append(gr, r.Risk), append(gro, r.Owner)
	}
	for _, r := range pred.Risks {
		pr, pro = append(pr, r.Risk), append(pro, r.Owner)
	}
	return match(ga, pa, gao, pao), match(gr, pr, gro, pro)
}

func (s *Score) Add(o Score) {
	s.Gold += o.Gold
	s.Predicted += o.Predicted
	s.Matched += o.Matched
	s.OwnerCorrect += o.OwnerCorrect
}

func (s Score) Row(name string) string {
	return fmt.Sprintf("| %s | %d | %d | %.0f%% | %.0f%% | %.0f%% | %.0f%% |", name, s.Gold, s.Predicted,
		100*s.Precision(), 100*s.Recall(), 100*s.F1(), 100*s.OwnerAcc())
}
