// Package store persists documents. Repo is a tiny generic key/value-plus-
// equality-filter interface with two implementations: Mongo (production) and
// memory (tests and `-mem` dev mode). Volumes here are small (dozens of
// stations, thousands of tickets a month), so the interface stays simple.
package store

import (
	"context"
	"errors"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

var ErrNotFound = errors.New("not found")

type Doc interface{ GetID() string }

// Filter matches documents whose field (BSON/JSON name) equals any listed
// value. All fields must match. Values are compared as strings or bools.
type Filter map[string][]any

type Repo[T Doc] interface {
	Get(ctx context.Context, id string) (T, error)
	Put(ctx context.Context, doc T) error
	Delete(ctx context.Context, id string) error
	Find(ctx context.Context, f Filter) ([]T, error)
}

// Store groups every collection the app uses.
type Store struct {
	Users         Repo[model.User]
	Challenges    Repo[model.Challenge]
	Sessions      Repo[model.Session]
	Pairings      Repo[model.Pairing]
	Queues        Repo[model.Queue]
	Stations      Repo[model.Station]
	Andons        Repo[model.Andon]
	Tickets       Repo[model.Ticket]
	TicketEvents  Repo[model.TicketEvent]
	Notifications Repo[model.NotificationLog]
	Shifts        Repo[model.Shift]
	Calendars     Repo[model.BreakCalendar]
	Timers        Repo[model.Timer]
	TimerRuns     Repo[model.TimerRun]
	Lines         Repo[model.Line]
	Channels      Repo[model.Channel]
	Audit         Repo[model.AuditEntry]
	Outbox        Repo[model.OutboxMessage]
	Groups        Repo[model.Group]
	Attachments   Repo[model.Attachment]
	Settings      Repo[model.Settings]
	DocRoutes     Repo[model.DocRoute]
	Docs          Repo[model.DocRequest]
	Close         func(context.Context) error
}

// OpenStatuses is the filter value for "open" tickets.
var OpenStatuses = []any{"waiting", "accepted", "started"}

// One returns the single match for f or ErrNotFound.
func One[T Doc](ctx context.Context, r Repo[T], f Filter) (T, error) {
	var zero T
	xs, err := r.Find(ctx, f)
	if err != nil {
		return zero, err
	}
	if len(xs) == 0 {
		return zero, ErrNotFound
	}
	return xs[0], nil
}
