package engine

import "testing"

// parseInfo must track the latest UCI score line: cp scores clear a previous
// mate score (and vice versa), and malformed values are ignored.
func TestParseInfoScoreCPAndMate(t *testing.T) {
	var ev Eval

	parseInfo("info depth 12 seldepth 18 multipv 1 score cp 34 nodes 12000 nps 500000 time 24 pv e2e4 e7e5", &ev)
	if ev.CP != 34 || ev.HasMate {
		t.Fatalf("after cp line: %+v, want CP=34 HasMate=false", ev)
	}

	parseInfo("info depth 18 score mate -2 nodes 90000 pv h7h8q g1h1", &ev)
	if !ev.HasMate || ev.Mate != -2 {
		t.Fatalf("after mate line: %+v, want Mate=-2 HasMate=true", ev)
	}

	parseInfo("info depth 19 score cp 12 nodes 91000 pv h7h8q", &ev)
	if ev.HasMate || ev.CP != 12 {
		t.Fatalf("after second cp line: %+v, want CP=12 HasMate=false", ev)
	}

	parseInfo("info depth 20 score cp notanumber nodes 95000", &ev)
	parseInfo("info depth 21 score mate alsobad nodes 96000", &ev)
	if ev.CP != 12 || ev.HasMate {
		t.Fatalf("garbage mutated eval: %+v", ev)
	}
}

func TestParseInfoIgnoresNonScoreLines(t *testing.T) {
	var ev Eval
	parseInfo("info currmove e2e4 currmovenumber 1", &ev)
	parseInfo("info depth 5 nodes 1000", &ev)
	parseInfo("readyok", &ev)
	if ev != (Eval{}) {
		t.Fatalf("eval mutated by non-score lines: %+v", ev)
	}
}
