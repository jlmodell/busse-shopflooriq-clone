package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
)

type memRepo[T Doc] struct {
	mu   sync.RWMutex
	docs map[string]T
}

func newMem[T Doc]() *memRepo[T] { return &memRepo[T]{docs: map[string]T{}} }

func (m *memRepo[T]) Get(_ context.Context, id string) (T, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.docs[id]
	if !ok {
		var zero T
		return zero, ErrNotFound
	}
	return d, nil
}

func (m *memRepo[T]) Put(_ context.Context, d T) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.docs[d.GetID()] = d
	return nil
}

func (m *memRepo[T]) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.docs[id]; !ok {
		return ErrNotFound
	}
	delete(m.docs, id)
	return nil
}

func (m *memRepo[T]) Find(_ context.Context, f Filter) ([]T, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := make([]string, 0, len(m.docs))
	for id := range m.docs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []T
	for _, id := range ids {
		d := m.docs[id]
		if matches(d, f) {
			out = append(out, d)
		}
	}
	return out, nil
}

// matches compares through JSON so field names line up with BSON tags
// (both use the same names; "_id" maps to "id").
func matches(d any, f Filter) bool {
	if len(f) == 0 {
		return true
	}
	b, _ := json.Marshal(d)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for field, vals := range f {
		if field == "_id" {
			field = "id"
		}
		got, ok := m[field]
		if !ok {
			got = ""
		}
		hit := false
		for _, v := range vals {
			if arr, isArr := got.([]any); isArr { // array field: contains
				for _, x := range arr {
					if fmt.Sprint(x) == fmt.Sprint(v) {
						hit = true
					}
				}
			} else if fmt.Sprint(got) == fmt.Sprint(v) {
				hit = true
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

// NewMemory returns an in-memory Store.
func NewMemory() *Store {
	return &Store{
		Users: newMem[userT](), Challenges: newMem[challengeT](), Sessions: newMem[sessionT](),
		Pairings: newMem[pairingT](), Queues: newMem[queueT](), Stations: newMem[stationT](),
		Andons: newMem[andonT](), Tickets: newMem[ticketT](), TicketEvents: newMem[eventT](),
		Notifications: newMem[notifT](), Shifts: newMem[shiftT](), Calendars: newMem[calT](),
		Timers: newMem[timerT](), TimerRuns: newMem[runT](), Lines: newMem[lineT](), Channels: newMem[chanT](), Audit: newMem[auditT](), Outbox: newMem[outboxT](), Groups: newMem[groupT](), Attachments: newMem[attachT](), Settings: newMem[settingsT](), DocRoutes: newMem[routeT](), Docs: newMem[docT](),
		Close: func(context.Context) error { return nil },
	}
}
