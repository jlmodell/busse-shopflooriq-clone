// Package ticket holds the ticket lifecycle state machine. It has no I/O so it
// can be tested exhaustively; handlers and the store call Apply.
package ticket

import (
	"errors"
	"fmt"
	"time"
)

type Status string

const (
	Waiting   Status = "waiting"
	Accepted  Status = "accepted"
	Started   Status = "started"
	Completed Status = "completed"
	Rejected  Status = "rejected"
	Cancelled Status = "cancelled"
)

type Action string

const (
	Accept   Action = "accept"
	Start    Action = "start"
	Complete Action = "complete"
	Reject   Action = "reject"
	Cancel   Action = "cancel"
	Transfer Action = "transfer" // to another queue or user; returns ticket to waiting
	Pickup   Action = "pickup"   // take over an accepted/started ticket
)

// QueueRules are the per-queue flags carried over from Shop Floor IQ.
type QueueRules struct {
	ReasonRequired bool
	ResultRequired bool
	CancelAllowed  bool
}

type Ticket struct {
	ID         string
	QueueID    string
	StationID  string
	Status     Status
	Reason     string
	Note       string
	Result     string
	AssigneeID string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Level      int // escalation level, 0 = none
}

// Command is one requested transition.
type Command struct {
	Action    Action
	ActorID   string
	Result    string // Complete
	Reason    string // Reject
	ToQueueID string // Transfer
	ToUserID  string // Transfer
	At        time.Time
}

var (
	ErrInvalidTransition = errors.New("invalid transition")
	ErrResultRequired    = errors.New("result required")
	ErrReasonRequired    = errors.New("reason required")
	ErrCancelNotAllowed  = errors.New("cancel not allowed for this queue")
)

// Terminal reports whether no further actions are possible.
func (s Status) Terminal() bool { return s == Completed || s == Rejected || s == Cancelled }

var allowed = map[Action][]Status{
	Accept:   {Waiting},
	Start:    {Accepted},
	Complete: {Accepted, Started},
	Reject:   {Waiting, Accepted},
	Cancel:   {Waiting, Accepted, Started},
	Transfer: {Waiting, Accepted, Started},
	Pickup:   {Accepted, Started},
}

// Apply returns the ticket after cmd, or an error. The input is not modified.
func Apply(t Ticket, q QueueRules, cmd Command) (Ticket, error) {
	ok := false
	for _, s := range allowed[cmd.Action] {
		if t.Status == s {
			ok = true
		}
	}
	if !ok {
		return t, fmt.Errorf("%w: %s from %s", ErrInvalidTransition, cmd.Action, t.Status)
	}
	switch cmd.Action {
	case Accept:
		t.Status, t.AssigneeID = Accepted, cmd.ActorID
	case Start:
		t.Status = Started
	case Complete:
		if q.ResultRequired && cmd.Result == "" {
			return t, ErrResultRequired
		}
		t.Status, t.Result = Completed, cmd.Result
	case Reject:
		if cmd.Reason == "" {
			return t, ErrReasonRequired
		}
		t.Status, t.Result = Rejected, cmd.Reason
	case Cancel:
		if !q.CancelAllowed {
			return t, ErrCancelNotAllowed
		}
		t.Status = Cancelled
	case Transfer:
		if cmd.ToQueueID != "" {
			t.QueueID = cmd.ToQueueID
		}
		t.Status, t.AssigneeID, t.Level = Waiting, cmd.ToUserID, 0
		if cmd.ToUserID != "" {
			t.Status = Accepted
		}
	case Pickup:
		t.AssigneeID = cmd.ActorID
	}
	t.UpdatedAt = cmd.At
	return t, nil
}
