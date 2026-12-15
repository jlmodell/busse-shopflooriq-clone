// Package govee drives Govee lights used as andons.
//
// It targets the legacy cloud API Busse already uses:
//
//	PUT {base}/v1/devices/control  {"device","model","cmd":{"name","value"}}
//
// VERIFY field names against current Govee Developer API docs before go-live.
//
// Limits (Govee docs): 10 control calls/min/device, 10,000/day/account. The
// client sends only on change, spaces calls per device, tracks the daily
// budget, and backs off on HTTP 429.
package govee

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const DefaultBaseURL = "https://developer-api.govee.com"

type Color struct{ R, G, B int }

var (
	Red    = Color{255, 0, 0}
	Yellow = Color{255, 180, 0}
	Green  = Color{0, 255, 0}
	Blue   = Color{0, 0, 255}
	White  = Color{255, 255, 255}
)

// State is the desired light state. Off ignores Color.
type State struct {
	On    bool
	Color Color
}

var (
	ErrRateLimited = errors.New("govee: rate limited")
	ErrBudget      = errors.New("govee: daily request budget exhausted")
)

type Client struct {
	key, base   string
	http        *http.Client
	now         func() time.Time
	minGap      time.Duration // per-device spacing
	dailyBudget int

	mu        sync.Mutex
	last      map[string]State     // last state successfully sent
	lastSent  map[string]time.Time // last call per device
	dayStart  time.Time
	usedToday int
	blockedTo time.Time
}

type Option func(*Client)

func WithBaseURL(u string) Option          { return func(c *Client) { c.base = u } }
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }
func WithClock(f func() time.Time) Option  { return func(c *Client) { c.now = f } }
func WithMinGap(d time.Duration) Option    { return func(c *Client) { c.minGap = d } }
func WithDailyBudget(n int) Option         { return func(c *Client) { c.dailyBudget = n } }

func New(key string, opts ...Option) *Client {
	c := &Client{
		key: key, base: DefaultBaseURL, http: &http.Client{Timeout: 10 * time.Second},
		now: time.Now, minGap: 7 * time.Second, dailyBudget: 9000,
		last: map[string]State{}, lastSent: map[string]time.Time{},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Remaining reports requests left in the client's own daily budget.
func (c *Client) Remaining() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rollDay()
	return c.dailyBudget - c.usedToday
}

// Apply sets a device to state. It returns (false, nil) when nothing was sent
// because the device is already in that state. Callers needing a delayed send
// (per-device gap) should retry after WaitFor.
func (c *Client) Apply(ctx context.Context, device, model string, s State) (bool, error) {
	c.mu.Lock()
	if prev, ok := c.last[device]; ok && prev == s {
		c.mu.Unlock()
		return false, nil
	}
	c.mu.Unlock()

	cmds := []cmd{{Name: "turn", Value: onOff(s.On)}}
	if s.On {
		cmds = append(cmds, cmd{Name: "color", Value: map[string]int{"r": s.Color.R, "g": s.Color.G, "b": s.Color.B}})
	}
	for _, cm := range cmds {
		if err := c.send(ctx, device, model, cm); err != nil {
			return false, err
		}
	}
	c.mu.Lock()
	c.last[device] = s
	c.mu.Unlock()
	return true, nil
}

// WaitFor returns how long until device may be called again.
func (c *Client) WaitFor(device string) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	w := c.lastSent[device].Add(c.minGap).Sub(now)
	if b := c.blockedTo.Sub(now); b > w {
		w = b
	}
	if w < 0 {
		return 0
	}
	return w
}

type cmd struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func (c *Client) send(ctx context.Context, device, model string, cm cmd) error {
	if w := c.WaitFor(device); w > 0 {
		t := time.NewTimer(w)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
	c.mu.Lock()
	c.rollDay()
	if c.usedToday >= c.dailyBudget {
		c.mu.Unlock()
		return ErrBudget
	}
	c.usedToday++
	c.lastSent[device] = c.now()
	c.mu.Unlock()

	body, _ := json.Marshal(map[string]any{"device": device, "model": model, "cmd": cm})
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.base+"/v1/devices/control", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Govee-API-Key", c.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		wait := 60 * time.Second
		if v, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && v > 0 {
			wait = time.Duration(v) * time.Second
		}
		c.mu.Lock()
		c.blockedTo = c.now().Add(wait)
		c.mu.Unlock()
		return ErrRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("govee: HTTP %d", resp.StatusCode)
	}
	return nil
}

func (c *Client) rollDay() {
	now := c.now()
	if now.Sub(c.dayStart) >= 24*time.Hour {
		c.dayStart, c.usedToday = now, 0
	}
}

// Set adapts Apply to andon state names (green/yellow/red/off) or "#rrggbb", so *Client
// satisfies app.Lights.
func (c *Client) Set(ctx context.Context, device, model, state string) error {
	s := State{On: true}
	switch state {
	case "green":
		s.Color = Green
	case "yellow":
		s.Color = Yellow
	case "red":
		s.Color = Red
	default:
		if col, ok := parseHex(state); ok {
			s.Color = col
		} else {
			s.On = false
		}
	}
	_, err := c.Apply(ctx, device, model, s)
	return err
}

// parseHex reads "#rrggbb".
func parseHex(h string) (Color, bool) {
	if len(h) != 7 || h[0] != '#' {
		return Color{}, false
	}
	v, err := strconv.ParseUint(h[1:], 16, 32)
	if err != nil {
		return Color{}, false
	}
	return Color{int(v >> 16 & 0xFF), int(v >> 8 & 0xFF), int(v & 0xFF)}, true
}
