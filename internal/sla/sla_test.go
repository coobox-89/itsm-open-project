package sla

import (
	"testing"
	"time"
)

func cal(t *testing.T) Calendar {
	t.Helper()
	c, err := DefaultItalianCalendar()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func at(c Calendar, y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, c.Location)
}

func TestEaster(t *testing.T) {
	cases := map[int]string{2024: "2024-03-31", 2025: "2025-04-20", 2026: "2026-04-05", 2027: "2027-03-28"}
	for y, want := range cases {
		if got := easterSunday(y).Format("2006-01-02"); got != want {
			t.Errorf("easter %d = %s, want %s", y, got, want)
		}
	}
}

func TestHolidays(t *testing.T) {
	if !ItalianHoliday(2026, time.April, 6) {
		t.Error("Easter Monday 2026 must be a holiday")
	}
	if !ItalianHoliday(2026, time.June, 2) {
		t.Error("2 June must be a holiday")
	}
	if ItalianHoliday(2026, time.June, 3) {
		t.Error("3 June is a working day")
	}
}

// Acceptance criterion E3.1: a P2 opened on 24/12 at 17:00 with a 9-18
// Mon-Fri calendar skips 25 and 26 December and the weekend.
func TestChristmasP2(t *testing.T) {
	c := cal(t)
	opened := at(c, 2026, time.December, 24, 17, 0) // Thursday
	due := c.AddBusinessMinutes(opened, DefaultPolicy().ResolutionMinutes[2])
	want := at(c, 2026, time.December, 28, 16, 0) // Monday
	if !due.Equal(want) {
		t.Fatalf("due = %s, want %s", due, want)
	}
}

func TestOutsideHoursStartsNextMorning(t *testing.T) {
	c := cal(t)
	opened := at(c, 2026, time.November, 27, 20, 30) // Friday evening
	due := c.AddBusinessMinutes(opened, 60)
	want := at(c, 2026, time.November, 30, 10, 0) // Monday 10:00
	if !due.Equal(want) {
		t.Fatalf("due = %s, want %s", due, want)
	}
}

func TestBusinessMinutes(t *testing.T) {
	c := cal(t)
	got := c.BusinessMinutes(at(c, 2026, time.November, 27, 17, 0), at(c, 2026, time.November, 30, 10, 0))
	if got != 120 {
		t.Fatalf("got %d, want 120", got)
	}
}

func TestEvaluateStates(t *testing.T) {
	c := cal(t)
	opened := at(c, 2026, time.November, 30, 9, 0)
	in := Input{OpenedAt: opened, Target: 240}

	if s := Evaluate(c, in, at(c, 2026, time.November, 30, 10, 0)); s.State != StateOK || s.ElapsedMinutes != 60 {
		t.Fatalf("expected ok/60, got %+v", s)
	}
	if s := Evaluate(c, in, at(c, 2026, time.November, 30, 12, 15)); s.State != StateAtRisk {
		t.Fatalf("expected at_risk, got %+v", s)
	}
	if s := Evaluate(c, in, at(c, 2026, time.November, 30, 13, 30)); s.State != StateBreached {
		t.Fatalf("expected breached, got %+v", s)
	}
	resolved := in
	resolved.ResolvedAt = at(c, 2026, time.November, 30, 11, 0)
	if s := Evaluate(c, resolved, at(c, 2026, time.December, 3, 9, 0)); s.State != StateMet || s.ElapsedMinutes != 120 {
		t.Fatalf("expected met/120, got %+v", s)
	}
}

// Acceptance criterion E3.2: the timer stops while the ticket waits for the
// customer, and restarts on exit; the due date moves accordingly.
func TestPause(t *testing.T) {
	c := cal(t)
	opened := at(c, 2026, time.November, 30, 9, 0)
	in := Input{
		OpenedAt: opened,
		Target:   240,
		Pauses:   []Interval{{Start: at(c, 2026, time.November, 30, 10, 0)}},
	}
	s := Evaluate(c, in, at(c, 2026, time.November, 30, 15, 0))
	if s.State != StatePaused || s.ElapsedMinutes != 60 || !s.DueAt.IsZero() {
		t.Fatalf("expected paused at 60 min with no due date, got %+v", s)
	}

	in.Pauses[0].End = at(c, 2026, time.November, 30, 14, 0)
	s = Evaluate(c, in, at(c, 2026, time.November, 30, 15, 0))
	if s.State != StateOK || s.ElapsedMinutes != 120 {
		t.Fatalf("expected ok/120 after resume, got %+v", s)
	}
	if want := at(c, 2026, time.November, 30, 17, 0); !s.DueAt.Equal(want) {
		t.Fatalf("due = %s, want %s", s.DueAt, want)
	}
}
