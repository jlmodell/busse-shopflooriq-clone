// Package mail sends email through an SMTP relay (SMTP2GO in production).
package mail

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

type Message struct {
	To      []string
	Subject string
	Text    string
}

type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// SMTP sends via STARTTLS + PLAIN auth (SMTP2GO supports ports 587/2525).
type SMTP struct {
	Host, Port, User, Pass, From string
}

func (s SMTP) Send(_ context.Context, m Message) error {
	if len(m.To) == 0 {
		return nil
	}
	for _, v := range append([]string{m.Subject, s.From}, m.To...) {
		if strings.ContainsAny(v, "\r\n") {
			return fmt.Errorf("mail: header contains newline")
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
		s.From, strings.Join(m.To, ", "), m.Subject, time.Now().Format(time.RFC1123Z), strings.ReplaceAll(m.Text, "\n", "\r\n"))
	var auth smtp.Auth
	if s.User != "" {
		auth = smtp.PlainAuth("", s.User, s.Pass, s.Host)
	}
	return smtp.SendMail(net.JoinHostPort(s.Host, s.Port), auth, s.From, m.To, []byte(b.String()))
}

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
