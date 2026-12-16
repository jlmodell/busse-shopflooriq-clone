package flow

import (
	"testing"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
)

var t0 = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

func wall(a, b time.Time) time.Duration { return b.Sub(a) }

var dir = Directory{
	Users: []model.User{
		{ID: "ana", Email: "ana@busseinc.com", Active: true, Department: "Warehouse", ManagerID: "mgr"},
		{ID: "tom", Email: "tom@busseinc.com", Active: true, Department: "Warehouse", ManagerID: "mgr"},
		{ID: "mgr", Email: "mgr@busseinc.com", Active: true, Department: "Warehouse", Title: "Warehouse Manager", ManagerID: "area"},
		{ID: "area", Email: "area@busseinc.com", Active: true, Title: "Area Manager", ManagerID: "dir"},
		{ID: "dir", Email: "dir@busseinc.com", Active: true, Title: "Director of Operations"},
		{ID: "gone", Email: "gone@busseinc.com", Active: false, Department: "Warehouse"},
	},
	Groups: []model.Group{{ID: "g1", Name: "Warehouse", MemberIDs: []string{"ana", "tom"}, Emails: []string{"warehouse@busseinc.com"}, Strategy: "first-available"}},
}

// The ladder from Jeff's example.
var erasers = model.Queue{ID: "erasers", Ladder: []model.Rung{
	{At: 0, Notify: []string{"group:Warehouse"}},
	{At: 30 * 60, Notify: []string{"group:Warehouse/all"}},
	{At: 60 * 60, Notify: []string{"manager-of:group:Warehouse"}},
	{At: 90 * 60, Notify: []string{"manager-of:role:Warehouse Manager"}},
	{At: 120 * 60, Notify: []string{"role:Director of Operations"}, Andon: AndonRed},
}}

func TestResolve(t *testing.T) {
	cases := []struct {
		targets []string
		emails  []string
	}{
		{[]string{"group:Warehouse"}, []string{"warehouse@busseinc.com", "ana@busseinc.com"}}, // first available
		{[]string{"group:warehouse/all"}, []string{"warehouse@busseinc.com", "ana@busseinc.com", "tom@busseinc.com"}},
		{[]string{"manager-of:group:Warehouse"}, []string{"mgr@busseinc.com"}},
		{[]string{"manager-of:role:Warehouse Manager"}, []string{"area@busseinc.com"}},
		{[]string{"dept:Warehouse"}, []string{"ana@busseinc.com", "tom@busseinc.com", "mgr@busseinc.com"}}, // inactive skipped
		{[]string{"email:Pp@BusseInc.com", "user:ana@busseinc.com"}, []string{"pp@busseinc.com", "ana@busseinc.com"}},
	}
	for _, c := range cases {
		r, probs := dir.Resolve(c.targets)
		if len(probs) != 0 || len(r.Emails) != len(c.emails) {
			t.Fatalf("%v -> %v %v", c.targets, r.Emails, probs)
		}
		for i := range c.emails {
			if r.Emails[i] != c.emails[i] {
				t.Fatalf("%v -> %v, want %v", c.targets, r.Emails, c.emails)
			}
		}
	}
	_, probs := dir.Resolve([]string{"group:Nope", "bogus:x", "email:nope", "role:CEO"})
	if len(probs) != 4 {
		t.Fatalf("problems = %v", probs)
	}
}

func TestFirstAvailableSkipsBusy(t *testing.T) {
	d := dir
	d.Busy = map[string]bool{"ana": true}
	r, _ := d.Resolve([]string{"group:Warehouse"})
	if r.Emails[len(r.Emails)-1] != "tom@busseinc.com" {
		t.Fatalf("got %v", r.Emails)
	}
}

func TestNextClimbsLadder(t *testing.T) {
	tk := model.Ticket{Status: ticket.Waiting, CreatedAt: t0}
	for _, c := range []struct {
		after time.Duration
		want  int
	}{{0, 0}, {29 * time.Minute, 0}, {30 * time.Minute, 1}, {61 * time.Minute, 2}, {95 * time.Minute, 3}, {5 * time.Hour, 4}} {
		if got := Next(tk, erasers, dir, wall, t0.Add(c.after)).Level; got != c.want {
			t.Fatalf("after %v: level %d, want %d", c.after, got, c.want)
		}
	}
}

