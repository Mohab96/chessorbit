// Package analysis turns a PGN + Stockfish evaluations into the product's
// core value: per-move evaluations, phases, critical moments and concept tags.
package analysis

// All tunables live here (settable from config at startup) plus a few constants.

var (
	OpeningMaxPly       = 24  // moves 1-12 are "opening" unless the endgame starts earlier
	EndgameMaterial     = 26  // combined non-pawn, non-king material (Q=9,R=5,B/N=3) that marks the endgame
	EndgameMinPly       = 28  // the endgame never starts before move 14 (ply 28)
	CriticalCPThreshold = 100 // cp loss (mover POV) to be a critical moment candidate
	SuppressionWindow   = 3   // plies; keep only the biggest candidate in a window
	MaxMomentsStored    = 8
	MaxSuccessMomentsStored = 3
	TimePressureSeconds = 180
)

const (
	// MateBase is the cp magnitude at which position evals encode a mate score.
	MateBase = 10000
	// MateThreshold is the lowest |cp| that counts as a mate score.
	MateThreshold = 9000
	// CpLossCap saturates cp loss so a missed mate does not produce absurd numbers.
	CpLossCap = 1000
)

// ApplyTunables lets the config layer override the defaults.
func ApplyTunables(criticalCP, timePressureSeconds int) {
	if criticalCP > 0 {
		CriticalCPThreshold = criticalCP
	}
	if timePressureSeconds > 0 {
		TimePressureSeconds = timePressureSeconds
	}
}
