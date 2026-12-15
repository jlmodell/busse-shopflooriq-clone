// Package mail sends email through an SMTP relay (SMTP2GO in production).
package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

// ErrBadHeader is a permanent failure: a header field contains a newline.
var ErrBadHeader = errors.New("mail: header contains newline")

type Message struct {
	To      []string
	Subject string
	Text    string
	HTML    string // optional. When set, the message is multipart/alternative.
}

type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// SMTP sends via STARTTLS + PLAIN auth (SMTP2GO supports ports 587/2525).
type SMTP struct {
	Host, Port, User, Pass, From string
}

func (s SMTP) Send(_ context.Context, m Message) error {
	body, err := Format(s.From, m, time.Now())
	if err != nil || len(m.To) == 0 {
		return err
	}
	var auth smtp.Auth
	if s.User != "" {
		auth = smtp.PlainAuth("", s.User, s.Pass, s.Host)
	}
	return smtp.SendMail(net.JoinHostPort(s.Host, s.Port), auth, s.From, m.To, body)
}

// Format builds the RFC 5322 message. now is the Date header. HTML, when set,
// is a second part; a message with no HTML stays text/plain (login codes).
func Format(from string, m Message, now time.Time) ([]byte, error) {
	if len(m.To) == 0 {
		return nil, nil
	}
	for _, v := range append([]string{m.Subject, from}, m.To...) {
		if strings.ContainsAny(v, "\r\n") {
			return nil, ErrBadHeader
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\n",
		from, strings.Join(m.To, ", "), m.Subject, now.Format(time.RFC1123Z))
	if m.HTML == "" {
		fmt.Fprintf(&b, "Content-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", crlf(m.Text))
		return []byte(b.String()), nil
	}
	const boundary = "sfiq-alt"
	fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", boundary)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", boundary, crlf(m.Text))
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n%s\r\n", boundary, crlf(m.HTML))
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return []byte(b.String()), nil
}

func crlf(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }

// Log prints messages instead of sending (dev mode, no SMTP configured).
type Log struct{}

func (Log) Send(_ context.Context, m Message) error {
	slog.Info("mail (not sent: SMTP not configured)", "to", m.To, "subject", m.Subject, "text", m.Text)
	return nil
}

// Capture records messages (tests). Safe for concurrent use.
type Capture struct {
	mu   sync.Mutex
	sent []Message
}

func (c *Capture) Send(_ context.Context, m Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = append(c.sent, m)
	return nil
}

// Sent returns a copy of the messages so far.
func (c *Capture) Sent() []Message {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Message(nil), c.sent...)
}