func TestStopOnAcceptVsComplete(t *testing.T) {
	tk := model.Ticket{Status: ticket.Accepted, CreatedAt: t0}
	if got := Next(tk, erasers, dir, wall, t0.Add(2*time.Hour)).Level; got != 0 {
		t.Fatalf("accepted ticket climbed to %d", got)
	}
	q := erasers
	q.StopOn = "complete"
	if got := Next(tk, q, dir, wall, t0.Add(2*time.Hour)).Level; got != 4 {
		t.Fatalf("stopOn complete: level %d", got)
	}
}

func TestSkipBusyJumpsRung(t *testing.T) {
	q := erasers
	q.SkipBusy = true
	d := dir
	d.Busy = map[string]bool{"ana": true, "tom": true} // whole first rung busy
	st := Next(model.Ticket{Status: ticket.Waiting, CreatedAt: t0}, q, d, wall, t0)
	if st.Level != 2 || st.Reason == "" { // rung 0 and rung 1 (same people) both busy -> manager
		t.Fatalf("step = %+v", st)
	}
}

func TestRepeatPing(t *testing.T) {
	q := model.Queue{Ladder: []model.Rung{{At: 0}}, Repeat: 600}
	tk := model.Ticket{Status: ticket.Waiting, CreatedAt: t0, RungAt: t0}
	if Next(tk, q, dir, wall, t0.Add(9*time.Minute)).Ping {
		t.Fatal("pinged early")
	}
	if !Next(tk, q, dir, wall, t0.Add(10*time.Minute)).Ping {
		t.Fatal("no repeat ping")
	}
}

func TestLegacyLadder(t *testing.T) {
	q := model.Queue{WaitingWarnAfter: 300, AutoEscalateAfter: 900, Notify: map[string][]string{"0": {"pp@busseinc.com"}, "1": {"lead@busseinc.com"}}}
	l := Ladder(q)
	if len(l) != 3 || l[0].Notify[0] != "email:pp@busseinc.com" || l[1].At != 300 || l[2].Andon != AndonRed {
		t.Fatalf("ladder = %+v", l)
	}
}

func TestLightColor(t *testing.T) {
	stations := map[string]model.Station{"cnv1": {Color: "#2f80ed"}, "pad1": {Color: "#27AE60"}}
	queues := map[string]model.Queue{"erasers": erasers}
	a := model.Andon{QueueIDs: []string{"erasers"}}
	if c := LightColor(a, nil, queues, stations); c != "" {
		t.Fatalf("idle = %q", c)
	}
	open := []model.Ticket{
		{StationID: "pad1", QueueID: "erasers", Status: ticket.Waiting, CreatedAt: t0.Add(time.Minute)},
		{StationID: "cnv1", QueueID: "erasers", Status: ticket.Waiting, CreatedAt: t0},
	}
	if c := LightColor(a, open, queues, stations); c != "#2F80ED" { // oldest wins at equal level
		t.Fatalf("color = %q", c)
	}
	open[0].Level = 1
	if c := LightColor(a, open, queues, stations); c != "#27AE60" { // higher rung wins
		t.Fatalf("color = %q", c)
	}
	open[0].Level = 4
	if c := LightColor(a, open, queues, stations); c != "#27AE60" { // rungs never override: still the asking station
		t.Fatalf("color = %q", c)
	}
}

func TestResolveSkipsOffShift(t *testing.T) {
	d := Directory{
		Users: []model.User{
			{ID: "a", Email: "a@x.com", Active: true, Department: "Maint"},
			{ID: "b", Email: "b@x.com", Active: true, Department: "Maint"},
		},
		Off: map[string]bool{"a": true},
	}
	rc, _ := d.Resolve([]string{"dept:Maint"})
	if len(rc.Emails) != 1 || rc.Emails[0] != "b@x.com" {
		t.Fatalf("got %v", rc.Emails)
	}
	d.Off["b"] = true // everyone off: reach them all anyway
	rc, _ = d.Resolve([]string{"dept:Maint"})
	if len(rc.Emails) != 2 {
		t.Fatalf("all off: %v", rc.Emails)
	}
	rc, _ = d.Resolve([]string{"user:a@x.com"}) // named person: always
	if len(rc.Emails) != 1 {
		t.Fatalf("user: %v", rc.Emails)
	}
}
