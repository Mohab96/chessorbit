package analysis

import (
	"fmt"
	"strings"

	"chessorbit/internal/model"
)

// tagStories states, in plain situation words, what the theme of a moment
// was. Each fragment restates what its detector actually observed, and stays
// neutral about which side the theme favoured: a tag can mean "this is what
// your move allowed" as well as "this is what the best move would have done".
var tagStories = map[string]string{
	TagMissedMate:       "a forced mate was on the board, and the moment passed it by.",
	TagHangingPiece:     "loose material was the whole story — a piece stood where it could simply be taken.",
	TagFork:             "a fork was the point — one piece attacked two valuable targets and could safely capture at least one on its next turn.",
	TagPin:              "a pin was the whole story — a piece lined up against something more valuable behind it.",
	TagSkewer:           "a skewer was the whole story — the attack forced a piece aside and exposed what stood behind it.",
	TagDiscoveredAttack: "a discovered attack was available — moving one piece uncovered the attack of another.",
	TagBackRank:         "the back rank was the soft spot — boxed in, with heavy pieces able to get at it.",
	TagKingSafety:       "your king's pawn cover was thin, and this is exactly where loose moves get expensive.",
	TagOutpost:          "the square that mattered was an outpost — protected, deep in enemy territory, somewhere a piece can live forever.",
	TagIsolatedPawns:    "the move left a pawn without neighbours — the kind of weakness that can never be fully defended.",
	TagDoubledPawns:     "pawns ended doubled on a file — two pawns where one used to do the job.",
	TagBackwardPawns:    "a pawn was left behind on a file it cannot safely advance — a target that is always there.",
	TagTrappedPiece:     "a piece ran out of safe squares — nowhere good left to go.",
	TagRookActivation:   "the rook sat on a closed file while an open one waited.",
	TagTempoLoss:        "the same piece had already moved once in the opening — this was time paid for twice.",
	TagDevelopmentLag:   "too many of your pieces were still at home while the opponent's were already out.",
	TagTimePressure:     "the clock was low — the kind of moment where the first move that looks safe wins by default.",
	TagCalculation:      "the decisive line was there to calculate, and the move missed it.",
}

var successStories = map[string]string{
	TagKingSafety:     "you castled and moved your king to safety.",
	TagRookActivation: "your rook reached an open or semi-open file.",
	TagDevelopmentLag: "you developed a minor piece during the opening.",
	TagBackRank:       "you created a back-rank threat against the opponent's king.",
}

// MomentCommentary builds the verified story of one critical moment: what was
// played, why that was the moment the game turned, and where the game went
// from there. It is deterministic — the only inputs are the engine's
// evaluations, the detector tags and the clock — so it can never hallucinate.
// The narrative job replaces it with a fact-checked LLM rendition when one is
// available; otherwise this text is what the documentary tells.
func MomentCommentary(g *model.Game, evals []model.MoveEval, m model.Moment) string {
	userIsWhite := true
	if g.PlayerColor != nil {
		userIsWhite = *g.PlayerColor == "white"
	} else {
		userIsWhite = m.Side == "white"
	}
	persp := func(cpWhite int) int {
		if userIsWhite {
			return cpWhite
		}
		return -cpWhite
	}

	var eval *model.MoveEval
	if m.Ply >= 0 && m.Ply < len(evals) {
		eval = &evals[m.Ply]
	}

	// ---- sentence 1: what was played
	var s1 string
	if eval != nil {
		s1 = fmt.Sprintf("Move %d: you played %s, and the evaluation went from %s to %s.",
			m.MoveNumber, m.PlayedMoveSAN,
			signedPawns(persp(eval.EvalWhiteBefore)), signedPawns(persp(eval.EvalWhiteAfter)))
	} else {
		s1 = fmt.Sprintf("Move %d: you played %s — the engine billed that move %.1f pawns.",
			m.MoveNumber, m.PlayedMoveSAN, float64(m.CpLoss)/100.0)
	}

	// ---- sentence 2: the theme of the moment, in the direction that matters
	var s2 string
	if tag := storyTag(m); tag != "" {
		story := tagStories[tag]
		switch m.EventType {
		case EventSuccess:
			if positiveStory := successStories[tag]; positiveStory != "" {
				story = positiveStory
			}
			s2 = "This was a success: " + lowerFirst(story)
		case EventMissedOpportunity:
			s2 = "The chance you missed was this: " + lowerFirst(story)
		default:
			s2 = "The move allowed this: " + lowerFirst(story)
		}
		if tag != TagTimePressure && m.UnderTimePressure && m.ClockSeconds != nil {
			s2 = fmt.Sprintf("The clock was down to %s. %s", clockLabel(*m.ClockSeconds), capitalizeFirst(s2))
		} else {
			s2 = capitalizeFirst(s2)
		}
	} else {
		switch m.Phase {
		case "opening":
			s2 = "This came while both sides were still finding their squares."
		case "middlegame":
			s2 = "This came in the middlegame, with the plans still being decided."
		case "endgame":
			s2 = "This came in the endgame, where every tempo has a price."
		}
	}

	// ---- sentence 3: what it led to
	var s3 string
	if eval != nil {
		after := persp(eval.EvalWhiteAfter)
		bestLater, last := after, after
		for _, le := range evals[m.Ply+1:] {
			v := persp(le.EvalWhiteAfter)
			if v > bestLater {
				bestLater = v
			}
			last = v
		}
		switch {
		case after >= MateThreshold:
			s3 = "You were still winning by force after it — this move cost time, not the game."
		case after >= 100:
			s3 = fmt.Sprintf("You were still better after it (%s) — but the game was never comfortable again.",
				signedPawns(after))
		case bestLater <= after+75:
			s3 = fmt.Sprintf("It never came back: for the rest of the game the evaluation never got above %s.",
				signedPawns(bestLater))
		default:
			s3 = fmt.Sprintf("There was still a way back — the evaluation returned to %s later",
				signedPawns(bestLater))
			switch {
			case last >= bestLater-50:
				s3 += " — and it stayed there."
			case last < bestLater-100:
				s3 += ", before slipping away again."
			default:
				s3 += "."
			}
		}
	}

	parts := make([]string, 0, 3)
	for _, s := range []string{s1, s2, s3} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " ")
}

// storyTag returns the single concept's story when one exists.
func storyTag(m model.Moment) string {
	if _, ok := tagStories[m.Tag]; ok {
		return m.Tag
	}
	return ""
}

// signedPawns renders a White-perspective centipawn value as seen by the user.
func signedPawns(cp int) string {
	switch {
	case cp >= MateThreshold:
		return "winning by force"
	case cp <= -MateThreshold:
		return "a forced mate against you"
	default:
		return fmt.Sprintf("%+.1f", float64(cp)/100.0)
	}
}

func clockLabel(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
