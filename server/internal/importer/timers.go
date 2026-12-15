package importer

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/workcal"
)

// DefaultNotGoodReasons seeds each timer's "not good" quick-picks (Jeff, 2026-12-15).
var DefaultNotGoodReasons = []string{"Damaged packaging", "Seal failure", "Label wrong or missing", "Missing components",
	"Contamination / foreign material", "Out of spec (dimensions)", "Machine malfunction", "Other"}

// lotRe matches ITEM-LOT-QTY[UNIT], e.g. "9589R1-2330614-20CS", "977-S230101-11CS".
var lotRe = regexp.MustCompile(`^\s*(.+?)-([A-Za-z]?\d{5,})-(\d+)\s*([A-Za-z]*)\s*$`)

// ParseLot splits an entered lot string. ok is false when it doesn't match.
func ParseLot(s string) (item, lot string, qty int, unit string, ok bool) {
	m := lotRe.FindStringSubmatch(s)
	if m == nil {
		return "", "", 0, "", false
	}
	q, _ := strconv.Atoi(m[3])
	return strings.ToUpper(m[1]), strings.ToUpper(m[2]), q, strings.ToUpper(m[4]), true
}

type sfTimer struct {
	ID         int `json:"Id"`
	Name       string
	CalendarID *int `json:"CalendarId"`
}

type sfCycle struct {
	ID                     int `json:"Id"`
	StationID              int `json:"StationId"`
	SerialNumber           string
	CreatedAt, CompletedAt string
	IsCompletedProductGood bool
	Duration               string
	Status                 int
}

// sfTime parses SFIQ's offset-less local timestamps in the plant zone.
func sfTime(s string, loc *time.Location) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.ParseInLocation("2006-01-02T15:04:05.9999999", s, loc)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

// LoadTimers converts timer definitions and cycle history. cal supplies
// shifts (and each timer's break calendar is applied) for WorkedSeconds.
func LoadTimers(dir string, r Result, loc *time.Location, now time.Time) ([]model.Timer, []model.TimerRun, error) {
	var timers []sfTimer
	if err := readJSON(dir, "api_Timer.json", &timers); err != nil {
		return nil, nil, err
	}
	stationName := map[string]string{}
	for _, s := range r.Stations {
		stationName[s.ID] = s.Name
	}
	base := workcal.Calendar{Loc: loc}
	for _, s := range r.Shifts {
		st, err := workcal.ParseHHMM(s.Start)
		if err == nil {
			base.Shifts = append(base.Shifts, workcal.Shift{Name: s.Name, Days: mask(s.Days), Start: st, Duration: s.Minutes})
		}
	}
	breaks := map[string]workcal.Breaks{}
	for _, c := range r.Calendars {
		b := workcal.Breaks{Days: mask(c.Days)}
		for _, br := range c.Breaks {
			a, e1 := workcal.ParseHHMM(br.Start)
			z, e2 := workcal.ParseHHMM(br.End)
			if e1 == nil && e2 == nil {
				b.Windows = append(b.Windows, workcal.Window{Start: a, End: z})
			}
		}
		breaks[c.ID] = b
	}

	// Real timer placement per station (fallback: stations seen in history).
	var status []struct {
		Station struct {
			ID     int `json:"Id"`
			Timers []struct {
				TimerID int `json:"TimerId"`
			}
		}
	}
	placed := map[string][]string{}
	if err := readJSON(dir, "api_Station_GetAllStatus.json", &status); err == nil {
		for _, x := range status {
			for _, tm := range x.Station.Timers {
				placed[ID("t", tm.TimerID)] = append(placed[ID("t", tm.TimerID)], ID("s", x.Station.ID))
			}
		}
	}
	var outT []model.Timer
	var outR []model.TimerRun
	for _, t := range timers {
		tid := ID("t", t.ID)
		calID := ""
		if t.CalendarID != nil {
			calID = ID("c", *t.CalendarID)
		}
		cal := base
		if b, ok := breaks[calID]; ok {
			cal.Breaks = []workcal.Breaks{b}
		}
		var cycles []sfCycle
		_ = readJSON(dir, fmt.Sprintf("api_Timer_%d_TimerCycle.json", t.ID), &cycles)
		stations := map[string]bool{}
		var last time.Time
		for _, c := range cycles {
			sid := ID("s", c.StationID)
			stations[sid] = true
			run := model.TimerRun{
				ID: ID("tr", c.ID), TimerID: tid, TimerName: strings.TrimSpace(t.Name), StationID: sid, StationName: stationName[sid],
				Lot: strings.TrimSpace(c.SerialNumber), StartedAt: sfTime(c.CreatedAt, loc), CompletedAt: sfTime(c.CompletedAt, loc),
				Completed: c.Status == 6, Good: c.IsCompletedProductGood, Status: map[bool]string{true: "completed", false: "imported"}[c.Status == 6], SfiqSeconds: span(c.Duration), Source: "sfiq", SfiqID: strconv.Itoa(c.ID),
			}
			run.Item, run.LotNumber, run.Qty, run.Unit, _ = ParseLot(run.Lot)
			if !run.CompletedAt.IsZero() && run.CompletedAt.After(run.StartedAt) {
				run.WallSeconds = int(run.CompletedAt.Sub(run.StartedAt).Seconds())
				run.WorkedSeconds = int(cal.Worked(run.StartedAt, run.CompletedAt).Seconds())
			}
			if run.StartedAt.After(last) {
				last = run.StartedAt
			}
			outR = append(outR, run)
		}
		ids := make([]string, 0, len(stations))
		for s := range stations {
			ids = append(ids, s)
		}
		if p, ok := placed[tid]; ok {
			ids = append([]string(nil), p...)
		}
		sort.Strings(ids)
		outT = append(outT, model.Timer{ID: tid, Name: strings.TrimSpace(t.Name), StationIDs: ids, CalendarID: calID, NotGoodReasons: DefaultNotGoodReasons,
			Active: now.Sub(last) < 180*24*time.Hour, SfiqID: strconv.Itoa(t.ID), CreatedAt: now, UpdatedAt: now})
	}
	return outT, outR, nil
}

func mask(days []int) [7]bool {
	var m [7]bool
	for _, d := range days {
		if d >= 0 && d < 7 {
			m[d] = true
		}
	}
	return m
}
