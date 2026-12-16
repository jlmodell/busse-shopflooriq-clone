// Package activity posts a running log of requests (raised, accepted,
// escalated, completed…) to a Discord channel webhook, one embed per event,
// colored with the requesting station's color. Posting is asynchronous and
// never blocks the floor; failures are logged and retried once.
package activity

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Field struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type Entry struct {
	Title       string
	Description string
	Color       string // "#rrggbb"
	URL         string
	Fields      []Field
	At          time.Time
}

// Poster sends entries to whatever URL URLFunc returns at send time (so the
// admin can change it without a restart). Empty URL = off.
type Poster struct {
	URLFunc func() string
	HTTP    *http.Client
	ch      chan Entry
}

func New(urlFunc func() string) *Poster {
	p := &Poster{URLFunc: urlFunc, HTTP: &http.Client{Timeout: 10 * time.Second}, ch: make(chan Entry, 500)}
	go p.loop()
	return p
}

// Post queues an entry; drops it (with a log line) if the queue is full.
func (p *Poster) Post(e Entry) {
	if p == nil || p.URLFunc == nil || p.URLFunc() == "" {
		return
	}
	select {
	case p.ch <- e:
	default:
		slog.Warn("activity log queue full; dropped", "title", e.Title)
	}
}

func (p *Poster) loop() {
	for e := range p.ch {
		url := p.URLFunc()
		if url == "" {
			continue
		}
		for try := 0; try < 2; try++ {
			wait, err := p.send(url, e)
			if err == nil {
				break
			}
			slog.Warn("activity log post failed", "err", err, "try", try+1)
			time.Sleep(max(wait, 2*time.Second))
		}
		time.Sleep(400 * time.Millisecond) // stay well under Discord's webhook rate limit
	}
}

// Payload builds the Discord webhook body.
func Payload(e Entry) map[string]any {
	emb := map[string]any{"title": trunc(e.Title, 250), "timestamp": e.At.UTC().Format(time.RFC3339)}
	if e.Description != "" {
		emb["description"] = trunc(e.Description, 2000)
	}
	if c, ok := hexInt(e.Color); ok {
		emb["color"] = c
	}
	if e.URL != "" {
		emb["url"] = e.URL
	}
	if len(e.Fields) > 0 {
		emb["fields"] = e.Fields
	}
	return map[string]any{"username": "Shop Floor", "embeds": []any{emb}, "allowed_mentions": map[string]any{"parse": []string{}}}
}

func (p *Poster) send(url string, e Entry) (time.Duration, error) {
	body, _ := json.Marshal(Payload(e))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		s, _ := strconv.ParseFloat(resp.Header.Get("Retry-After"), 64)
		return time.Duration(s * float64(time.Second)), fmt.Errorf("rate limited")
	}
	if resp.StatusCode >= 300 {
		return 0, fmt.Errorf("discord status %d", resp.StatusCode)
	}
	return 0, nil
}

func hexInt(s string) (int, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 16, 32)
	return int(n), err == nil
}

func trunc(s string, n int) string {
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// SendNow posts immediately (startup/shutdown notices). Returns the error.
func (p *Poster) SendNow(e Entry) error {
	if p == nil || p.URLFunc == nil || p.URLFunc() == "" {
		return nil
	}
	_, err := p.send(p.URLFunc(), e)
	return err
}
