package escalation

import (
	"testing"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
)

var t0 = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

var q = model.Queue{ID: "parts", WaitingWarnAfter: 300, AssignedWarnAfter: 900, AutoEscalateAfter: 1800}

func TestLevel(t *testing.T) {
	tests := []struct {
		name string
		tk   model.Ticket
		at   time.Duration
		want int
	}{
		{"fresh waiting", model.Ticket{Status: ticket.Waiting, CreatedAt: t0}, 4 * time.Minute, 0},
		{"waiting past warn", model.Ticket{Status: ticket.Waiting, CreatedAt: t0}, 5 * time.Minute, 1},
		{"accepted in time", model.Ticket{Status: ticket.Accepted, CreatedAt: t0, AcceptedAt: t0.Add(4 * time.Minute)}, 10 * time.Minute, 0},
		{"accepted too long", model.Ticket{Status: ticket.Started, CreatedAt: t0, AcceptedAt: t0.Add(time.Minute)}, 16 * time.Minute, 1},
		{"auto escalate", model.Ticket{Status: ticket.Started, CreatedAt: t0, AcceptedAt: t0}, 30 * time.Minute, 2},
		{"closed never escalates", model.Ticket{Status: ticket.Completed, CreatedAt: t0}, 5 * time.Hour, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Level(tc.tk, q, t0.Add(tc.at)); got != tc.want {
				t.Fatalf("level = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestZeroDisables(t *testing.T) {
	tk := model.Ticket{Status: ticket.Waiting, CreatedAt: t0}
	if got := Level(tk, model.Queue{}, t0.Add(48*time.Hour)); got != 0 {
		t.Fatalf("level = %d, want 0 with no thresholds", got)
	}
}

func TestEvaluateOnlyRaises(t *testing.T) {
	open := []model.Ticket{
		{ID: "a", QueueID: "parts", Status: ticket.Waiting, CreatedAt: t0},           // -> 1
		{ID: "b", QueueID: "parts", Status: ticket.Waiting, CreatedAt: t0, Level: 1}, // stays 1
		{ID: "c", QueueID: "nope", Status: ticket.Waiting, CreatedAt: t0},            // unknown queue
	}
	got := Evaluate(open, map[string]model.Queue{"parts": q}, t0.Add(6*time.Minute))
	if len(got) != 1 || got[0].Ticket.ID != "a" || got[0].Ticket.Level != 1 || got[0].From != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestAndonState(t *testing.T) {
	a := model.Andon{StationIDs: []string{"cnv1"}, QueueIDs: []string{"maint"}}
	if s := AndonState(a, nil); s != model.AndonGreen {
		t.Fatalf("empty = %s", s)
	}
	open := []model.Ticket{{StationID: "cnv1", QueueID: "parts", Status: ticket.Waiting}}
	if s := AndonState(a, open); s != model.AndonYellow {
		t.Fatalf("station ticket = %s", s)
	}
	open = append(open, model.Ticket{StationID: "pad1", QueueID: "maint", Status: ticket.Waiting, Level: 1})
	if s := AndonState(a, open); s != model.AndonRed {
		t.Fatalf("overdue queue ticket = %s", s)
	}
	other := []model.Ticket{{StationID: "pad1", QueueID: "qc", Status: ticket.Waiting, Level: 2}}
	if s := AndonState(a, other); s != model.AndonGreen {
		t.Fatalf("unrelated = %s", s)
	}
}

func TestLevelWithPausedClock(t *testing.T) {
	// A clock that counts nothing (e.g. everything is break time) never escalates.
	none := func(_, _ time.Time) time.Duration { return 0 }
	tk := model.Ticket{Status: ticket.Waiting, CreatedAt: t0}
	if got := LevelWith(tk, q, t0.Add(10*time.Hour), none); got != 0 {
		t.Fatalf("level = %d, want 0 when no working time passed", got)
	}
}
