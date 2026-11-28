// Package sla computes service level targets on a business-hours calendar.
//
// Every function in this package is pure: it receives the clock as an
// argument, so the engine can be tested exhaustively without a database.
package sla

import (
	"fmt"
	"time"
)

// Calendar describes the working time used to measure an SLA.
type Calendar struct {
	Location *time.Location
	// Workdays are the weekdays on which the service is staffed.
	Workdays map[time.Weekday]bool
	// Start and End are minutes after midnight (e.g. 9*60 and 18*60).
	Start, End int
	// Holidays returns true when the given local date is not a working day.
	Holidays func(year int, month time.Month, day int) bool
}

// DefaultItalianCalendar is Monday to Friday, 09:00-18:00 Europe/Rome,
// closed on Italian national holidays.
func DefaultItalianCalendar() (Calendar, error) {
	loc, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		return Calendar{}, fmt.Errorf("load Europe/Rome: %w", err)
	}
	return Calendar{
		Location: loc,
		Workdays: map[time.Weekday]bool{
			time.Monday: true, time.Tuesday: true, time.Wednesday: true,
			time.Thursday: true, time.Friday: true,
		},
		Start:    9 * 60,
		End:      18 * 60,
		Holidays: ItalianHoliday,
	}, nil
}

// ItalianHoliday reports the national public holidays of Italy.
// Local holidays (patron saints) are configured per tenant in a later release.
func ItalianHoliday(year int, month time.Month, day int) bool {
	fixed := [][2]int{
		{1, 1}, {1, 6}, {4, 25}, {5, 1}, {6, 2}, {8, 15}, {11, 1}, {12, 8}, {12, 25}, {12, 26},
	}
	for _, f := range fixed {
		if int(month) == f[0] && day == f[1] {
			return true
		}
	}
	em := easterSunday(year).AddDate(0, 0, 1) // Easter Monday
	return month == em.Month() && day == em.Day()
}

// easterSunday uses the anonymous Gregorian algorithm (Meeus/Jones/Butcher).
func easterSunday(year int) time.Time {
	a := year % 19
	b := year / 100
	c := year % 100
	d := b / 4
	e := b % 4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i := c / 4
	k := c % 4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := ((h + l - 7*m + 114) % 31) + 1
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
}

func (c Calendar) isWorkday(t time.Time) bool {
	if !c.Workdays[t.Weekday()] {
		return false
	}
	return c.Holidays == nil || !c.Holidays(t.Year(), t.Month(), t.Day())
}

// window returns the working interval of the local day that contains t.
func (c Calendar) window(t time.Time) (time.Time, time.Time) {
	y, m, d := t.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, c.Location)
	return day.Add(time.Duration(c.Start) * time.Minute), day.Add(time.Duration(c.End) * time.Minute)
}

// BusinessMinutes counts working minutes in [from, to).
func (c Calendar) BusinessMinutes(from, to time.Time) int {
	if !to.After(from) {
		return 0
	}
	from, to = from.In(c.Location), to.In(c.Location)
	total := time.Duration(0)
	for day := from; ; {
		ws, we := c.window(day)
		if ws.After(to) || ws.Equal(to) {
			break
		}
		if c.isWorkday(day) {
			s, e := maxTime(ws, from), minTime(we, to)
			if e.After(s) {
				total += e.Sub(s)
			}
		}
		y, m, d := day.Date()
		day = time.Date(y, m, d+1, 0, 0, 0, 0, c.Location)
	}
	return int(total / time.Minute)
}

// AddBusinessMinutes returns the instant at which `minutes` working minutes
// have elapsed after start.
func (c Calendar) AddBusinessMinutes(start time.Time, minutes int) time.Time {
	t := start.In(c.Location)
	remaining := time.Duration(minutes) * time.Minute
	for guard := 0; guard < 3660; guard++ { // at most ~10 years of days
		ws, we := c.window(t)
		if c.isWorkday(t) && t.Before(we) {
			s := maxTime(t, ws)
			avail := we.Sub(s)
			if remaining <= avail {
				return s.Add(remaining)
			}
			remaining -= avail
		}
		y, m, d := t.Date()
		t = time.Date(y, m, d+1, 0, 0, 0, 0, c.Location)
	}
	return t
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
