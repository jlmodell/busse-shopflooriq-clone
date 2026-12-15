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
	ID         string    `json:"id" bson:"_id"`
	QueueID    string    `json:"queueId" bson:"queueId"`
	StationID  string    `json:"stationId" bson:"stationId"`
	Status     Status    `json:"status" bson:"status"`
	Reason     string    `json:"reason" bson:"reason"`
	Note       string    `json:"note" bson:"note"`
	Result     string    `json:"result" bson:"result"`
	AssigneeID string    `json:"assigneeId" bson:"assigneeId"`
	CreatedBy  string    `json:"createdBy" bson:"createdBy"`
	CreatedAt  time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt" bson:"updatedAt"`
	AcceptedAt time.Time `json:"acceptedAt,omitzero" bson:"acceptedAt,omitempty"`
	ClosedAt   time.Time `json:"closedAt,omitzero" bson:"closedAt,omitempty"`
	Level      int       `json:"level" bson:"level"`                         // escalation level, 0 = none
	Source     string    `json:"source,omitempty" bson:"source,omitempty"`   // "sfiq" for imported history
	RungAt     time.Time `json:"rungAt,omitzero" bson:"rungAt,omitempty"`    // when the current rung (or last repeat ping) fired
	Reached    []string  `json:"reached,omitempty" bson:"reached,omitempty"` // emails reached so far (cumulative)
	Files      []FileRef `json:"files,omitempty" bson:"files,omitempty"`     // photos and documents
	Pushed     []string  `json:"-" bson:"pushed,omitempty"`                  // emails whose rung had desktop pop-ups ("push")
}

// FileRef points at an attachment stored separately (model.Attachment).
type FileRef struct {
	ID   string    `json:"id" bson:"id"`
	Name string    `json:"name" bson:"name"`
	Type string    `json:"type" bson:"type"`
	Size int       `json:"size" bson:"size"`
	By   string    `json:"by" bson:"by"`
	At   time.Time `json:"at" bson:"at"`
}

// Open reports whether the ticket still needs work.
func (t Ticket) Open() bool { return !t.Status.Terminal() }

// Command is one requested transition.
type Command struct {
	Action    Action    `json:"action"`
	ActorID   string    `json:"-"` // set by the server from the session
	Result    string    `json:"result,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	ToQueueID string    `json:"toQueueId,omitempty"`
	ToUserID  string    `json:"toUserId,omitempty"`
	At        time.Time `json:"-"` // set by the server clock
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
		t.Status, t.AssigneeID, t.AcceptedAt = Accepted, cmd.ActorID, cmd.At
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
		t.Status, t.AssigneeID, t.Level, t.AcceptedAt, t.Reached, t.RungAt = Waiting, cmd.ToUserID, 0, time.Time{}, nil, cmd.At
		if cmd.ToUserID != "" {
			t.Status, t.AcceptedAt = Accepted, cmd.At
		}
	case Pickup:
		t.AssigneeID = cmd.ActorID
	}
	t.UpdatedAt = cmd.At
	if t.Status.Terminal() {
		t.ClosedAt = cmd.At
	}
	return t, nil
}

// GetID lets Ticket be stored by internal/store.
func (t Ticket) GetID() string { return t.ID }
