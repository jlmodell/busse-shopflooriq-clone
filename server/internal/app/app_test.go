package app

import (
	"context"
	"errors"
	"strings"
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

type flakyMail struct {
	mu   sync.Mutex
	down bool
	sent []mail.Message
}

func (f *flakyMail) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return errors.New("dial tcp: no route to host")
	}
	f.sent = append(f.sent, m)
	return nil
}

func TestOutboxDeliversAfterOutage(t *testing.T) {
	ctx := context.Background()
	ny, _ := time.LoadLocation("America/New_York")
	ck := &clock{t: time.Date(2026, 12, 15, 10, 0, 0, 0, ny)}
	st := store.NewMemory()
	_ = st.Queues.Put(ctx, model.Queue{ID: "parts", Name: "Parts", Notify: map[string][]string{"0": {"pp@busseinc.com"}}})
	_ = st.Stations.Put(ctx, model.Station{ID: "cnv1", Name: "CNV1"})
	m := &flakyMail{down: true}
	a := &App{Cfg: Config{Loc: ny}, Store: st, Mail: m, Hub: hub.New(), Now: ck.Now,
		deliverSleep: func(context.Context, time.Duration) error { return nil }}

	tk, err := a.CreateTicket(ctx, Principal{StationID: "cnv1"}, NewTicket{StationID: "cnv1", QueueID: "parts"})
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { xs, _ := st.Outbox.Find(ctx, nil); return len(xs) == 1 })

	// Still down: retry fails, stays queued.
	ck.Set(ck.Now().Add(2 * time.Minute))
	if n, _ := a.FlushOutbox(ctx); n != 0 {
		t.Fatalf("sent %d while down", n)
	}
	// Internet back an hour later: delivered, marked delayed.
	m.mu.Lock()
	m.down = false
	m.mu.Unlock()
	ck.Set(ck.Now().Add(time.Hour))
	if n, _ := a.FlushOutbox(ctx); n != 1 {
		t.Fatalf("sent %d after recovery", n)
	}
	got := m.sent[0]
	if !strings.HasPrefix(got.Subject, "[Delayed — raised Dec 15 10:00 AM]") || !strings.Contains(got.Text, "delayed by a network outage") {
		t.Fatalf("delayed message = %q / %q", got.Subject, got.Text)
	}
	xs, _ := st.Outbox.Find(ctx, store.Filter{"sent": {false}})
	if len(xs) != 0 {
		t.Fatalf("still pending: %d", len(xs))
	}
	_ = tk
}

func TestBreakGlassCode(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemory()
	_ = st.Users.Put(ctx, model.User{ID: "u1", Email: "op@busseinc.com", Active: true})
	m := &flakyMail{down: true}
	ck := &clock{t: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)}
	a := &App{Cfg: Config{EmailDomain: "busseinc.com", SessionTTL: time.Hour}, Store: st, Mail: m, Hub: hub.New(), Now: ck.Now}

	if err := a.RequestCode(ctx, "op@busseinc.com"); !errors.Is(err, ErrMailDown) {
		t.Fatalf("mail down err = %v", err)
	}
	code, _, err := a.IssueCode(ctx, "u1")
	if err != nil || len(code) != 6 {
		t.Fatalf("issue %q %v", code, err)
	}
	if _, u, err := a.VerifyCode(ctx, "op@busseinc.com", code, "test"); err != nil || u.ID != "u1" {
		t.Fatalf("verify issued code: %v", err)
	}
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met")
}
