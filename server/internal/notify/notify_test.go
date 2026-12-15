package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/mail"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
)

func sample() Notice {
	return Notice{
		Ticket: model.Ticket{
			ID: "t1", Status: ticket.Waiting, Reason: `seal <bad> & "quote"`, Note: "line\ntwo",
			CreatedAt: time.Date(2026, 12, 15, 15, 4, 0, 0, time.UTC),
		},
		Queue:     model.Queue{ID: "q1", Name: "Parts", Notify: map[string][]string{"0": {" parts@example.test ", "PARTS@example.test", ""}, "1": {"leads@example.test"}, "2": {"boss\r\n@example.test"}}},
		Station:   model.Station{Name: "Pack\nline"},
		Level:     0,
		PublicURL: "https://floor.example.test/",
	}
}

func TestRenderSkipsEmptyAndUnsafeRecipients(t *testing.T) {
	n := sample()
	n.Level = 2
	if _, ok := Render(n); ok {
		t.Fatal("newline address should not send")
	}
	n.Level = 3
	if _, ok := Render(n); ok {
		t.Fatal("missing level should not send")
	}
}

func TestRenderLevelZeroDedupesAndEscapes(t *testing.T) {
	msg, ok := Render(sample())
	if !ok {
		t.Fatal("expected a message")
	}
	if len(msg.To) != 1 || msg.To[0] != "parts@example.test" {
		t.Fatalf("to = %#v", msg.To)
	}
	if msg.Subject != "[New request] Parts — Pack line" {
		t.Fatalf("subject = %q", msg.Subject)
	}
	if strings.Contains(msg.Subject, "\n") {
		t.Fatal("subject kept a newline")
	}
	for _, want := range []string{"Queue:   Parts", "Station: Pack\nline", "seal <bad>", "https://floor.example.test/board?queue=q1", "Dec 15 15:04 UTC"} {
		if !strings.Contains(msg.Text, want) {
			t.Errorf("text missing %q\n%s", want, msg.Text)
		}
	}
	if strings.Contains(msg.HTML, "<bad>") || !strings.Contains(msg.HTML, "seal &lt;bad&gt;") {
		t.Fatalf("html did not escape the reason:\n%s", msg.HTML)
	}
	if !strings.Contains(msg.HTML, `href="https://floor.example.test/board?queue=q1"`) {
		t.Fatalf("html link:\n%s", msg.HTML)
	}
	if !strings.Contains(msg.HTML, "#0c3344") || !strings.Contains(msg.HTML, "#0aa3b8") {
		t.Fatal("html missing house colors")
	}
}

func TestRenderLevelsAndNoLink(t *testing.T) {
	n := sample()
	n.PublicURL = ""
	n.Level = 1
	msg, ok := Render(n)
	if !ok || msg.Subject != "[OVERDUE] Parts — Pack line" || strings.Contains(msg.Text, "board?queue") {
		t.Fatalf("overdue %#v", msg)
	}
	n.Level = 2
	n.Queue.Notify["2"] = []string{"boss@example.test"}
	msg, ok = Render(n)
	if !ok || !strings.HasPrefix(msg.Subject, "[ESCALATED]") {
		t.Fatalf("escalated %#v", msg)
	}
	n.Level = 4
	n.Queue.Notify["4"] = []string{"boss@example.test"}
	msg, ok = Render(n)
	if !ok || !strings.HasPrefix(msg.Subject, "[Level 4]") {
		t.Fatalf("level %#v", msg)
	}
}

func TestDeliverRetriesThenSucceeds(t *testing.T) {
	var calls int
	var slept []time.Duration
	err := Deliver(context.Background(), func(context.Context, mail.Message) error {
		calls++
		if calls < 3 {
			return errors.New("temporary")
		}
		return nil
	}, mail.Message{To: []string{"a@example.test"}}, 3, func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		return nil
	})
	if err != nil || calls != 3 {
		t.Fatalf("err %v calls %d", err, calls)
	}
	if len(slept) != 2 || slept[0] != 200*time.Millisecond || slept[1] != 800*time.Millisecond {
		t.Fatalf("backoff %v", slept)
	}
}

func TestDeliverStopsOnBadHeaderAndOnCancel(t *testing.T) {
	calls := 0
	err := Deliver(context.Background(), func(context.Context, mail.Message) error {
		calls++
		return mail.ErrBadHeader
	}, mail.Message{}, 3, func(context.Context, time.Duration) error { t.Fatal("slept"); return nil })
	if calls != 1 || !errors.Is(err, mail.ErrBadHeader) {
		t.Fatalf("calls %d err %v", calls, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = Deliver(ctx, func(context.Context, mail.Message) error { return errors.New("down") }, mail.Message{}, 3, nil)
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "after 1 attempts") {
		t.Fatalf("err %v", err)
	}
}

func TestDeliverGivesUp(t *testing.T) {
	err := Deliver(context.Background(), func(context.Context, mail.Message) error {
		return errors.New("down")
	}, mail.Message{}, 2, func(context.Context, time.Duration) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "after 2 attempts") || !strings.Contains(err.Error(), "down") {
		t.Fatalf("err %v", err)
	}
}
