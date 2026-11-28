package sla

import "time"

// State of an SLA target at a given instant.
type State string

const (
	StateOK       State = "ok"
	StateAtRisk   State = "at_risk"
	StateBreached State = "breached"
	StatePaused   State = "paused"
	StateMet      State = "met"
)

// AtRiskThreshold is the share of the target after which a ticket is at risk.
const AtRiskThreshold = 0.8

// Policy maps a priority (1 = highest) to a resolution target in business minutes.
type Policy struct {
	ResolutionMinutes map[int]int
}

// DefaultPolicy is the starter policy shipped with a new tenant.
func DefaultPolicy() Policy {
	return Policy{ResolutionMinutes: map[int]int{
		1: 4 * 60,  // P1: 4 business hours
		2: 8 * 60,  // P2: 1 business day
		3: 27 * 60, // P3: 3 business days
		4: 45 * 60, // P4: 5 business days
	}}
}

// Interval is a closed-open period; End is zero while the interval is open.
type Interval struct {
	Start, End time.Time
}

// Input is everything needed to evaluate a resolution SLA.
type Input struct {
	OpenedAt   time.Time
	ResolvedAt time.Time  // zero when still open
	Pauses     []Interval // periods spent in a pausing status (e.g. waiting for the customer)
	Target     int        // business minutes
}

// Status is the evaluated SLA.
type Status struct {
	State            State     `json:"state"`
	TargetMinutes    int       `json:"targetMinutes"`
	ElapsedMinutes   int       `json:"elapsedMinutes"`
	RemainingMinutes int       `json:"remainingMinutes"`
	Percent          int       `json:"percent"`
	DueAt            time.Time `json:"dueAt,omitzero"`
}

// Evaluate computes the SLA status at `now`.
func Evaluate(cal Calendar, in Input, now time.Time) Status {
	end := now
	if !in.ResolvedAt.IsZero() {
		end = in.ResolvedAt
	}
	paused := 0
	pausedNow := false
	for _, p := range in.Pauses {
		pe := p.End
		if pe.IsZero() {
			pe = end
			pausedNow = in.ResolvedAt.IsZero()
		}
		paused += cal.BusinessMinutes(p.Start, minTime(pe, end))
	}
	elapsed := cal.BusinessMinutes(in.OpenedAt, end) - paused
	if elapsed < 0 {
		elapsed = 0
	}
	st := Status{
		TargetMinutes:    in.Target,
		ElapsedMinutes:   elapsed,
		RemainingMinutes: in.Target - elapsed,
	}
	if in.Target > 0 {
		st.Percent = elapsed * 100 / in.Target
	}
	if !pausedNow {
		st.DueAt = cal.AddBusinessMinutes(in.OpenedAt, in.Target+paused)
	}
	switch {
	case !in.ResolvedAt.IsZero() && elapsed <= in.Target:
		st.State = StateMet
	case elapsed > in.Target:
		st.State = StateBreached
	case pausedNow:
		st.State = StatePaused
	case float64(elapsed) >= AtRiskThreshold*float64(in.Target):
		st.State = StateAtRisk
	default:
		st.State = StateOK
	}
	return st
}
