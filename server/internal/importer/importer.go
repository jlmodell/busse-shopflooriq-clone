// Package importer converts a tools/sfiq-export directory into our documents.
// It is idempotent: ids are derived from the Shop Floor IQ ids ("sfiq-q-24"),
// so re-running updates in place. Passwords and other secrets in the export
// are never read.
package importer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

// GoveeByAndon maps Shop Floor IQ andon ids to Govee devices (docs/ANDONS.md).
// Andon 29 "Mfg Maintenance" has no Govee device in Jeff's inventory.
var GoveeByAndon = map[int][2]string{
	14: {"DF:FB:D0:39:32:35:56:3B", "H6076"}, // Receiving Department -> RECEIVING
	16: {"D3:0E:D8:32:37:36:6B:6F", "H6052"}, // Decorrugation Room
	17: {"55:24:D8:32:37:36:75:42", "H6052"}, // Parts Prep Room
	18: {"EB:4D:D8:32:37:36:55:3E", "H6052"}, // Packoff Area -> Pack_Off
	19: {"49:DE:D4:32:37:36:13:28", "H6052"}, // Labels (Mezzanine)
	20: {"BE:44:D8:32:37:36:6C:3B", "H6052"}, // Label Room
	21: {"4A:7B:D8:32:37:36:55:87", "H6052"}, // QC Packaging Office
	22: {"A6:0E:C9:32:37:36:78:59", "H6052"}, // Jeisses Office
	23: {"B8:F9:D8:32:37:36:75:4C", "H6052"}, // Jonathans Desk
	28: {"77:B4:5C:E7:53:93:91:A6", "H6008"}, // Maintenance -> Maintenance_William
}

// QueuesByAndon comes from the Shop Floor IQ rules (which emailed
// andons@busseinc.com "NN ON/OFF"), plus 28/29 matched by name.
var QueuesByAndon = map[int][]int{
	14: {19, 21}, 22: {19, 21}, // warehouse / rush
	16: {24}, 17: {24, 20}, // parts; DHR -> parts prep
	18: {25}, 19: {25}, // box requests
	20: {29}, 23: {29}, // PKG dept assistance
	21: {26},     // QC
	28: {16},     // maintenance
	29: {33, 34}, // MFG + TOWEL maintenance
}

// DefaultQueueCalendar is the break calendar given to imported queues so
// escalation clocks pause for plant breaks (SFIQ had no per-queue calendar).
// 12 = "Hand Labor Breaks" (morning, lunch, afternoon, 2nd-shift breaks).
const DefaultQueueCalendar = 12

type Result struct {
	Shifts    []model.Shift
	Calendars []model.BreakCalendar
	Users     []model.User
	Queues    []model.Queue
	Stations  []model.Station
	Andons    []model.Andon
	Warnings  []string
}

func ID(kind string, sfiq any) string { return fmt.Sprintf("sfiq-%s-%v", kind, sfiq) }

type sfQueue struct {
	ID                                             int
	Name                                           string
	DepthThreshold                                 int
	IsReasonRequired, IsResultRequired             bool
	IsMultipleAllowed, IsCancelAllowed             bool
	QueuedWarningDuration, AssignedWarningDuration string
	AutoRejectDuration                             string
	OnlineUsers, OfflineUsers                      []struct {
		UserID string `json:"UserId"`
	}
}

type sfUser struct {
	ID        string `json:"Id"`
	Email     string
	FirstName string
	LastName  string
	IsHidden  bool
}

type sfStation struct {
	ID                          int `json:"Id"`
	Name                        string
	Order                       int
	IsLine                      bool
	IsRequireButtonConfirmation bool
}

type sfAndon struct {
	ID   int `json:"Id"`
	Name string
}

type sfHistory struct {
	Station struct {
		ID int `json:"Id"`
	}
}

