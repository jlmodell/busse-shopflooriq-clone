package workcal

import (
	"testing"
	"time"
)

var ny, _ = time.LoadLocation("America/New_York")

func monSat() [7]bool { return [7]bool{false, true, true, true, true, true, true} }

// Busse: first shift 06:30–16:00, second 16:00–01:00, lunch 11:45–12:15, pre-shift 01:00–06:30.
var cal = Calendar{
	Loc: ny,
	Shifts: []Shift{
		{Name: "First", Days: monSat(), Start: 6*60 + 30, Duration: 9*60 + 30},
		{Name: "Second", Days: monSat(), Start: 16 * 60, Duration: 9 * 60},
	},
	Breaks: []Breaks{{Days: monSat(), Windows: []Window{{11*60 + 45, 12*60 + 15}}}},
}

func at(day, hh, mm int) time.Time { return time.Date(2026, 12, day, hh, mm, 0, 0, ny) } // Dec 14 2026 = Monday

func TestWorked(t *testing.T) {
	tests := []struct {
		name     string
		from, to time.Time
		want     time.Duration
	}{
		{"plain morning", at(15, 9, 0), at(15, 9, 20), 20 * time.Minute},
		{"lunch excluded", at(15, 11, 40), at(15, 12, 20), 10 * time.Minute},
		{"overnight gap excluded", at(15, 0, 50), at(15, 6, 40), 20 * time.Minute}, // 00:50-01:00 + 06:30-06:40
		{"across shift change is continuous", at(15, 15, 50), at(15, 16, 10), 20 * time.Minute},
		{"sunday has no shifts", at(13, 9, 0), at(13, 17, 0), 0},
		{"saturday night into sunday", at(19, 23, 0), at(20, 2, 0), 2 * time.Hour}, // second shift Sat runs to 01:00 Sun
		{"backwards is zero", at(15, 10, 0), at(15, 9, 0), 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := cal.Worked(tc.from, tc.to); got != tc.want {
				t.Fatalf("Worked = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEmptyCalendarIsWallTime(t *testing.T) {
	c := Calendar{Loc: ny}
	if got := c.Worked(at(13, 9, 0), at(13, 10, 0)); got != time.Hour {
		t.Fatalf("got %v", got)
	}
}

func TestParseHHMM(t *testing.T) {
	for in, want := range map[string]int{"06:30": 390, "06:30:00": 390, "1.01:00:00": 1500, "00:00:00": 0} {
		if got, err := ParseHHMM(in); err != nil || got != want {
			t.Errorf("%q = %d %v", in, got, err)
		}
	}
	if _, err := ParseHHMM("nope"); err == nil {
		t.Error("expected error")
	}
}

func TestOnShift(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	night := Shift{Days: [7]bool{false, true, true, true, true, true, false}, Start: 22 * 60, Duration: 8 * 60} // Mon-Fri 22:00-06:00
	at := func(s string) time.Time { x, _ := time.ParseInLocation("2006-01-02 15:04", s, ny); return x }
	cases := map[string]bool{
		"2026-12-14 23:00": true,  // Monday night
		"2026-12-15 05:59": true,  // carries past midnight
		"2026-12-15 06:00": false, // ended
		"2026-12-15 12:00": false,
		"2026-12-13 23:00": false, // Sunday
	}
	for s, want := range cases {
		if got := OnShift(night, at(s), ny); got != want {
			t.Errorf("%s: got %v want %v", s, got, want)
		}
	}
}
