// Package flowdoc is the text (YAML) form of a comms flow, so flows can be
// written, reviewed and imported programmatically (docs/COMMS.md §8). The
// admin ladder editor edits the same structure as JSON.
package flowdoc

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/flow"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

// Doc is one flow. Durations are Go-style strings: "0m", "30m", "1h30m".
type Doc struct {
	ID       string   `yaml:"id,omitempty" json:"id,omitempty"`
	Name     string   `yaml:"name" json:"name"`
	Color    string   `yaml:"color,omitempty" json:"color,omitempty"`
	Stations []string `yaml:"stations" json:"stations"` // station names, or "line:<Line name>", or "all"
	Message  string   `yaml:"message,omitempty" json:"message,omitempty"`
	Reasons  []string `yaml:"reasons,omitempty" json:"reasons,omitempty"`
	Require  struct {
		Reason bool `yaml:"reason" json:"reason"`
		Result bool `yaml:"result" json:"result"`
	} `yaml:"require" json:"require"`
	Results  []string `yaml:"results,omitempty" json:"results,omitempty"`
	Multiple bool     `yaml:"allow_multiple" json:"allowMultiple"`
	Cancel   bool     `yaml:"allow_cancel" json:"allowCancel"`
	Calendar string   `yaml:"calendar,omitempty" json:"calendar,omitempty"` // break calendar name; clocks pause in breaks/off-shift
	StopOn   string   `yaml:"stop_on,omitempty" json:"stopOn,omitempty"`    // accept | complete
	SkipBusy bool     `yaml:"skip_busy" json:"skipBusy"`
	Repeat   string   `yaml:"repeat,omitempty" json:"repeat,omitempty"`
	Ladder   []Rung   `yaml:"ladder" json:"ladder"`
}

type Rung struct {
	At       string   `yaml:"at" json:"at"`
	Label    string   `yaml:"label,omitempty" json:"label,omitempty"`
	Notify   []string `yaml:"notify" json:"notify"`
	Channels []string `yaml:"channels,omitempty" json:"channels,omitempty"`
	Andon    string   `yaml:"andon,omitempty" json:"andon,omitempty"` // station (default) | red | #rrggbb
}

// Env is what a doc is checked against.
type Env struct {
	Stations  []model.Station
	Lines     []model.Line
	Calendars []model.BreakCalendar
	Dir       flow.Directory
}

var knownChannels = []string{"screen", "email", "push", "sms", "call", "teams"}

func dur(d int) string {
	if d == 0 {
		return "0m"
	}
	s := (time.Duration(d) * time.Second).String() // e.g. 1h30m0s, 30m0s, 1h0m0s, 45s
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s") // 30m0s -> 30m
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m") // 1h0m -> 1h
	}
	return s
}

// FromQueue builds the doc for a queue (export).
func FromQueue(q model.Queue, env Env) Doc {
	d := Doc{ID: q.ID, Name: q.Name, Color: q.Color, Message: q.Message, Reasons: q.Reasons, Results: q.Results,
		Multiple: q.MultipleAllowed, Cancel: q.CancelAllowed, StopOn: q.StopOn, SkipBusy: q.SkipBusy}
	d.Require.Reason, d.Require.Result = q.ReasonRequired, q.ResultRequired
	if d.StopOn == "" {
		d.StopOn = "accept"
	}
	if q.Repeat > 0 {
		d.Repeat = dur(q.Repeat)
	}
	for _, c := range env.Calendars {
		if c.ID == q.CalendarID {
			d.Calendar = c.Name
		}
	}
	// stations: whole lines when every station of a line has it
	has := map[string]bool{}
	for _, st := range env.Stations {
		if slices.Contains(st.QueueIDs, q.ID) {
			has[st.ID] = true
		}
	}
	covered := map[string]bool{}
	for _, l := range env.Lines {
		if len(l.StationIDs) == 0 {
			continue
		}
		all := true
		for _, sid := range l.StationIDs {
			all = all && has[sid]
		}
		if all {
			d.Stations = append(d.Stations, "line:"+l.Name)
			for _, sid := range l.StationIDs {
				covered[sid] = true
			}
		}
	}
	for _, st := range env.Stations {
		if has[st.ID] && !covered[st.ID] {
			d.Stations = append(d.Stations, st.Name)
		}
	}
	for _, r := range flow.Ladder(q) {
		andon := r.Andon
		d.Ladder = append(d.Ladder, Rung{At: dur(r.At), Label: r.Label, Notify: r.Notify, Channels: r.Channels, Andon: andon})
	}
	return d
}

