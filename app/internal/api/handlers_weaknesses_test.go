package api

import (
	"testing"

	"postmortem/internal/store"
)

func TestWeaknessSwingDoesNotExposeMateSentinel(t *testing.T) {
	swing := weaknessSwing(9990, 500, "white", 1000)
	if swing.Kind != "mate" || swing.MovesToMate == nil || *swing.MovesToMate != 1 {
		t.Fatalf("expected a mate swing, got %#v", swing)
	}

	swing = weaknessSwing(300, 9990, "white", 1000)
	if swing.Kind != "cp" || swing.Pawns == nil || *swing.Pawns != -9.9 {
		t.Fatalf("expected capped cp swing below sentinel, got %#v", swing)
	}

	swing = weaknessSwing(-500, 500, "white", 1000)
	if swing.Kind != "cp" || swing.Pawns == nil || *swing.Pawns != 9.9 {
		t.Fatalf("large centipawn swing must remain below mate sentinel, got %#v", swing)
	}
}

func TestWeaknessTrendRequiresFiveGamesInBothWindows(t *testing.T) {
	if got := weaknessTrend(5, 2, 4, 20, false); got != nil {
		t.Fatalf("trend with fewer than five current games = %#v, want nil", got)
	}
	if got := weaknessTrend(5, 2, 20, 4, false); got != nil {
		t.Fatalf("trend with fewer than five previous games = %#v, want nil", got)
	}
	if got := weaknessTrend(5, 0, 20, 20, false); got != nil {
		t.Fatalf("trend with zero previous rate = %#v, want nil", got)
	}
}

func TestWeaknessSolveRequiresFiveAttempts(t *testing.T) {
	items := buildWeaknesses(
		[]store.WeaknessProfileAggregate{{Concept: "fork", MomentCount: 1, WeightedLoss: 500}},
		nil,
		[]store.WeaknessSolveAggregate{{Concept: "fork", Attempts: 4, Solved: 4}},
		store.WeaknessWindowGames{Current: 10}, false, "all",
	)
	if len(items) != 1 || items[0].Solve != nil {
		t.Fatalf("solve with fewer than five attempts = %#v, want nil", items)
	}
}

func TestNormalizeWeaknessOpponent(t *testing.T) {
	for _, name := range []string{"", "  ", "x-123", "x-987654"} {
		if got := normalizeWeaknessOpponent(&name); got != nil {
			t.Errorf("normalizeWeaknessOpponent(%q) = %q, want nil", name, *got)
		}
	}
	name := "  chess_friend  "
	if got := normalizeWeaknessOpponent(&name); got == nil || *got != "chess_friend" {
		t.Fatalf("named opponent was not trimmed: %#v", got)
	}
}

func TestBuildWeaknessesFiltersBeforeRanking(t *testing.T) {
	aggregates := []store.WeaknessProfileAggregate{
		{Concept: "fork", MomentCount: 12, WeightedLoss: 3000},
		{Concept: "king_safety", MomentCount: 8, WeightedLoss: 1800},
		{Concept: "tempo_loss", MomentCount: 6, WeightedLoss: 800},
	}
	games := store.WeaknessWindowGames{Current: 20}
	all := buildWeaknesses(aggregates, nil, nil, games, false, "all")
	positional := buildWeaknesses(aggregates, nil, nil, games, false, "positional")
	if len(positional) != 1 || positional[0].Concept != "king_safety" || positional[0].Rank != 1 || positional[0].ImpactRelative != 1 {
		t.Fatalf("filtered set was not ranked from its own top: %#v", positional)
	}
	if len(all) != 3 || all[0].ImpactRelative != 1 || all[1].ImpactRelative >= 1 {
		t.Fatalf("all-category impact values are wrong: %#v", all)
	}
}

func TestWeaknessCatalogAttributesStoredTagToOneConcept(t *testing.T) {
	for _, raw := range []string{"missed mate", "hanging piece", "fork", "pin", "skewer", "discovered attack", "back rank weakness", "king safety", "pawns: isolated", "pawns: doubled", "pawns: backward", "trapped piece", "rook activation", "outpost", "tempo loss", "development lag", "time pressure"} {
		matches := 0
		for _, concept := range weaknessCatalog {
			for _, tag := range concept.Tags {
				if raw == tag {
					matches++
				}
			}
		}
		if matches != 1 {
			t.Errorf("stored primary tag %q maps to %d concepts, want exactly one", raw, matches)
		}
	}
}

func TestDistributeConceptCountsUsesImpactWeights(t *testing.T) {
	got := distributeConceptCounts([]int{5, 3, 2}, 10)
	want := []int{5, 3, 2}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("distribution = %v, want %v", got, want)
		}
	}
}
