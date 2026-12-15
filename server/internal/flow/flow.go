// Package flow is the comms ladder engine (docs/COMMS.md). Pure: given a
// request, its queue's ladder, the people directory and the clock, it says
// which rung the request should be on, who that reaches, and what color the
// responder-area lights should show. No I/O.
package flow

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
)

// Elapsed measures working time between two instants.
type Elapsed func(from, to time.Time) time.Duration

const (
	AndonStation = ""    // show the requesting station's color
	AndonRed     = "red" // alarm
)

// Ladder returns q's rungs, deriving them from the legacy fields when the
// queue has no explicit ladder (so imported queues behave exactly as before).
func Ladder(q model.Queue) []model.Rung {
	if len(q.Ladder) > 0 {
		return q.Ladder
	}
	email := func(level string) []string {
		var out []string
		for _, e := range q.Notify[level] {
			out = append(out, "email:"+e)
		}
		return out
	}
	r := []model.Rung{{At: 0, Label: "New request", Notify: email("0"), Channels: []string{"screen", "email", "push"}}}
	warn := q.WaitingWarnAfter
	if warn > 0 {
		r = append(r, model.Rung{At: warn, Label: "Overdue", Notify: email("1"), Channels: []string{"screen", "email", "push"}})
	}
	if esc := EscalateAt(warn, q.AutoEscalateAfter); esc > 0 {
		r = append(r, model.Rung{At: esc, Label: "Escalated", Notify: email("2"), Channels: []string{"screen", "email", "push"}, Andon: AndonRed})
	}
	return r
}

// EscalateAt places the "Escalated" rung for legacy timers. SFIQ's
// auto-reject was often shorter than the warning (e.g. warn 15m, reject 5m),
// so when it isn't later than the warning it counts from the warning.
func EscalateAt(warn, auto int) int {
	switch {
	case auto <= 0:
		return 0
	case auto > warn:
		return auto
	default:
		return warn + auto
	}
}

// Directory resolves notify targets.
type Directory struct {
	Users  []model.User
	Groups []model.Group
	Busy   map[string]bool // user id -> working another open request
	Off    map[string]bool // user id -> off shift or away right now
}

func (d Directory) userBy(key string) (model.User, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, u := range d.Users {
		if u.ID == key || strings.ToLower(u.Email) == key {
			return u, true
		}
	}
	return model.User{}, false
}

func (d Directory) group(key string) (model.Group, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, g := range d.Groups {
		if g.ID == key || strings.ToLower(g.Name) == key {
			return g, true
		}
	}
	return model.Group{}, false
}

// Recipients is who a rung reaches.
type Recipients struct {
	UserIDs []string // directory people (used for busy checks, phone/push later)
	Emails  []string // every address to email
}

func (r *Recipients) addUser(u model.User) {
	if !u.Active {
		return
	}
	if !slices.Contains(r.UserIDs, u.ID) {
		r.UserIDs = append(r.UserIDs, u.ID)
	}
	r.addEmail(u.Email)
}

func (r *Recipients) addEmail(e string) {
	e = strings.ToLower(strings.TrimSpace(e))
	if e != "" && !slices.Contains(r.Emails, e) {
		r.Emails = append(r.Emails, e)
	}
}

// Resolve expands targets. Unknown targets are returned as problems (for the
// builder's validation and the dry run), never panics.
func (d Directory) Resolve(targets []string) (Recipients, []string) {
	var r Recipients
	var problems []string
	for _, t := range targets {
		for _, p := range d.resolveOne(t, &r) {
			problems = append(problems, p)
		}
	}
	return r, problems
}

