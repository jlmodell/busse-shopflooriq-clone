// Package notify renders floor-alert email (plain text and HTML) and retries
// the send. It does not talk to SMTP itself. There is no phone or web push.
package notify

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/mail"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

// Attempts is how many times Deliver tries the sender before giving up.
const Attempts = 3

// Notice is one floor alert. At is unused; the opened time is the ticket's.
type Notice struct {
	Ticket    model.Ticket
	Queue     model.Queue
	Station   model.Station
	Level     int
	PublicURL string
}

// Render builds the message for this level's hunt-group list. ok is false
// when that level has no usable addresses, and nothing should be logged.
func Render(n Notice) (mail.Message, bool) {
	to := recipients(n.Queue.Notify[fmt.Sprint(n.Level)])
	if len(to) == 0 {
		return mail.Message{}, false
	}
	word := levelWord(n.Level)
	queue, station := oneLine(n.Queue.Name), oneLine(n.Station.Name)
	link := boardLink(n.PublicURL, n.Queue.ID)
	opened := n.Ticket.CreatedAt.UTC().Format("Jan 2 15:04 UTC")
	text := fmt.Sprintf("[%s] %s — %s\n\nQueue:   %s\nStation: %s\nReason:  %s\nNote:    %s\nStatus:  %s\nOpened:  %s",
		word, queue, station, n.Queue.Name, n.Station.Name, n.Ticket.Reason, n.Ticket.Note, n.Ticket.Status, opened)
	if link != "" {
		text += "\n\n" + link
	}
	html := renderHTML(view{
		Word: word, Queue: queue, Station: station,
		Reason: n.Ticket.Reason, Note: n.Ticket.Note,
		Status: string(n.Ticket.Status), Opened: opened, Link: link,
	})
	return mail.Message{
		To:      to,
		Subject: fmt.Sprintf("[%s] %s — %s", word, queue, station),
		Text:    text,
		HTML:    html,
	}, true
}

// Deliver sends msg, retrying transient failures. sleep waits between tries;
// nil uses a real timer. A header-newline error is not retried.
func Deliver(ctx context.Context, send func(context.Context, mail.Message) error, msg mail.Message, attempts int, sleep func(context.Context, time.Duration) error) error {
	if attempts < 1 {
		attempts = Attempts
	}
	if sleep == nil {
		sleep = wait
	}
	var err error
	for i := 1; i <= attempts; i++ {
		if i > 1 {
			if serr := sleep(ctx, backoff(i)); serr != nil {
				return fmt.Errorf("after %d attempts: %w", i-1, errors.Join(err, serr))
			}
		}
		err = send(ctx, msg)
		if err == nil {
			return nil
		}
		if errors.Is(err, mail.ErrBadHeader) {
			return fmt.Errorf("after %d attempts: %w", i, err)
		}
		if ctx.Err() != nil {
			return fmt.Errorf("after %d attempts: %w", i, errors.Join(err, ctx.Err()))
		}
	}
	return fmt.Errorf("after %d attempts: %w", attempts, err)
}

func backoff(attempt int) time.Duration {
	d := 200 * time.Millisecond
	for n := 2; n < attempt; n++ {
		d *= 4
	}
	return d
}

func wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func recipients(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, raw := range in {
		addr := strings.TrimSpace(raw)
		if addr == "" || strings.ContainsAny(addr, "\r\n") || seen[strings.ToLower(addr)] {
			continue
		}
		seen[strings.ToLower(addr)] = true
		out = append(out, addr)
	}
	return out
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.Join(strings.Fields(s), " ")
}

func levelWord(level int) string {
	switch level {
	case 0:
		return "New request"
	case 1:
		return "OVERDUE"
	case 2:
		return "ESCALATED"
	default:
		return fmt.Sprintf("Level %d", level)
	}
}

func boardLink(publicURL, queueID string) string {
	base := strings.TrimRight(strings.TrimSpace(publicURL), "/")
	if base == "" || strings.ContainsAny(base, "\r\n") {
		return ""
	}
	return base + "/board?queue=" + queueID
}

type view struct {
	Word, Queue, Station, Reason, Note, Status, Opened, Link string
}

var page = template.Must(template.New("notice").Parse(`<!DOCTYPE html>
<html lang="en"><body style="margin:0;background:#f4f0e6;color:#14242c;font-family:Arial,sans-serif;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f4f0e6;padding:24px 0;">
<tr><td align="center">
<table role="presentation" width="560" cellpadding="0" cellspacing="0" style="background:#fffcf7;border:1px solid #d4cec0;border-radius:16px;padding:28px;">
<tr><td style="font-size:12px;letter-spacing:0.14em;text-transform:uppercase;color:#5b6c74;">Busse Hospital Disposables</td></tr>
<tr><td style="font-family:Georgia,serif;font-size:28px;color:#0c3344;padding:8px 0 16px;">{{.Word}}</td></tr>
<tr><td style="font-size:16px;line-height:1.5;">
<p style="margin:0 0 8px;"><strong>Queue</strong> {{.Queue}}</p>
<p style="margin:0 0 8px;"><strong>Station</strong> {{.Station}}</p>
<p style="margin:0 0 8px;"><strong>Reason</strong> {{.Reason}}</p>
<p style="margin:0 0 8px;"><strong>Note</strong> {{.Note}}</p>
<p style="margin:0 0 8px;"><strong>Status</strong> {{.Status}}</p>
<p style="margin:0 0 16px;"><strong>Opened</strong> {{.Opened}}</p>
{{if .Link}}<a href="{{.Link}}" style="display:inline-block;background:#0aa3b8;color:#04242b;text-decoration:none;font-weight:700;border-radius:999px;padding:12px 20px;">Open the board</a>{{end}}
</td></tr>
</table>
</td></tr></table>
</body></html>`))

func renderHTML(v view) string {
	var b strings.Builder
	if err := page.Execute(&b, v); err != nil {
		return ""
	}
	return b.String()
}
