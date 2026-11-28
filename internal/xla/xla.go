// Package xla computes Experience Level indicators from survey answers and
// AI-measured sentiment. Like the SLA engine it is pure and side-effect free.
package xla

import "math"

// Signals are the experience measurements collected for one ticket.
// Nil pointers mean "not measured" and are left out of the score.
type Signals struct {
	CSAT      *int     // 1 (very unhappy) .. 5 (very happy)
	CES       *int     // 1 (very easy) .. 7 (very hard)
	Sentiment *float64 // -1 (negative) .. +1 (positive), measured by AI on the thread
	Reopened  int      // how many times the ticket was reopened
}

// Weights of each signal in the composite index. They are renormalised over
// the signals actually present.
type Weights struct {
	CSAT, CES, Sentiment float64
	// ReopenPenalty is subtracted from the score for each reopening.
	ReopenPenalty float64
}

// DefaultWeights are the starter weights shipped with a new tenant.
func DefaultWeights() Weights {
	return Weights{CSAT: 0.5, CES: 0.3, Sentiment: 0.2, ReopenPenalty: 10}
}

// Thresholds split the 0-100 index into bands.
type Thresholds struct {
	Good, Warning float64
}

// DefaultThresholds match the dashboard: green from 80, amber from 65.
func DefaultThresholds() Thresholds { return Thresholds{Good: 80, Warning: 65} }

// Band is the traffic-light reading of a score.
type Band string

const (
	BandGood     Band = "good"
	BandWarning  Band = "warning"
	BandCritical Band = "critical"
	BandUnknown  Band = "unknown"
)

// Result is the composite experience index for a ticket or a service.
type Result struct {
	Score    *float64 `json:"score"`
	Band     Band     `json:"band"`
	Measured int      `json:"measured"` // number of signals used
}

// Score combines the signals into a 0-100 index.
func Score(s Signals, w Weights, t Thresholds) Result {
	var sum, weight float64
	n := 0
	add := func(v, wt float64) {
		sum += v * wt
		weight += wt
		n++
	}
	if s.CSAT != nil {
		add(clamp(float64(*s.CSAT-1)/4*100), w.CSAT)
	}
	if s.CES != nil {
		add(clamp(float64(7-*s.CES)/6*100), w.CES)
	}
	if s.Sentiment != nil {
		add(clamp((*s.Sentiment+1)/2*100), w.Sentiment)
	}
	if n == 0 || weight == 0 {
		return Result{Band: BandUnknown}
	}
	score := clamp(sum/weight - float64(s.Reopened)*w.ReopenPenalty)
	score = math.Round(score*10) / 10
	return Result{Score: &score, Band: band(score, t), Measured: n}
}

// Average aggregates ticket scores into a service-level index.
func Average(results []Result, t Thresholds) Result {
	var sum float64
	n := 0
	for _, r := range results {
		if r.Score != nil {
			sum += *r.Score
			n++
		}
	}
	if n == 0 {
		return Result{Band: BandUnknown}
	}
	avg := math.Round(sum/float64(n)*10) / 10
	return Result{Score: &avg, Band: band(avg, t), Measured: n}
}

func band(score float64, t Thresholds) Band {
	switch {
	case score >= t.Good:
		return BandGood
	case score >= t.Warning:
		return BandWarning
	default:
		return BandCritical
	}
}

func clamp(v float64) float64 { return math.Max(0, math.Min(100, v)) }
