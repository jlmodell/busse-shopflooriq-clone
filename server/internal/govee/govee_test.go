package govee

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type fakeGovee struct {
	mu    sync.Mutex
	calls []map[string]any
	code  int
}

func (f *fakeGovee) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut || r.URL.Path != "/v1/devices/control" || r.Header.Get("Govee-API-Key") != "test-key" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var m map[string]any
	_ = json.NewDecoder(r.Body).Decode(&m)
	f.mu.Lock()
	f.calls = append(f.calls, m)
	code := f.code
	f.mu.Unlock()
	if code == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "30")
	}
	if code == 0 {
		code = http.StatusOK
	}
	w.WriteHeader(code)
}

func newTest(t *testing.T, f *fakeGovee) (*Client, *time.Time) {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	c := New("test-key", WithBaseURL(srv.URL), WithClock(func() time.Time { return now }), WithMinGap(0))
	return c, &now
}

func TestApplySendsTurnAndColor(t *testing.T) {
	f := &fakeGovee{}
	c, _ := newTest(t, f)
	sent, err := c.Apply(context.Background(), "D3:0E", "H6052", State{On: true, Color: Red})
	if err != nil || !sent {
		t.Fatalf("sent=%v err=%v", sent, err)
	}
	if len(f.calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(f.calls))
	}
	cm := f.calls[1]["cmd"].(map[string]any)
	if cm["name"] != "color" || f.calls[1]["model"] != "H6052" {
		t.Fatalf("bad second call: %v", f.calls[1])
	}
}

func TestApplyOnChangeOnly(t *testing.T) {
	f := &fakeGovee{}
	c, _ := newTest(t, f)
	s := State{On: true, Color: Green}
	_, _ = c.Apply(context.Background(), "d1", "H6052", s)
	sent, err := c.Apply(context.Background(), "d1", "H6052", s)
	if err != nil || sent {
		t.Fatalf("repeat state should not send: sent=%v err=%v", sent, err)
	}
	if len(f.calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(f.calls))
	}
}

func TestOffSendsOnlyTurn(t *testing.T) {
	f := &fakeGovee{}
	c, _ := newTest(t, f)
	_, _ = c.Apply(context.Background(), "d1", "H6008", State{On: false})
	if len(f.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(f.calls))
	}
}

func TestRateLimitedBlocksDevice(t *testing.T) {
	f := &fakeGovee{code: http.StatusTooManyRequests}
	c, _ := newTest(t, f)
	_, err := c.Apply(context.Background(), "d1", "H6052", State{On: true, Color: Red})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v", err)
	}
	if w := c.WaitFor("d1"); w != 30*time.Second {
		t.Fatalf("WaitFor = %v, want 30s", w)
	}
}

func TestDailyBudget(t *testing.T) {
	f := &fakeGovee{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	c := New("test-key", WithBaseURL(srv.URL), WithClock(func() time.Time { return now }), WithMinGap(0), WithDailyBudget(1))
	if _, err := c.Apply(context.Background(), "d1", "H6008", State{On: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Apply(context.Background(), "d2", "H6008", State{On: false}); !errors.Is(err, ErrBudget) {
		t.Fatalf("err = %v, want ErrBudget", err)
	}
	now = now.Add(24 * time.Hour)
	if c.Remaining() != 1 {
		t.Fatalf("budget did not roll over")
	}
}
