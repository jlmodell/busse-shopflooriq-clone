package opsalert

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDiscordAndDedupe(t *testing.T) {
	var bodies []map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]string
		_ = json.NewDecoder(r.Body).Decode(&m)
		bodies = append(bodies, m)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	a := New(srv.URL, "discord")
	a.Now = func() time.Time { return now }

	if sent, err := a.Alert(context.Background(), "govee", "govee down"); !sent || err != nil {
		t.Fatalf("first: %v %v", sent, err)
	}
	if sent, _ := a.Alert(context.Background(), "govee", "govee down"); sent {
		t.Fatal("repeat within window should be suppressed")
	}
	now = now.Add(16 * time.Minute)
	if sent, _ := a.Alert(context.Background(), "govee", "govee down"); !sent {
		t.Fatal("should resend after window")
	}
	if len(bodies) != 2 || bodies[0]["content"] != "[shopfloor] govee down" {
		t.Fatalf("bodies = %v", bodies)
	}
}

func TestTeamsPayload(t *testing.T) {
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
	}))
	defer srv.Close()
	_, _ = New(srv.URL, "teams").Alert(context.Background(), "k", "hi")
	if got["text"] != "[shopfloor] hi" {
		t.Fatalf("teams body = %v", got)
	}
}
