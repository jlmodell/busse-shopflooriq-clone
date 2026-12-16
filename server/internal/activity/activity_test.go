package activity

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestPayloadAndPost(t *testing.T) {
	p := Payload(Entry{Title: "Decorrugation → Warehouse Parts", Color: "#2E7D32", At: time.Unix(0, 0), Fields: []Field{{Name: "Reason", Value: "Missing part"}}})
	emb := p["embeds"].([]any)[0].(map[string]any)
	if emb["color"] != 0x2E7D32 || emb["timestamp"] != "1970-01-01T00:00:00Z" {
		t.Fatalf("%v", emb)
	}
	var mu sync.Mutex
	var got []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		mu.Lock()
		got = append(got, m)
		mu.Unlock()
		w.WriteHeader(204)
	}))
	defer srv.Close()
	url := srv.URL
	ps := New(func() string { return url })
	ps.Post(Entry{Title: "one"})
	ps.Post(Entry{Title: "two"})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n == 2 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("posted %d", len(got))
}

func TestOffWhenNoURL(t *testing.T) {
	ps := New(func() string { return "" })
	ps.Post(Entry{Title: "x"}) // must not block or panic
}
