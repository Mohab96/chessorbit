package analysis

import (
	"fmt"
	"sort"
	"strings"
)

// Deterministic moment titles and explanations. No LLM involved — titles use
// templates chosen from the single concept tag and the event direction.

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
	TagCalculation:      "Calculation",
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
	TagCalculation:      "the critical position was miscalculated or misjudged",
}

var successHeadlines = map[string]string{
	TagHangingPiece:     "Won a hanging piece",
	TagFork:             "Executed a fork",
	TagPin:              "Executed a pin",
	TagSkewer:           "Executed a skewer",
	TagDiscoveredAttack: "Executed a discovered attack",
	TagBackRank:         "Created a back-rank threat",
	TagOutpost:          "Established an outpost",
	TagKingSafety:       "Castled to safety",
	TagRookActivation:   "Activated a rook",
	TagDevelopmentLag:   "Developed a piece",
}

var successDescriptions = map[string]string{
	TagKingSafety:     "You castled and brought your king to safety.",
	TagRookActivation: "You activated a rook on an open or semi-open file.",
	TagDevelopmentLag: "You developed a minor piece during the opening.",
	TagBackRank:       "You created a back-rank threat against the opponent's king.",
}

var missedHeadlines = map[string]string{
	TagMissedMate:       "Missed mate",
	TagHangingPiece:     "Missed a hanging piece",
	TagFork:             "Missed a fork",
	TagPin:              "Missed a pin",
	TagSkewer:           "Missed a skewer",
	TagDiscoveredAttack: "Missed a discovered attack",
	TagBackRank:         "Missed a back-rank tactic",
	TagOutpost:          "Missed an outpost",
	TagKingSafety:       "Missed a king-safety improvement",
	TagIsolatedPawns:    "Missed a chance to fix the pawn structure",
	TagDoubledPawns:     "Missed a chance to fix the pawn structure",
	TagBackwardPawns:    "Missed a chance to fix the pawn structure",
	TagTrappedPiece:     "Missed a chance to trap a piece",
	TagRookActivation:   "Missed a rook activation",
	TagTempoLoss:        "Missed a tempo",
	TagDevelopmentLag:   "Missed a development move",
	TagTimePressure:     "Missed the best move under time pressure",
	TagCalculation:      "Missed the best calculation",
}

var mistakeHeadlines = map[string]string{
	TagHangingPiece:     "Left a piece hanging",
	TagFork:             "Fell into a fork",
	TagPin:              "Fell into a pin",
	TagSkewer:           "Fell into a skewer",
	TagDiscoveredAttack: "Allowed a discovered attack",
	TagBackRank:         "Left your back rank weak",
	TagKingSafety:       "Weakened your king safety",
	TagIsolatedPawns:    "Created an isolated pawn",
	TagDoubledPawns:     "Created doubled pawns",
	TagBackwardPawns:    "Created a backward pawn",
	TagTrappedPiece:     "Trapped your own piece",
	TagRookActivation:   "Left a rook passive",
	TagOutpost:          "Gave the opponent an outpost",
	TagTempoLoss:        "Lost a tempo",
	TagDevelopmentLag:   "Fell behind in development",
	TagTimePressure:     "Blundered under time pressure",
	TagCalculation:      "Miscalculated",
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

// EventHeadline names the event from the user's point of view. It is the
// label used in game history and on the critical-moment cards, making clear
// whether the user executed a tactic, missed one, or fell into one.
func EventHeadline(tag, eventType string) string {
	var table map[string]string
	switch eventType {
	case EventSuccess:
		table = successHeadlines
	case EventMissedOpportunity:
		table = missedHeadlines
	case EventMistake:
		table = mistakeHeadlines
	default:
		return TagLabel(tag)
	}
	if headline, ok := table[tag]; ok {
		return headline
	}
	return TagLabel(tag)
}

// EventDescription describes the direction of the event without changing the
// underlying definition of the concept.
func EventDescription(tag, eventType string) string {
	definition := TagDefinition(tag)
	switch eventType {
	case EventSuccess:
		if description, ok := successDescriptions[tag]; ok {
			return description
		}
		if definition == "" {
			return "You executed this concept successfully."
		}
		return "You executed this concept: " + definition + "."
	case EventMissedOpportunity:
		if definition == "" {
			return "You had a chance to use this concept and missed it."
		}
		return "You had a chance to use this concept and missed it: " + definition + "."
	case EventMistake:
		if definition == "" {
			return "You allowed this concept to work against you."
		}
		return "You allowed this concept to work against you: " + definition + "."
	}
	return ""
}

// MomentTitle builds the short title for a moment card.
func MomentTitle(momentType, tag, eventType, playedSAN, bestSAN string, moveNumber, mateInN int) string {
	if eventType == EventMissedOpportunity && tag == TagMissedMate {
		if mateInN > 0 {
			return fmt.Sprintf("Missed mate in %d!", mateInN)
		}
		return "Missed mate!"
	}
	if headline := EventHeadline(tag, eventType); headline != "" {
		return headline
	}
	switch {
	case momentType == "tactical" && bestSAN != "":
		return fmt.Sprintf("Missed %s!", bestSAN)
	case momentType == "time_pressure":
		return "Blunder under time pressure"
	case momentType == "opening":
		if playedSAN != "" {
			return fmt.Sprintf("Leaving the book: %s", playedSAN)
		}
		return "Opening slip"
	case momentType == "strategic" && tag != "":
		if playedSAN != "" {
			return fmt.Sprintf("%s: %s", TagLabel(tag), playedSAN)
		}
		return TagLabel(tag)
	default:
		return fmt.Sprintf("Error on move %d", moveNumber)
	}
}

// MomentExplanation builds the short explanation. The wording depends on
// whether the move allowed a concept, missed one, or executed one.
func MomentExplanation(playedSAN, bestSAN, tag, eventType string, cpLoss int) string {
	var b string
	switch eventType {
	case EventSuccess:
		if playedSAN != "" {
			b = fmt.Sprintf("You played %s. ", playedSAN)
		}
		b += fmt.Sprintf("%s — a tactical success, not a mistake.", EventHeadline(tag, eventType))
		return b
	case EventMissedOpportunity:
		if playedSAN != "" && bestSAN != "" {
			b = fmt.Sprintf("You played %s instead of %s, missing the chance because %s.", playedSAN, bestSAN, TagDefinition(tag))
		} else if bestSAN != "" {
			b = fmt.Sprintf("You missed the chance to play %s because %s.", bestSAN, TagDefinition(tag))
		} else {
			b = "You missed a better opportunity in this position."
		}
	case EventMistake:
		if playedSAN != "" && bestSAN != "" {
			b = fmt.Sprintf("You played %s instead of %s because %s.", playedSAN, bestSAN, TagDefinition(tag))
		} else if playedSAN != "" {
			b = fmt.Sprintf("You played %s, and %s.", playedSAN, EventDescription(tag, eventType))
		} else {
			b = EventDescription(tag, eventType)
		}
	default:
		if playedSAN != "" {
			b = fmt.Sprintf("You played %s.", playedSAN)
		}
		if bestSAN != "" {
			b += fmt.Sprintf(" %s was stronger because %s.", bestSAN, TagDefinition(tag))
		}
	}
	cost := cpLoss
	if cost > 990 {
		cost = 990
	}
	if cost > 0 {
		b += fmt.Sprintf(" Estimated cost: %.1f pawns.", float64(cost)/100)
	}
	return b
}

// TagConceptsUsed lists the single tag used by a moment for the narrative
// prompt.
func TagConceptsUsed(tags []string) []string { return tags }
