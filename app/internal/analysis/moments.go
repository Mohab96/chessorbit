package analysis

import "sort"

// ComputedPly is the per-ply data the moment selection operates on. All evals
// are from the MOVER's perspective.
type ComputedPly struct {
	Ply             int
	CpLoss          int
	MissedMate      bool
	MateInN         int
	MoverIsWhite    bool
	EvalBeforeMover int
	EvalAfterMover  int
	Phase           string
	ClockSeconds    *int
}

// SelectMomentPlies picks which plies become critical moments:
//   - candidates: cp loss >= threshold, or a missed mate
//   - hopeless-position filter: if the mover was already losing by >= 8 pawns
//     and the move lost < 3 more, drop it (no piling on decided games)
//   - non-max suppression: within a window, keep only the biggest candidate
//   - cap by cp loss, then return in chronological order
func SelectMomentPlies(plies []ComputedPly) []int {
	var cands []ComputedPly
	for _, p := range plies {
		if p.CpLoss >= CriticalCPThreshold || p.MissedMate {
			if p.EvalBeforeMover <= -800 && p.CpLoss < 300 {
				continue
			}
			cands = append(cands, p)
		}
	}
	if len(cands) == 0 {
		return nil
	}

	var kept []ComputedPly
	i := 0
	for i < len(cands) {
		j := i
		best := cands[i]
		for j+1 < len(cands) && cands[j+1].Ply-cands[j].Ply < SuppressionWindow {
			j++
			if cands[j].CpLoss > best.CpLoss {
				best = cands[j]
			}
		}
		kept = append(kept, best)
		i = j + 1
	}

	if len(kept) > MaxMomentsStored {
		sort.Slice(kept, func(a, b int) bool { return kept[a].CpLoss > kept[b].CpLoss })
		kept = kept[:MaxMomentsStored]
	}
	sort.Slice(kept, func(a, b int) bool { return kept[a].Ply < kept[b].Ply })

	out := make([]int, len(kept))
	for i, k := range kept {
		out[i] = k.Ply
	}
	return out
}

// ClassifyMoment decides the moment_type. First match wins:
// tactical > time_pressure > opening > strategic.
func ClassifyMoment(tags []string, phase string, underTimePressure bool) string {
	for _, t := range tags {
		if TacticalTags[t] {
			return "tactical"
		}
	}
	if underTimePressure {
		return "time_pressure"
	}
	if phase == "opening" {
		return "opening"
	}
	return "strategic"
}
