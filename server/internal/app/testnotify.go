package app

import (
	"context"
	"fmt"
	"html"
	"strings"
	"sync"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/hub"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/mail"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

// Test notifications: an admin sends a test to one person over the channels
// a ladder can use, and sees what happened on each.

type TestNotify struct {
	UserID   string   `json:"userId"`
	Channels []string `json:"channels"` // email | desktop | screen
	Message  string   `json:"message"`
}

type ChannelResult struct {
	Channel string `json:"channel"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail"`
}

type testAlerts struct {
	mu sync.Mutex
	m  map[string][]Alert // email -> pending test pop-ups
}

var pendingTests = testAlerts{m: map[string][]Alert{}}

// takeTestAlerts returns (and keeps for 2 minutes) test pop-ups for email.
func (a *App) testAlertsFor(email string) []Alert {
	pendingTests.mu.Lock()
	defer pendingTests.mu.Unlock()
	keep := pendingTests.m[email][:0]
	for _, x := range pendingTests.m[email] {
		if a.now().Sub(x.Since) < 2*time.Minute {
			keep = append(keep, x)
		}
	}
	pendingTests.m[email] = keep
	return append([]Alert(nil), keep...)
}

func (a *App) SendTestNotification(ctx context.Context, p Principal, in TestNotify) ([]ChannelResult, error) {
	if p.User == nil || !p.Has(model.RoleAdmin) {
		return nil, ErrForbidden
	}
	u, err := a.Store.Users.Get(ctx, in.UserID)
	if err != nil {
		return nil, err
	}
	to := strings.ToLower(u.Email)
	msg := strings.TrimSpace(in.Message)
	if msg == "" {
		msg = "This is a test from " + p.User.Name + ". No action needed."
	}
	now := a.now()
	var out []ChannelResult
	for _, ch := range in.Channels {
		switch ch {
		case "email":
			body := msg + "\n\nIf you got this, email alerts reach you."
			err := a.Mail.Send(ctx, mail.Message{To: []string{to}, Subject: "[Test] Shop Floor alert", Text: body,
				HTML: "<p>" + html.EscapeString(msg) + "</p><p>If you got this, email alerts reach you.</p>"})
			r := ChannelResult{Channel: "email", OK: err == nil, Detail: "Sent to " + to + "."}
			if err != nil {
				r.Detail = "Email failed: " + err.Error()
			}
			out = append(out, r)
		case "desktop":
			n, last := a.desktopSessions(ctx, u.ID)
			pendingTests.mu.Lock()
			pendingTests.m[to] = append(pendingTests.m[to], Alert{Kind: "test",
				StatusItem: StatusItem{TicketID: "test:" + model.NewID(), Station: "Test notification", Queue: "from " + p.User.Name, Since: now},
				Reason:     msg, ActURL: a.boardURL()})
			pendingTests.mu.Unlock()
			r := ChannelResult{Channel: "desktop", OK: n > 0}
			if n > 0 {
				r.Detail = fmt.Sprintf("Queued. It pops up within ~5 seconds if their tray app is running (signed in for alerts on %d PC%s, latest %s).", n, plural(n), last.In(a.loc()).Format("Jan 2"))
			} else {
				r.Detail = "Queued, but " + u.Name + " hasn't signed in for alerts in the desktop app on any PC, so nothing will pop up."
			}
			out = append(out, r)
		case "screen":
			a.Hub.Publish(hub.Event{Type: "notify.test", Data: map[string]any{"userId": u.ID, "from": p.User.Name, "message": msg, "at": now}})
			out = append(out, ChannelResult{Channel: "screen", OK: true, Detail: "Shown as a banner on any responder board " + u.Name + " has open right now."})
		default:
			out = append(out, ChannelResult{Channel: ch, OK: false, Detail: "Not connected yet (texts and calls come later)."})
		}
	}
	return out, nil
}

func (a *App) desktopSessions(ctx context.Context, userID string) (int, time.Time) {
	ss, _ := a.Store.Sessions.Find(ctx, nil)
	n, last := 0, time.Time{}
	for _, s := range ss {
		if s.UserID == userID && strings.HasPrefix(s.UserAgent, "desktop") && s.ExpiresAt.After(a.now()) {
			n++
			if s.CreatedAt.After(last) {
				last = s.CreatedAt
			}
		}
	}
	return n, last
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
