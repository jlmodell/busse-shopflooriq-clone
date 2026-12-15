package store

import (
	"context"
	"errors"
	"testing"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

func TestMemoryFind(t *testing.T) {
	ctx := context.Background()
	s := NewMemory()
	_ = s.Tickets.Put(ctx, model.Ticket{ID: "a", QueueID: "q1", Status: "waiting"})
	_ = s.Tickets.Put(ctx, model.Ticket{ID: "b", QueueID: "q1", Status: "completed"})
	_ = s.Tickets.Put(ctx, model.Ticket{ID: "c", QueueID: "q2", Status: "started"})

	open, _ := s.Tickets.Find(ctx, Filter{"status": OpenStatuses})
	if len(open) != 2 {
		t.Fatalf("open = %d, want 2", len(open))
	}
	q1open, _ := s.Tickets.Find(ctx, Filter{"status": OpenStatuses, "queueId": {"q1"}})
	if len(q1open) != 1 || q1open[0].ID != "a" {
		t.Fatalf("q1 open = %+v", q1open)
	}
	if _, err := s.Tickets.Get(ctx, "zzz"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing get err = %v", err)
	}
}

func TestMemoryArrayContains(t *testing.T) {
	ctx := context.Background()
	s := NewMemory()
	_ = s.Andons.Put(ctx, model.Andon{ID: "a1", QueueIDs: []string{"q1", "q2"}})
	got, _ := s.Andons.Find(ctx, Filter{"queueIds": {"q2"}})
	if len(got) != 1 {
		t.Fatalf("array contains failed: %v", got)
	}
}
