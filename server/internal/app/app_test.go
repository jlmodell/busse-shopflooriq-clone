package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/hub"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/mail"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/store"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

func TestEscalationPausesForLunch(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	ctx := context.Background()
	ck := &clock{t: time.Date(2026, 12, 15, 11, 40, 0, 0, ny)} // Tuesday 11:40
	st := store.NewMemory()
	_ = st.Shifts.Put(ctx, model.Shift{ID: "s1", Name: "First", Days: []int{1, 2, 3, 4, 5, 6}, Start: "06:30", Minutes: 570})
	_ = st.Calendars.Put(ctx, model.BreakCalendar{ID: "c1", Days: []int{1, 2, 3, 4, 5, 6}, Breaks: []model.Break{{Name: "Lunch", Start: "11:45", End: "12:15"}}})
	_ = st.Queues.Put(ctx, model.Queue{ID: "parts", Name: "Parts", WaitingWarnAfter: 600, CalendarID: "c1"})
	_ = st.Stations.Put(ctx, model.Station{ID: "cnv1", Name: "CNV1"})
	a := &App{Cfg: Config{Loc: ny}, Store: st, Mail: &mail.Capture{}, Hub: hub.New(), Now: ck.Now}

	tk, err := a.CreateTicket(ctx, Principal{StationID: "cnv1"}, NewTicket{StationID: "cnv1", QueueID: "parts"})
	if err != nil {
		t.Fatal(err)
	}
	level := func(at time.Time) int {
		ck.Set(at)
		if err := a.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		got, _ := a.Store.Tickets.Get(ctx, tk.ID)
		return got.Level
	}
	// 11:40 -> 12:20 is 40 wall minutes but only 10 working (5 before lunch + 5 after): exactly the 10 min threshold.
	if l := level(time.Date(2026, 12, 15, 12, 10, 0, 0, ny)); l != 0 {
		t.Fatalf("12:10 (5 working min): level %d, want 0", l)
	}
	if l := level(time.Date(2026, 12, 15, 12, 20, 0, 0, ny)); l != 1 {
		t.Fatalf("12:20 (10 working min): level %d, want 1", l)
	}
}
