package importer

import (
	"testing"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

func TestParseLot(t *testing.T) {
	cases := []struct {
		in        string
		item, lot string
		qty       int
		unit      string
		ok        bool
	}{
		{"9589R1-2330614-20CS", "9589R1", "2330614", 20, "CS", true},
		{"829-2310256-2700pcs", "829", "2310256", 2700, "PCS", true},
		{"977-S230101-11CS", "977", "S230101", 11, "CS", true},
		{"714CR1-2210060", "", "", 0, "", false},
		{"723", "", "", 0, "", false},
		{"", "", "", 0, "", false},
	}
	for _, c := range cases {
		item, lot, qty, unit, ok := ParseLot(c.in)
		if item != c.item || lot != c.lot || qty != c.qty || unit != c.unit || ok != c.ok {
			t.Errorf("ParseLot(%q) = %q %q %d %q %v", c.in, item, lot, qty, unit, ok)
		}
	}
}

func TestLoadTimersWorkedExcludesLunch(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	dir := t.TempDir()
	write(t, dir, "api_Timer.json", `[{"Id":25,"Name":"Hand Labor Stopwatch ","CalendarId":12}]`)
	write(t, dir, "api_Timer_25_TimerCycle.json", `[{"Id":7,"StationId":104,"SerialNumber":"9589R1-2330614-20CS","CreatedAt":"2026-12-15T11:00:00.0","CompletedAt":"2026-12-15T13:00:00.0","IsCompletedProductGood":true,"Duration":"02:00:00","Status":6}]`)
	r := Result{
		Stations:  []model.Station{{ID: "sfiq-s-104", Name: "CNV1"}},
		Shifts:    []model.Shift{{Name: "First", Days: []int{1, 2, 3, 4, 5, 6}, Start: "06:30", Minutes: 570}},
		Calendars: []model.BreakCalendar{{ID: "sfiq-c-12", Days: []int{1, 2, 3, 4, 5, 6}, Breaks: []model.Break{{Start: "11:45", End: "12:15"}}}},
	}
	timers, runs, err := LoadTimers(dir, r, ny, time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(timers) != 1 || timers[0].Name != "Hand Labor Stopwatch" || !timers[0].Active || timers[0].CalendarID != "sfiq-c-12" {
		t.Fatalf("timers = %+v", timers)
	}
	run := runs[0]
	if run.Item != "9589R1" || run.Qty != 20 || run.StationName != "CNV1" || !run.Completed || !run.Good {
		t.Fatalf("run = %+v", run)
	}
	if run.WallSeconds != 7200 || run.WorkedSeconds != 5400 || run.SfiqSeconds != 7200 {
		t.Fatalf("wall %d worked %d sfiq %d", run.WallSeconds, run.WorkedSeconds, run.SfiqSeconds)
	}
	if run.StartedAt.Hour() != 16 { // 11:00 New York = 16:00 UTC
		t.Fatalf("startedAt = %v", run.StartedAt)
	}
}
