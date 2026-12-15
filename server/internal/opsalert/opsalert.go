// Package opsalert posts IT/ops alerts to a Discord or Teams webhook,
// suppressing repeats of the same key within a window.
package opsalert

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

type Alerter struct {
	URL    string
	Kind   string // "discord" (default) or "teams"
	Window time.Duration
	HTTP   *http.Client
	Now    func() time.Time

	mu   sync.Mutex
	last map[string]time.Time
}

func New(url, kind string) *Alerter {
	return &Alerter{URL: url, Kind: kind, Window: 15 * time.Minute, HTTP: &http.Client{Timeout: 10 * time.Second}, Now: time.Now, last: map[string]time.Time{}}
}

// Alert sends text unless the same key was sent within Window. Returns whether
// it sent. With no URL it only logs.
func (a *Alerter) Alert(ctx context.Context, key, text string) (bool, error) {
	a.mu.Lock()
	if t, ok := a.last[key]; ok && a.Now().Sub(t) < a.Window {
		a.mu.Unlock()
		return false, nil
	}
	a.last[key] = a.Now()
	a.mu.Unlock()

	slog.Warn("ops alert", "key", key, "text", text)
	if a.URL == "" {
		return false, nil
	}
	var payload any = map[string]string{"content": "[shopfloor] " + text}
	if a.Kind == "teams" {
		payload = map[string]string{"text": "[shopfloor] " + text}
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.URL, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.HTTP.Do(req)
	if err != nil {
		return false, err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return false, fmt.Errorf("opsalert: HTTP %d", resp.StatusCode)
	}
	return true, nil
}
