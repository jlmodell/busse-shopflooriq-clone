// Package escalation decides, with no I/O, how overdue each open ticket is and
// what color each andon should show. The scheduler calls these every tick.
//
// Levels:
//
//	0  on time
//	1  warning  — waiting longer than WaitingWarnAfter, or accepted/started
//	              longer than AssignedWarnAfter
//	2  escalated — open longer than AutoEscalateAfter (from creation)
//
// A zero duration disables that step. Elapsed time comes from an Elapsed
// func so callers can count only working time (see internal/workcal).
package escalation

import (
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
)

func secs(n int) time.Duration { return time.Duration(n) * time.Second }

// Elapsed measures time between two instants (wall or working time).
type Elapsed func(from, to time.Time) time.Duration

// Wall is plain wall-clock time.
func Wall(from, to time.Time) time.Duration { return to.Sub(from) }

// Level returns the escalation level t should be at, at time now (wall time).
func Level(t model.Ticket, q model.Queue, now time.Time) int { return LevelWith(t, q, now, Wall) }

// LevelWith is Level with a custom elapsed-time measure.
func LevelWith(t model.Ticket, q model.Queue, now time.Time, el Elapsed) int {
	if !t.Open() {
		return 0
	}
	if q.AutoEscalateAfter > 0 && el(t.CreatedAt, now) >= secs(q.AutoEscalateAfter) {
		return 2
	}
	switch t.Status {
	case ticket.Waiting:
		if q.WaitingWarnAfter > 0 && el(t.CreatedAt, now) >= secs(q.WaitingWarnAfter) {
			return 1
		}
	case ticket.Accepted, ticket.Started:
		since := t.AcceptedAt
		if since.IsZero() {
			since = t.UpdatedAt
		}
		if q.AssignedWarnAfter > 0 && el(since, now) >= secs(q.AssignedWarnAfter) {
			return 1
		}
	}
	return 0
}

// Raise is a level increase the caller must act on (notify, persist).
type Raise struct {
	Ticket model.Ticket // already updated with the new Level
	From   int
}

// Evaluate returns tickets whose level went up. Levels never go down here;
// a transfer resets them in ticket.Apply.
func Evaluate(open []model.Ticket, queues map[string]model.Queue, now time.Time) []Raise {
	return EvaluateWith(open, queues, now, func(model.Queue) Elapsed { return Wall })
}

// EvaluateWith picks an elapsed-time measure per queue (its calendar).
func EvaluateWith(open []model.Ticket, queues map[string]model.Queue, now time.Time, clock func(model.Queue) Elapsed) []Raise {
	var out []Raise
	for _, t := range open {
		q, ok := queues[t.QueueID]
		if !ok {
			continue
		}
		if l := LevelWith(t, q, now, clock(q)); l > t.Level {
			from := t.Level
			t.Level = l
			out = append(out, Raise{Ticket: t, From: from})
		}
	}
	return out
}

// AndonState: green when nothing relevant is open, yellow when tickets are open
// but none is overdue, red when any is at level >= 1.
func AndonState(a model.Andon, open []model.Ticket) string {
	inSet := func(xs []string, v string) bool {
		for _, x := range xs {
			if x == v {
				return true
			}
		}
		return false
	}
	state := model.AndonGreen
	for _, t := range open {
		if !t.Open() || !(inSet(a.StationIDs, t.StationID) || inSet(a.QueueIDs, t.QueueID)) {
			continue
		}
		if t.Level >= 1 {
			return model.AndonRed
		}
		state = model.AndonYellow
	}
	return state
}