// Load reads the export directory. adminEmails get the admin role.
func Load(dir string, adminEmails []string, now time.Time) (Result, error) {
	var r Result
	var users []sfUser
	if err := readJSON(dir, "api_User.json", &users); err != nil {
		return r, err
	}
	var qs []sfQueue
	if err := readJSON(dir, "api_Queue.json", &qs); err != nil {
		return r, err
	}
	var sts []sfStation
	if err := readJSON(dir, "api_Station.json", &sts); err != nil {
		return r, err
	}
	var ans []sfAndon
	if err := readJSON(dir, "api_Andon.json", &ans); err != nil {
		return r, err
	}
	email := map[string]string{}
	for _, u := range users {
		email[u.ID] = strings.ToLower(strings.TrimSpace(u.Email))
	}

	userQueues := map[string][]string{}
	stationQueues := map[int]map[string]bool{}
	for _, q := range qs {
		// per-queue detail has the responder lists
		var d sfQueue
		if err := readJSON(dir, fmt.Sprintf("api_Queue_%d.json", q.ID), &d); err == nil {
			q.OnlineUsers, q.OfflineUsers = d.OnlineUsers, d.OfflineUsers
		}
		qid := ID("q", q.ID)
		var to []string
		for _, ou := range append(q.OnlineUsers, q.OfflineUsers...) {
			if e := email[ou.UserID]; e != "" {
				to = append(to, e)
				userQueues[ou.UserID] = append(userQueues[ou.UserID], qid)
			}
		}
		to = uniq(to)
		r.Queues = append(r.Queues, model.Queue{
			ID: qid, Name: strings.TrimSpace(q.Name), SfiqID: strconv.Itoa(q.ID),
			Notify:  map[string][]string{"0": to, "1": to, "2": to},
			Reasons: []string{}, Results: []string{}, Escalation: []any{}, OnlineUserIDs: []string{},
			ReasonRequired: q.IsReasonRequired, ResultRequired: q.IsResultRequired,
			MultipleAllowed: q.IsMultipleAllowed, CancelAllowed: q.IsCancelAllowed,
			WaitingWarnAfter: span(q.QueuedWarningDuration), AssignedWarnAfter: span(q.AssignedWarningDuration),
			AutoEscalateAfter: span(q.AutoRejectDuration), DepthThreshold: q.DepthThreshold,
			CalendarID: ID("c", DefaultQueueCalendar),
			CreatedAt:  now, UpdatedAt: now,
		})
		// which stations have used this queue
		var hist []sfHistory
		if err := readJSON(dir, fmt.Sprintf("api_Queue_%d_History.json", q.ID), &hist); err == nil {
			for _, h := range hist {
				if h.Station.ID == 0 {
					continue
				}
				if stationQueues[h.Station.ID] == nil {
					stationQueues[h.Station.ID] = map[string]bool{}
				}
				stationQueues[h.Station.ID][qid] = true
			}
		}
	}

	for _, u := range users {
		e := email[u.ID]
		if !strings.HasSuffix(e, "@busseinc.com") {
			r.Warnings = append(r.Warnings, fmt.Sprintf("user %s %s skipped: no busseinc.com email", u.FirstName, u.LastName))
			continue
		}
		roles := []string{}
		if len(userQueues[u.ID]) > 0 {
			roles = append(roles, model.RoleResponder)
		}
		for _, a := range adminEmails {
			if a == e {
				roles = append(roles, model.RoleAdmin)
			}
		}
		qids := uniq(userQueues[u.ID])
		if qids == nil {
			qids = []string{}
		}
		r.Users = append(r.Users, model.User{ID: ID("u", u.ID), Email: e, Name: strings.TrimSpace(u.FirstName + " " + u.LastName),
			Roles: roles, Active: !u.IsHidden, QueueIDs: qids, SfiqID: u.ID, CreatedAt: now, UpdatedAt: now})
	}

	allQueues := make([]string, 0, len(r.Queues))
	for _, q := range r.Queues {
		allQueues = append(allQueues, q.ID)
	}
	for _, s := range sts {
		qids := keys(stationQueues[s.ID])
		if len(qids) == 0 {
			qids = []string{} // empty = may call every queue
		}
		r.Stations = append(r.Stations, model.Station{ID: ID("s", s.ID), Name: strings.TrimSpace(s.Name), Order: s.Order,
			QueueIDs: qids, AndonIDs: []string{}, RequireConfirm: s.IsRequireButtonConfirmation, SfiqID: strconv.Itoa(s.ID), CreatedAt: now, UpdatedAt: now})
	}
	_ = allQueues

	for _, a := range ans {
		an := model.Andon{ID: ID("a", a.ID), Name: strings.TrimSpace(a.Name), StationIDs: []string{}, QueueIDs: []string{},
			State: model.AndonGreen, SfiqID: strconv.Itoa(a.ID), CreatedAt: now, UpdatedAt: now}
		if g, ok := GoveeByAndon[a.ID]; ok {
			an.GoveeDevice, an.GoveeModel = g[0], g[1]
		} else {
			r.Warnings = append(r.Warnings, fmt.Sprintf("andon %d %q has no Govee device (virtual only)", a.ID, a.Name))
		}
		for _, q := range QueuesByAndon[a.ID] {
			an.QueueIDs = append(an.QueueIDs, ID("q", q))
		}
		r.Andons = append(r.Andons, an)
	}
	if err := loadCalendars(dir, &r, now); err != nil {
		r.Warnings = append(r.Warnings, "shifts/calendars not imported: "+err.Error())
	}
	return r, nil
}

