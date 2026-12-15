// Package workcal measures "working time": time inside a shift and outside
// a break, in the plant's time zone. Escalation clocks (and later timers) use
// it so a request raised just before lunch isn't overdue during lunch.
//
// Pure: no I/O. Times are converted to Loc before day/time-of-day math.
package workcal

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Window is a daily time-of-day range in minutes after midnight. End may be
// past 1440 for windows that cross midnight (e.g. 16:00 + 9h = 1500).
type Window struct {
	Start, End int
}

// Shift runs on Days (0=Sunday) starting at Start for Duration minutes.
type Shift struct {
	Name     string
	Days     [7]bool
	Start    int // minutes after midnight
	Duration int // minutes
}

// Breaks apply on Days; each window is within one day (may cross midnight).
type Breaks struct {
	Days    [7]bool
	Windows []Window
}

type Calendar struct {
	Loc    *time.Location
	Shifts []Shift
	Breaks []Breaks
}

// Empty reports whether no shifts are configured (then wall time is used).
func (c Calendar) Empty() bool { return len(c.Shifts) == 0 }

type span struct{ a, b time.Time }

// spansForDay returns working spans that START on the local calendar day d
// (shift windows minus break windows), as absolute times.
func (c Calendar) spansForDay(d time.Time) []span {
	y, m, dd := d.Date()
	mid := time.Date(y, m, dd, 0, 0, 0, 0, c.Loc)
	at := func(min int) time.Time { return mid.Add(time.Duration(min) * time.Minute) }
	wd := int(mid.Weekday())

	var work []span
	for _, s := range c.Shifts {
		if s.Days[wd] && s.Duration > 0 {
			work = append(work, span{at(s.Start), at(s.Start + s.Duration)})
		}
	}
	// Breaks from this day and the previous day (for ones that cross midnight).
	var brk []span
	for _, b := range c.Breaks {
		for off, day := range []int{0, -1} {
			_ = off
			w := (wd + 7 + day) % 7
			if !b.Days[w] {
				continue
			}
			base := day * 1440
			for _, win := range b.Windows {
				end := win.End
				if end <= win.Start {
					end += 1440
				}
				brk = append(brk, span{at(base + win.Start), at(base + end)})
			}
		}
	}
	var out []span
	for _, w := range work {
		out = append(out, subtract(w, brk)...)
	}
	return out
}

func subtract(w span, cuts []span) []span {
	parts := []span{w}
	for _, c := range cuts {
		var next []span
		for _, p := range parts {
			if !c.b.After(p.a) || !c.a.Before(p.b) { // no overlap
				next = append(next, p)
				continue
			}
			if c.a.After(p.a) {
				next = append(next, span{p.a, c.a})
			}
			if c.b.Before(p.b) {
				next = append(next, span{c.b, p.b})
			}
		}
		parts = next
	}
	return parts
}

// Worked returns working time between from and to. With no shifts configured
// it returns wall time.
func (c Calendar) Worked(from, to time.Time) time.Duration {
	if !to.After(from) {
		return 0
	}
	if c.Empty() {
		return to.Sub(from)
	}
	var total time.Duration
	// start a day early: shifts that began yesterday run past midnight
	day := from.In(c.Loc).AddDate(0, 0, -1)
	last := to.In(c.Loc)
	for !day.After(last) {
		for _, s := range c.spansForDay(day) {
			a, b := s.a, s.b
			if a.Before(from) {
				a = from
			}
			if b.After(to) {
				b = to
			}
			if b.After(a) {
				total += b.Sub(a)
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	return total
}

// ParseHHMM accepts "06:30", "06:30:00", or a .NET TimeSpan "1.01:00:00".
func ParseHHMM(s string) (int, error) {
	days := 0
	if i := strings.Index(s, "."); i > 0 && i < strings.Index(s, ":") {
		d, err := strconv.Atoi(s[:i])
		if err != nil {
			return 0, err
		}
		days, s = d, s[i+1:]
	}
	p := strings.Split(strings.SplitN(s, ".", 2)[0], ":")
	if len(p) < 2 {
		return 0, fmt.Errorf("workcal: bad time %q", s)
	}
	h, err1 := strconv.Atoi(p[0])
	m, err2 := strconv.Atoi(p[1])
	if err1 != nil || err2 != nil {
		return 0, fmt.Errorf("workcal: bad time %q", s)
	}
	return days*1440 + h*60 + m, nil
}

// OnShift reports whether t falls inside shift s (breaks don't count as off).
func OnShift(s Shift, t time.Time, loc *time.Location) bool {
	lt := t.In(loc)
	for _, back := range []int{1, 0} {
		y, m, d := lt.AddDate(0, 0, -back).Date()
		mid := time.Date(y, m, d, 0, 0, 0, 0, loc)
		if !s.Days[int(mid.Weekday())] || s.Duration <= 0 {
			continue
		}
		a := mid.Add(time.Duration(s.Start) * time.Minute)
		b := a.Add(time.Duration(s.Duration) * time.Minute)
		if !lt.Before(a) && lt.Before(b) {
			return true
		}
	}
	return false
}
