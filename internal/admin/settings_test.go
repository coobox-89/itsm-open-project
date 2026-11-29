package admin

import (
	"testing"
	"time"
)

func TestDefaultsAreValid(t *testing.T) {
	s := Defaults()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	cal := s.Calendar()
	if !cal.Workdays[time.Monday] || cal.Workdays[time.Sunday] || cal.Start != 540 || cal.End != 1080 {
		t.Fatalf("unexpected calendar %+v", cal)
	}
	if s.Policy().ResolutionMinutes[1] != 240 {
		t.Fatal("P1 should default to 4 business hours")
	}
}

func TestValidateRejects(t *testing.T) {
	cases := map[string]func(*Settings){
		"closing before opening": func(s *Settings) { s.Hours.End = "08:00" },
		"no workdays":            func(s *Settings) { s.Hours.Workdays = nil },
		"bad timezone":           func(s *Settings) { s.Hours.Timezone = "Mars/Base" },
		"targets not ordered":    func(s *Settings) { s.SLA.P1 = s.SLA.P4 + 60 },
		"weights all zero":       func(s *Settings) { s.XLA.CSAT, s.XLA.CES, s.XLA.Sentiment = 0, 0, 0 },
		"thresholds inverted":    func(s *Settings) { s.XLA.Warning = 90 },
		"unknown workflow":       func(s *Settings) { s.Workflow = "kanban" },
	}
	for name, mutate := range cases {
		s := Defaults()
		mutate(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestSundayWorkday(t *testing.T) {
	s := Defaults()
	s.Hours.Workdays = []int{7}
	if !s.Calendar().Workdays[time.Sunday] {
		t.Fatal("ISO day 7 must map to Sunday")
	}
}
