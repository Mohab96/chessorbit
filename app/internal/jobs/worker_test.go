package jobs

import (
	"testing"
	"time"
)

func TestPaceNarrativeSpacesStarts(t *testing.T) {
	w := &Worker{NarrativeMinInterval: 50 * time.Millisecond}
	start := time.Now()
	w.paceNarrative()
	w.paceNarrative()
	if elapsed := time.Since(start); elapsed < 50*time.Millisecond {
		t.Errorf("two paced starts took %v, want at least the 50ms interval", elapsed)
	}
}

func TestPaceNarrativeDisabled(t *testing.T) {
	w := &Worker{}
	start := time.Now()
	w.paceNarrative()
	w.paceNarrative()
	if elapsed := time.Since(start); elapsed > 20*time.Millisecond {
		t.Errorf("unpaced starts took %v, want no wait", elapsed)
	}
}
