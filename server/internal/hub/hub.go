// Package hub fans server events out to SSE subscribers.
package hub

import (
	"encoding/json"
	"sync"
)

type Event struct {
	Type      string `json:"type"` // ticket.created, ticket.updated, andon.changed
	StationID string `json:"-"`
	QueueID   string `json:"-"`
	Data      any    `json:"data"`
}

type Sub struct {
	C       chan []byte
	station string
	queue   string
}

type Hub struct {
	mu   sync.Mutex
	subs map[*Sub]struct{}
}

func New() *Hub { return &Hub{subs: map[*Sub]struct{}{}} }

// Subscribe filters by station/queue when non-empty.
func (h *Hub) Subscribe(station, queue string) *Sub {
	s := &Sub{C: make(chan []byte, 64), station: station, queue: queue}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	return s
}

func (h *Hub) Unsubscribe(s *Sub) {
	h.mu.Lock()
	delete(h.subs, s)
	h.mu.Unlock()
}

// Publish formats an SSE frame and delivers it; slow subscribers drop events.
func (h *Hub) Publish(e Event) {
	data, _ := json.Marshal(e.Data)
	frame := []byte("event: " + e.Type + "\ndata: " + string(data) + "\n\n")
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if e.Type != "andon.changed" {
			if s.station != "" && e.StationID != "" && s.station != e.StationID {
				continue
			}
			if s.queue != "" && e.QueueID != "" && s.queue != e.QueueID {
				continue
			}
		}
		select {
		case s.C <- frame:
		default:
		}
	}
}
