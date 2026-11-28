package xla

import "testing"

func ip(v int) *int         { return &v }
func fp(v float64) *float64 { return &v }

func TestScoreAllSignals(t *testing.T) {
	// CSAT 5 -> 100, CES 1 -> 100, sentiment +1 -> 100
	r := Score(Signals{CSAT: ip(5), CES: ip(1), Sentiment: fp(1)}, DefaultWeights(), DefaultThresholds())
	if r.Score == nil || *r.Score != 100 || r.Band != BandGood || r.Measured != 3 {
		t.Fatalf("got %+v", r)
	}
}

func TestScoreRenormalisesMissingSignals(t *testing.T) {
	// Only CSAT 4 -> 75, regardless of the other weights.
	r := Score(Signals{CSAT: ip(4)}, DefaultWeights(), DefaultThresholds())
	if *r.Score != 75 || r.Band != BandWarning {
		t.Fatalf("got %+v", r)
	}
}

func TestScoreMixedAndReopen(t *testing.T) {
	// CSAT 3 -> 50 (w .5), CES 4 -> 50 (w .3), sentiment -0.2 -> 40 (w .2)
	// weighted = 25 + 15 + 8 = 48; one reopen -> 38
	r := Score(Signals{CSAT: ip(3), CES: ip(4), Sentiment: fp(-0.2), Reopened: 1}, DefaultWeights(), DefaultThresholds())
	if *r.Score != 38 || r.Band != BandCritical {
		t.Fatalf("got %+v", r)
	}
}

func TestScoreNoSignals(t *testing.T) {
	r := Score(Signals{}, DefaultWeights(), DefaultThresholds())
	if r.Score != nil || r.Band != BandUnknown {
		t.Fatalf("got %+v", r)
	}
}

func TestAverage(t *testing.T) {
	a := Score(Signals{CSAT: ip(5)}, DefaultWeights(), DefaultThresholds())
	b := Score(Signals{CSAT: ip(3)}, DefaultWeights(), DefaultThresholds())
	avg := Average([]Result{a, b, {Band: BandUnknown}}, DefaultThresholds())
	if *avg.Score != 75 || avg.Measured != 2 {
		t.Fatalf("got %+v", avg)
	}
}