// Marshal renders YAML with a short header comment.
func Marshal(d Doc) ([]byte, error) {
	b, err := yaml.Marshal(d)
	if err != nil {
		return nil, err
	}
	head := "# Comms flow — edit and upload in Admin → Comms (or PUT /api/v1/admin/flows).\n" +
		"# notify targets: group:Name  group:Name/all  user:email  email:addr  dept:Name  role:Title  manager-of:<target>\n" +
		"# channels: screen email push sms call teams   andon: station (default) | red | \"#rrggbb\"\n"
	return append([]byte(head), b...), nil
}

// Parse reads YAML (or JSON, which is valid YAML).
func Parse(data []byte) (Doc, error) {
	var d Doc
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&d); err != nil {
		return d, fmt.Errorf("can't read the flow: %w", err)
	}
	return d, nil
}

// Result is a validated doc turned into storage form.
type Result struct {
	Queue      model.Queue
	StationIDs []string // stations that should show this comm's button
}

// Build validates d against env and converts it. base is the existing queue
// (zero for a new one); fields the doc doesn't cover are kept.
func Build(d Doc, base model.Queue, env Env) (Result, []string) {
	var probs []string
	add := func(f string, a ...any) { probs = append(probs, fmt.Sprintf(f, a...)) }

	q := base
	q.Name = strings.TrimSpace(d.Name)
	if q.Name == "" {
		add("name is required")
	}
	if d.Color != "" && !isHex(d.Color) {
		add("color %q must look like #2F80ED", d.Color)
	}
	q.Color, q.Message = d.Color, d.Message
	q.Reasons, q.Results = nonNil(d.Reasons), nonNil(d.Results)
	q.ReasonRequired, q.ResultRequired = d.Require.Reason, d.Require.Result
	if q.ResultRequired && len(q.Results) == 0 {
		// allowed: free-text results
	}
	q.MultipleAllowed, q.CancelAllowed, q.SkipBusy = d.Multiple, d.Cancel, d.SkipBusy
	switch d.StopOn {
	case "", "accept":
		q.StopOn = "accept"
	case "complete":
		q.StopOn = "complete"
	default:
		add("stop_on must be accept or complete, not %q", d.StopOn)
	}
	q.Repeat = 0
	if d.Repeat != "" {
		if v, err := time.ParseDuration(d.Repeat); err != nil || v < time.Minute {
			add("repeat %q must be a duration of at least 1m, like 30m", d.Repeat)
		} else {
			q.Repeat = int(v.Seconds())
		}
	}
	q.CalendarID = ""
	if d.Calendar != "" {
		for _, c := range env.Calendars {
			if strings.EqualFold(c.Name, d.Calendar) {
				q.CalendarID = c.ID
			}
		}
		if q.CalendarID == "" {
			add("calendar %q not found (have: %s)", d.Calendar, names(env.Calendars))
		}
	}

	// stations
	var sids []string
	for _, s := range d.Stations {
		s = strings.TrimSpace(s)
		switch {
		case strings.EqualFold(s, "all"):
			for _, st := range env.Stations {
				sids = append(sids, st.ID)
			}
		case strings.HasPrefix(strings.ToLower(s), "line:"):
			name := strings.TrimSpace(s[5:])
			found := false
			for _, l := range env.Lines {
				if strings.EqualFold(l.Name, name) {
					sids, found = append(sids, l.StationIDs...), true
				}
			}
			if !found {
				add("line %q not found", name)
			}
		default:
			found := false
			for _, st := range env.Stations {
				if strings.EqualFold(st.Name, s) || st.ID == s {
					sids, found = append(sids, st.ID), true
				}
			}
			if !found {
				add("station %q not found%s", s, suggest(s, stationNames(env.Stations)))
			}
		}
	}
	slices.Sort(sids)
	sids = slices.Compact(sids)
	if len(d.Stations) == 0 {
		add("stations: list at least one station, line:<name>, or all")
	}

	// ladder
	if len(d.Ladder) == 0 {
		add("ladder needs at least one rung")
	}
	q.Ladder = nil
	prev := -1
	for i, r := range d.Ladder {
		n := i + 1
		v, err := time.ParseDuration(strings.TrimSpace(r.At))
		if err != nil || v < 0 {
			add("rung %d: at %q must be a duration like 0m, 30m, 1h30m", n, r.At)
			continue
		}
		at := int(v.Seconds())
		if i == 0 && at != 0 {
			add("rung 1 must be at 0m (who hears about it first)")
		}
		if at <= prev {
			add("rung %d: at %s must be later than rung %d", n, r.At, n-1)
		}
		prev = at
		if len(r.Notify) == 0 {
			add("rung %d: notify is empty", n)
		}
		if _, p := env.Dir.Resolve(r.Notify); len(p) > 0 {
			for _, x := range p {
				add("rung %d: %s", n, x)
			}
		}
		chans := r.Channels
		if len(chans) == 0 {
			chans = []string{"screen", "email", "push"}
		}
		for _, c := range chans {
			if !slices.Contains(knownChannels, c) {
				add("rung %d: unknown channel %q (use %s)", n, c, strings.Join(knownChannels, ", "))
			}
		}
		andon := strings.TrimSpace(r.Andon)
		if andon == "station" {
			andon = ""
		}
		if andon != "" && andon != "red" && !isHex(andon) {
			add("rung %d: andon must be station, red or #rrggbb", n)
		}
		q.Ladder = append(q.Ladder, model.Rung{At: at, Label: strings.TrimSpace(r.Label), Notify: r.Notify, Channels: chans, Andon: andon})
	}
	return Result{Queue: q, StationIDs: sids}, probs
}

func isHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range strings.ToLower(s[1:]) {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

func nonNil(x []string) []string {
	if x == nil {
		return []string{}
	}
	return x
}

func names(cs []model.BreakCalendar) string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return strings.Join(out, ", ")
}

func stationNames(sts []model.Station) []string {
	var out []string
	for _, s := range sts {
		out = append(out, s.Name)
	}
	return out
}

// suggest returns ` — did you mean "X"?` for a near miss.
func suggest(s string, options []string) string {
	best, bestD := "", 4
	for _, o := range options {
		if d := lev(strings.ToLower(s), strings.ToLower(o)); d < bestD {
			best, bestD = o, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf(" — did you mean %q?", best)
}

func lev(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// Step is one line of a dry-run timeline.
type Step struct {
	At       string   `json:"at"`
	Label    string   `json:"label"`
	Reaches  []string `json:"reaches"` // new people this rung (names where known, else emails)
	Channels []string `json:"channels"`
	Light    string   `json:"light"` // color the responder light shows: station color, red or #hex
	Problems []string `json:"problems,omitempty"`
	Note     string   `json:"note,omitempty"`
}

// Simulate lays out the timeline for q raised at station st, without sending.
func Simulate(q model.Queue, st model.Station, d flow.Directory) []Step {
	var out []Step
	var reached []string
	nameOf := map[string]string{}
	for _, u := range d.Users {
		nameOf[strings.ToLower(u.Email)] = u.Name
	}
	for i, r := range flow.Ladder(q) {
		rc, probs := d.Resolve(r.Notify)
		var fresh []string
		for _, e := range rc.Emails {
			if !slices.Contains(reached, e) {
				reached = append(reached, e)
				who := e
				if n := nameOf[e]; n != "" {
					who = n + " <" + e + ">"
				}
				fresh = append(fresh, who)
			}
		}
		light := st.Color
		if light == "" {
			light = "#FFB400"
		}
		switch {
		case r.Andon == "red":
			light = "#FF0000"
		case isHex(r.Andon):
			light = strings.ToUpper(r.Andon)
		}
		s := Step{At: dur(r.At), Label: r.Label, Reaches: fresh, Channels: r.Channels, Light: strings.ToUpper(light), Problems: probs}
		if s.Label == "" {
			s.Label = fmt.Sprintf("Rung %d", i+1)
		}
		if len(fresh) == 0 && len(rc.Emails) > 0 {
			s.Note = "nobody new — reminds the people on this rung again"
		}
		if i == 0 {
			s.Note = strings.TrimSpace(s.Note + " stops climbing once someone accepts")
			if q.StopOn == "complete" {
				s.Note = "keeps climbing until the request is closed"
			}
		}
		out = append(out, s)
	}
	if q.Repeat > 0 && len(out) > 0 {
		out = append(out, Step{At: "+" + dur(q.Repeat), Label: "Repeat", Note: "re-pings everyone reached, every " + dur(q.Repeat) + ", until closed"})
	}
	return out
}
