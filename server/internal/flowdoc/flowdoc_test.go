package flowdoc

import (
	"strings"
	"testing"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/flow"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

var env = Env{
	Stations: []model.Station{
		{ID: "s1", Name: "CNV1", Color: "#2F80ED", QueueIDs: []string{"q1"}},
		{ID: "s2", Name: "CNV2", QueueIDs: []string{"q1"}},
		{ID: "s3", Name: "Table"},
		{ID: "s4", Name: "Pad Print 1", QueueIDs: []string{"q1"}},
	},
	Lines:     []model.Line{{ID: "l1", Name: "Hand Labor", StationIDs: []string{"s1", "s2", "s3"}}, {ID: "l2", Name: "Duo", StationIDs: []string{"s1", "s2"}}},
	Calendars: []model.BreakCalendar{{ID: "c1", Name: "Hand Labor Breaks"}},
	Dir: flow.Directory{
		Users:  []model.User{{ID: "u1", Name: "Ana", Email: "ana@busseinc.com", Active: true, ManagerID: "u2"}, {ID: "u2", Name: "Max", Email: "max@busseinc.com", Active: true, Title: "Warehouse Manager"}},
		Groups: []model.Group{{ID: "g1", Name: "Warehouse", MemberIDs: []string{"u1"}}},
	},
}

const erasers = `
name: Ran out of erasers
color: "#2F80ED"
stations: [line:Hand Labor, Pad Print 1]
message: "{station} is out of erasers. {note}"
require: { reason: false, result: true }
results: [Delivered, Backordered]
calendar: Hand Labor Breaks
skip_busy: true
repeat: 30m
ladder:
  - at: 0m
    notify: [group:Warehouse]
    channels: [screen, email, push]
  - at: 30m
    label: Dept manager
    notify: [manager-of:group:Warehouse]
  - at: 1h
    notify: [role:Warehouse Manager]
    andon: red
`

func TestBuildValid(t *testing.T) {
	d, err := Parse([]byte(erasers))
	if err != nil {
		t.Fatal(err)
	}
	res, probs := Build(d, model.Queue{ID: "q9"}, env)
	if len(probs) != 0 {
		t.Fatalf("problems: %v", probs)
	}
	q := res.Queue
	if q.ID != "q9" || q.CalendarID != "c1" || q.Repeat != 1800 || !q.ResultRequired || len(q.Ladder) != 3 || q.Ladder[1].At != 1800 || q.Ladder[2].Andon != "" { // andon is accepted but ignored
		t.Fatalf("queue = %+v", q)
	}
	if strings.Join(res.StationIDs, ",") != "s1,s2,s3,s4" {
		t.Fatalf("stations = %v", res.StationIDs)
	}
	if q.Ladder[1].Channels[1] != "email" { // default channels
		t.Fatalf("default channels = %v", q.Ladder[1].Channels)
	}
}

func TestBuildProblems(t *testing.T) {
	bad := `
name: ""
color: blue
stations: [CNV 1, line:Nope]
stop_on: sometime
repeat: 10s
calendar: Lunch
ladder:
  - at: 5m
    notify: [group:Warehose]
    channels: [pager]
    andon: purple
  - at: 1m
    notify: []
`
	d, err := Parse([]byte(bad))
	if err != nil {
		t.Fatal(err)
	}
	_, probs := Build(d, model.Queue{}, env)
	all := strings.Join(probs, "\n")
	for _, want := range []string{"name is required", "color \"blue\"", `did you mean "CNV1"`, `line "Nope"`, "stop_on", "repeat", `calendar "Lunch"`,
		"rung 1 must be at 0m", `no group "Warehose"`, `unknown channel "pager"`, "rung 2: at 1m must be later", "rung 2: notify is empty"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing problem %q in:\n%s", want, all)
		}
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	if _, err := Parse([]byte("name: x\nladdr: []\n")); err == nil {
		t.Fatal("typo'd field should fail")
	}
}

func TestRoundTrip(t *testing.T) {
	d, _ := Parse([]byte(erasers))
	res, _ := Build(d, model.Queue{ID: "q1"}, env)
	out := FromQueue(res.Queue, env)
	// q1 stations in env: s1,s2,s4 -> line Duo + Pad Print 1 (Hand Labor not complete: Table lacks q1)
	if strings.Join(out.Stations, "|") != "line:Duo|Pad Print 1" {
		t.Fatalf("stations = %v", out.Stations)
	}
	if out.Ladder[1].At != "30m" || out.Ladder[2].At != "1h" || out.Repeat != "30m" || out.Calendar != "Hand Labor Breaks" {
		t.Fatalf("export = %+v", out)
	}
	y, err := Marshal(out)
	if err != nil || !strings.Contains(string(y), "manager-of:group:Warehouse") {
		t.Fatalf("yaml %v\n%s", err, y)
	}
	back, err := Parse(y)
	if err != nil || back.Name != "Ran out of erasers" {
		t.Fatalf("reparse %v", err)
	}
}

func TestSimulate(t *testing.T) {
	d, _ := Parse([]byte(erasers))
	res, _ := Build(d, model.Queue{}, env)
	steps := Simulate(res.Queue, env.Stations[0], env.Dir)
	if len(steps) != 4 { // 3 rungs + repeat
		t.Fatalf("steps = %+v", steps)
	}
	if steps[0].Reaches[0] != "Ana <ana@busseinc.com>" || steps[0].Light != "#2F80ED" {
		t.Fatalf("rung 1 = %+v", steps[0])
	}
	if steps[1].Reaches[0] != "Max <max@busseinc.com>" || steps[2].Light != "#2F80ED" || len(steps[2].Reaches) != 0 || steps[2].Note == "" {
		t.Fatalf("steps = %+v", steps)
	}
}
