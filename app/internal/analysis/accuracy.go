package analysis

import (
	"math"

	"postmortem/internal/model"
)

// Move accuracy and game/phase accuracy follow the methods Lichess published
// (and uses in production). The old code averaged per-move accuracy
// arithmetically, which rewards quiet games with ~95% for everyone; the
// published method weights moves by how volatile the position is and mixes in
// a harmonic mean, so one blunder in a sharp position actually hurts.
//
//	win_pct(cp)    = 50 + 50 * (2 / (1 + exp(-0.00368208 * cp)) - 1)
//	move_accuracy  = 100                                   when the move did
//	                                                       not lower the win%
//	               = 103.1668 * exp(-0.043544 * (wb-wa))
//	                 - 3.1669 + 1                          otherwise
//	                 (clamped to [0, 100]; the +1 is Lichess's
//	                  uncertainty bonus for imperfect analysis)
//	weight(move)   = stddev of win% over a window of surrounding plies,
//	                 clamped to [0.5, 12]
//	game_accuracy  = (weighted mean + harmonic mean) / 2

// winPct converts a centipawn score to a 0-100 expected score percentage.
func winPct(cp int) float64 {
	if cp > 1500 {
		cp = 1500
	}
	if cp < -1500 {
		cp = -1500
	}
	return 50 + 50*(2/(1+math.Exp(-0.00368208*float64(cp)))-1)
}

// WinPercent is the exported win% helper used by analytics outside this
// package (kept in sync with the aggregation below).
func WinPercent(cp int) float64 { return winPct(cp) }

// MoveAccuracy returns 0-100 accuracy for one move given the mover's
// perspective cp before (best play) and after the played move.
func MoveAccuracy(cpBeforeMover, cpAfterMover int) float64 {
	wb, wa := winPct(cpBeforeMover), winPct(cpAfterMover)
	if wa >= wb {
		// Improving or holding the evaluation is as good as it gets; noise
		// between engine depths must not produce 99.something looking moves.
		return 100
	}
	raw := 103.1668100711649*math.Exp(-0.04354415386753951*(wb-wa)) - 3.166924740191411 + 1
	if raw < 0 {
		return 0
	}
	if raw > 100 {
		return 100
	}
	return raw
}

// VolatilityWeights mirrors Lichess's game-accuracy weighting: move j weighs
// the standard deviation of win% over a small window of surrounding plies
// (edges padded with the first window), squeezed into [0.5, 12] so quiet
// stretches still count a little and one wild swing cannot dominate alone.
//
// winSeq holds win% before the first move followed by the win% after every
// ply, so len(winSeq) == len(evals)+1.
func VolatilityWeights(winSeq []float64) []float64 {
	moves := len(winSeq) - 1
	if moves <= 0 {
		return nil
	}
	size := len(winSeq)
	ws := moves / 10
	if ws < 2 {
		ws = 2
	}
	if ws > 8 {
		ws = 8
	}
	if ws > size {
		ws = size
	}
	weights := make([]float64, moves)
	for j := 0; j < moves; j++ {
		lo, hi := 0, ws-1
		if j > ws-3 {
			lo = j - ws + 2
			hi = j + 1
		}
		if hi > size-1 {
			hi = size - 1
		}
		weights[j] = squeeze(stddev(winSeq[lo:hi+1]), 0.5, 12)
	}
	return weights
}

// AggregateAccuracy combines the volatility-weighted mean with the harmonic
// mean of the same moves — (weighted + harmonic) / 2, exactly how Lichess
// reports a game accuracy. accs and weights are aligned per move and accs
// must be non-empty. Returns nil when there is nothing to average.
func AggregateAccuracy(accs, weights []float64) *float64 {
	n := len(accs)
	if n == 0 {
		return nil
	}
	var sw, swa, inv float64
	for i, a := range accs {
		w := 1.0
		if i < len(weights) {
			w = weights[i]
		}
		sw += w
		swa += a * w
		// Floor at 1 for the harmonic mean so a single capped disaster
		// cannot divide by zero (Lichess's curve never reaches exactly 0
		// with real engine scores, but our cp-loss cap can).
		inv += 1 / math.Max(a, 1)
	}
	if sw <= 0 {
		sw = 1
	}
	weighted := swa / sw
	harmonic := float64(n) / inv
	v := round2((weighted + harmonic) / 2)
	return &v
}

// AggregateAccuracies computes the game accuracy and the three phase
// accuracies for one color from stored evals. phases may be nil (then only
// the game accuracy is returned). winSeq must have len(evals)+1 entries:
// win% before the first move, then the win% after every ply.
//
// Phase accuracies are recomputed within each phase's own slice of win%
// windows, which is what Lichess does for per-phase accuracy — a quiet
// opening is weighed against the opening's own volatility, not the game's.
func AggregateAccuracies(evals []model.MoveEval, phases []string, winSeq []float64, userColor string) (
	game, opening, middlegame, endgame *float64,
) {
	if len(evals) == 0 || len(winSeq) != len(evals)+1 {
		return nil, nil, nil, nil
	}
	weights := VolatilityWeights(winSeq)

	collect := func(lo, hi int, ws []float64, offset int) ([]float64, []float64) {
		var accs, ww []float64
		for i := lo; i <= hi && i < len(evals); i++ {
			if evals[i].Side != userColor {
				continue
			}
			accs = append(accs, evals[i].Accuracy)
			idx := i - offset
			if idx >= 0 && idx < len(ws) {
				ww = append(ww, ws[idx])
			} else {
				ww = append(ww, 1)
			}
		}
		return accs, ww
	}

	accs, ww := collect(0, len(evals)-1, weights, 0)
	game = AggregateAccuracy(accs, ww)

	if len(phases) >= len(evals) {
		phaseRanges := map[string][2]int{}
		for i := 0; i < len(evals); i++ {
			p := phases[i]
			if r, ok := phaseRanges[p]; ok {
				r[1] = i
				phaseRanges[p] = r
			} else {
				phaseRanges[p] = [2]int{i, i}
			}
		}
		phaseAcc := func(p string) *float64 {
			r, ok := phaseRanges[p]
			if !ok {
				return nil
			}
			sliceWin := winSeq[r[0] : r[1]+2]
			sliceWeights := VolatilityWeights(sliceWin)
			a, w := collect(r[0], r[1], sliceWeights, r[0])
			return AggregateAccuracy(a, w)
		}
		opening = phaseAcc("opening")
		middlegame = phaseAcc("middlegame")
		endgame = phaseAcc("endgame")
	}
	return game, opening, middlegame, endgame
}

func stddev(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	var sum float64
	for _, x := range xs {
		sum += x
	}
	mean := sum / float64(len(xs))
	var ss float64
	for _, x := range xs {
		d := x - mean
		ss += d * d
	}
	return math.Sqrt(ss / float64(len(xs)))
}

func squeeze(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