func (d Directory) people(target string) ([]model.User, error) {
	kind, arg, _ := strings.Cut(strings.TrimSpace(target), ":")
	switch strings.ToLower(kind) {
	case "user":
		if u, ok := d.userBy(arg); ok {
			return []model.User{u}, nil
		}
		return nil, fmt.Errorf("no user %q", arg)
	case "group":
		name := strings.TrimSuffix(arg, "/all")
		g, ok := d.group(name)
		if !ok {
			return nil, fmt.Errorf("no group %q", name)
		}
		var out []model.User
		for _, id := range g.MemberIDs {
			if u, ok := d.userBy(id); ok {
				out = append(out, u)
			}
		}
		return out, nil
	case "dept":
		var out []model.User
		for _, u := range d.Users {
			if strings.EqualFold(u.Department, arg) {
				out = append(out, u)
			}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("nobody in department %q", arg)
		}
		return out, nil
	case "role":
		var out []model.User
		for _, u := range d.Users {
			if strings.EqualFold(u.Title, arg) {
				out = append(out, u)
			}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("nobody with title %q", arg)
		}
		return out, nil
	case "manager-of":
		base, err := d.people(arg)
		if err != nil {
			return nil, err
		}
		var out []model.User
		for _, u := range base {
			if m, ok := d.userBy(u.ManagerID); ok && !slices.ContainsFunc(out, func(x model.User) bool { return x.ID == m.ID }) {
				out = append(out, m)
			}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("no manager on file for %q", arg)
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown target %q (use group:, user:, email:, dept:, role:, manager-of:)", target)
}

func (d Directory) resolveOne(target string, r *Recipients) []string {
	kind, arg, _ := strings.Cut(strings.TrimSpace(target), ":")
	if strings.EqualFold(kind, "email") {
		if !strings.Contains(arg, "@") {
			return []string{fmt.Sprintf("bad email %q", arg)}
		}
		r.addEmail(arg)
		return nil
	}
	ppl, err := d.people(target)
	if err != nil {
		return []string{err.Error()}
	}
	if !strings.EqualFold(kind, "user") && len(d.Off) > 0 {
		// Skip people who are off shift or away, unless that leaves nobody.
		var on []model.User
		for _, u := range ppl {
			if !d.Off[u.ID] {
				on = append(on, u)
			}
		}
		if len(on) > 0 {
			ppl = on
		}
	}
	if strings.EqualFold(kind, "group") {
		g, _ := d.group(strings.TrimSuffix(arg, "/all"))
		for _, e := range g.Emails {
			r.addEmail(e)
		}
		if g.Strategy == "first-available" && !strings.HasSuffix(arg, "/all") {
			for _, u := range ppl {
				if u.Active && !d.Busy[u.ID] {
					r.addUser(u)
					return nil
				}
			}
			// nobody free: reach them all
		}
	}
	for _, u := range ppl {
		r.addUser(u)
	}
	return nil
}

// allBusy: rung people exist and every one of them is busy.
func (d Directory) allBusy(rung model.Rung) bool {
	rc, _ := d.Resolve(rung.Notify)
	if len(rc.UserIDs) == 0 {
		return false
	}
	for _, id := range rc.UserIDs {
		if !d.Busy[id] {
			return false
		}
	}
	return true
}

// Step is what should happen to a request now.
type Step struct {
	Level  int    // rung the request should be on
	Ping   bool   // re-notify everyone reached (repeat)
	Reason string // for the ticket history, e.g. "30m working time" or "skipped: all busy"
}

// Next decides the rung. Levels only go up; transfers reset them elsewhere.
func Next(t model.Ticket, q model.Queue, d Directory, el Elapsed, now time.Time) Step {
	ladder := Ladder(q)
	st := Step{Level: t.Level}
	if !t.Open() || len(ladder) == 0 {
		return st
	}
	stopOnAccept := q.StopOn != "complete"
	if stopOnAccept && t.Status != ticket.Waiting {
		return st
	}
	worked := el(t.CreatedAt, now)
	target := 0
	for i, r := range ladder {
		if worked >= time.Duration(r.At)*time.Second {
			target = i
		}
	}
	if target > st.Level {
		st.Level, st.Reason = target, fmt.Sprintf("%s working time", worked.Round(time.Minute))
	}
	if q.SkipBusy {
		for st.Level+1 < len(ladder) && d.allBusy(ladder[st.Level]) {
			st.Level++
			st.Reason = "skipped a rung: everyone on it is busy with another request"
		}
	}
	if st.Level == t.Level && st.Level == len(ladder)-1 && q.Repeat > 0 && !t.RungAt.IsZero() &&
		el(t.RungAt, now) >= time.Duration(q.Repeat)*time.Second {
		st.Ping, st.Reason = true, "repeat reminder"
	}
	return st
}

// LightColor picks what a responder-area light shows: the most urgent open
// request it covers (highest rung, then oldest). "" = off.
func LightColor(a model.Andon, open []model.Ticket, queues map[string]model.Queue, stations map[string]model.Station) string {
	var best *model.Ticket
	for i := range open {
		t := &open[i]
		if !t.Open() || !(slices.Contains(a.StationIDs, t.StationID) || slices.Contains(a.QueueIDs, t.QueueID)) {
			continue
		}
		if best == nil || t.Level > best.Level || (t.Level == best.Level && t.CreatedAt.Before(best.CreatedAt)) {
			best = t
		}
	}
	if best == nil {
		return ""
	}
	ladder := Ladder(queues[best.QueueID])
	mode := AndonStation
	if best.Level < len(ladder) {
		mode = ladder[best.Level].Andon
	}
	switch {
	case mode == AndonRed:
		return "#FF0000"
	case strings.HasPrefix(mode, "#"):
		return strings.ToUpper(mode)
	}
	if c := stations[best.StationID].Color; c != "" {
		return strings.ToUpper(c)
	}
	return "#FFB400" // station has no color yet: amber
}

// Palette gives stations distinct colors (assigned in order by the importer).
var Palette = []string{
	"#2F80ED", "#27AE60", "#9B51E0", "#F2994A", "#00B8D9", "#EB5757", "#F2C94C", "#6FCF97",
	"#BB6BD9", "#56CCF2", "#D35400", "#1ABC9C", "#E91E63", "#8BC34A", "#3F51B5", "#FF9800",
}
