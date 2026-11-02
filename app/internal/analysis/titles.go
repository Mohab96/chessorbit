package analysis

import (
	"fmt"
	"sort"
	"strings"
)

// Deterministic moment titles and explanations. No LLM involved — titles use
// templates chosen from the primary tag and the moment type.

var tagLabels = map[string]string{
	TagMissedMate:       "Missed mate",
	TagHangingPiece:     "Hanging piece",
	TagFork:             "Fork",
	TagPin:              "Pin",
	TagSkewer:           "Skewer",
	TagDiscoveredAttack: "Discovered attack",
	TagBackRank:         "Back rank weakness",
	TagKingSafety:       "King safety",
	TagOutpost:          "Outpost",
	TagIsolatedPawns:    "Isolated pawn",
	TagDoubledPawns:     "Doubled pawns",
	TagBackwardPawns:    "Backward pawn",
	TagTrappedPiece:     "Trapped piece",
	TagRookActivation:   "Rook activation",
	TagTempoLoss:        "Tempo loss",
	TagDevelopmentLag:   "Development lag",
	TagTimePressure:     "Time pressure",
}

var tagOneLiners = map[string]string{
	TagMissedMate:       "a forced mate was available",
	TagHangingPiece:     "a piece is left undefended and can simply be taken",
	TagFork:             "one piece attacks two valuable targets and can safely capture at least one on its next turn",
	TagPin:              "a piece is pinned against something more valuable behind it",
	TagSkewer:           "the attack forces a valuable piece to move, exposing one behind it",
	TagDiscoveredAttack: "moving one piece uncovers an attack from another",
	TagBackRank:         "the back rank is boxed in and heavy pieces can invade",
	TagKingSafety:       "the pawn shield around the king is damaged",
	TagOutpost:          "a protected square in the enemy half anchors a piece safely",
	TagIsolatedPawns:    "a pawn without neighbouring pawns is a long-term weakness",
	TagDoubledPawns:     "pawns stacked on one file lose their mobility and protection",
	TagBackwardPawns:    "a pawn that cannot advance safely becomes a target",
	TagTrappedPiece:     "the piece has no safe squares to go to",
	TagRookActivation:   "the rook belongs on an open file, not a closed one",
	TagTempoLoss:        "moving the same piece twice in the opening wastes time",
	TagDevelopmentLag:   "too many pieces are still undeveloped",
	TagTimePressure:     "with little time on the clock, the best move is hard to find",
}

// TagLabel returns the human-readable label for a tag.
func TagLabel(tag string) string {
	if l, ok := tagLabels[tag]; ok {
		return l
	}
	return tag
}

// TagDescription returns a short, direct one-line definition of a tag.
func TagDescription(tag string) string {
	if d, ok := tagOneLiners[tag]; ok {
		return capitalizeFirst(d) + "."
	}
	return ""
}

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// TagDefinition returns the raw one-line definition (no wrapper text).
func TagDefinition(tag string) string {
	return tagOneLiners[tag]
}

// AllTags lists every concept tag the tagger can emit.
func AllTags() []string {
	out := make([]string, 0, len(tagLabels))
	for t := range tagLabels {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// MomentTitle builds the short title for a moment card.
func MomentTitle(momentType string, tags []string, playedSAN, bestSAN string, moveNumber, mateInN int) string {
	primary := ""
	if len(tags) > 0 {
		primary = tags[0]
	}
	switch {
	case primary == TagMissedMate && mateInN > 0:
		return fmt.Sprintf("Missed mate in %d!", mateInN)
	case primary == TagMissedMate:
		return "Missed mate!"
	case (momentType == "tactical") && bestSAN != "":
		return fmt.Sprintf("Missed %s!", bestSAN)
	case momentType == "time_pressure":
		return "Blunder under time pressure"
	case momentType == "opening":
		if playedSAN != "" {
			return fmt.Sprintf("Leaving the book: %s", playedSAN)
		}
		return "Opening slip"
	case momentType == "strategic" && primary != "":
		if playedSAN != "" {
			return fmt.Sprintf("%s: %s", TagLabel(primary), playedSAN)
		}
		return TagLabel(primary)
	default:
		return fmt.Sprintf("Error on move %d", moveNumber)
	}
}

// MomentExplanation builds the two-sentence explanation. tags must have the
// primary tag first.
func MomentExplanation(playedSAN, bestSAN string, tags []string, cpLoss int) string {
	oneLiner := ""
	if len(tags) > 0 {
		oneLiner = tagOneLiners[tags[0]]
	}
	var b string
	if playedSAN != "" {
		b = fmt.Sprintf("You played %s.", playedSAN)
	}
	switch {
	case bestSAN != "" && oneLiner != "":
		b += fmt.Sprintf(" %s was stronger — %s.", bestSAN, oneLiner)
	case bestSAN != "":
		b += fmt.Sprintf(" %s was stronger.", bestSAN)
	case oneLiner != "":
		b += fmt.Sprintf(" Here %s.", oneLiner)
	}
	cost := cpLoss
	if cost > 999 {
		cost = 999
	}
	b += fmt.Sprintf(" Estimated cost: %.1f pawns.", float64(cost)/100)
	return b
}

// TagConceptsUsed lists the tags present, for the narrative prompt.
func TagConceptsUsed(tags []string) []string { return tags }