type sfDays struct {
	IsActiveSunday, IsActiveMonday, IsActiveTuesday, IsActiveWednesday, IsActiveThursday, IsActiveFriday, IsActiveSaturday bool
}

func (d sfDays) list() []int {
	var out []int
	for i, on := range []bool{d.IsActiveSunday, d.IsActiveMonday, d.IsActiveTuesday, d.IsActiveWednesday, d.IsActiveThursday, d.IsActiveFriday, d.IsActiveSaturday} {
		if on {
			out = append(out, i)
		}
	}
	return out
}

func hhmm(s string) string {
	p := strings.Split(strings.SplitN(s, ".", 2)[len(strings.SplitN(s, ".", 2))-1], ":")
	if strings.Count(s, ":") == 2 && strings.Index(s, ".") > 0 && strings.Index(s, ".") < strings.Index(s, ":") {
		p = strings.Split(s[strings.Index(s, ".")+1:], ":")
	}
	if len(p) < 2 {
		return s
	}
	return p[0] + ":" + p[1]
}

func loadCalendars(dir string, r *Result, now time.Time) error {
	var shifts []struct {
		ID        int `json:"Id"`
		Name      string
		StartTime string
		Duration  string
		sfDays
	}
	if err := readJSON(dir, "api_Shift.json", &shifts); err != nil {
		return err
	}
	for _, s := range shifts {
		r.Shifts = append(r.Shifts, model.Shift{ID: ID("sh", s.ID), Name: strings.TrimSpace(s.Name), Days: s.list(),
			Start: hhmm(s.StartTime), Minutes: span(s.Duration) / 60, SfiqID: strconv.Itoa(s.ID), CreatedAt: now, UpdatedAt: now})
	}
	var cals []struct {
		ID     int `json:"Id"`
		Name   string
		Breaks []struct {
			Name                         string
			BreakStartTime, BreakEndTime string
		}
		sfDays
	}
	if err := readJSON(dir, "api_Calendar.json", &cals); err != nil {
		return err
	}
	for _, c := range cals {
		bc := model.BreakCalendar{ID: ID("c", c.ID), Name: strings.TrimSpace(c.Name), Days: c.list(), Breaks: []model.Break{},
			SfiqID: strconv.Itoa(c.ID), CreatedAt: now, UpdatedAt: now}
		for _, b := range c.Breaks {
			bc.Breaks = append(bc.Breaks, model.Break{Name: strings.TrimSpace(b.Name), Start: hhmm(b.BreakStartTime), End: hhmm(b.BreakEndTime)})
		}
		r.Calendars = append(r.Calendars, bc)
	}
	return nil
}

func readJSON(dir, name string, v any) error {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// span parses a .NET TimeSpan "hh:mm:ss[.fffffff]" or "d.hh:mm:ss" into seconds.
func span(s string) int {
	if s == "" {
		return 0
	}
	days := 0
	if i := strings.Index(s, "."); i > 0 && i < strings.Index(s, ":") {
		days, _ = strconv.Atoi(s[:i])
		s = s[i+1:]
	}
	s = strings.SplitN(s, ".", 2)[0]
	p := strings.Split(s, ":")
	if len(p) != 3 {
		return 0
	}
	h, _ := strconv.Atoi(p[0])
	m, _ := strconv.Atoi(p[1])
	sec, _ := strconv.Atoi(p[2])
	return days*86400 + h*3600 + m*60 + sec
}

func uniq(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func keys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
