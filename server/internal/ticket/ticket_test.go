package ticket

import (
	"errors"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

func TestApply(t *testing.T) {
	base := Ticket{ID: "t1", QueueID: "parts", Status: Waiting, CreatedAt: t0}
	tests := []struct {
		name    string
		from    Status
		rules   QueueRules
		cmd     Command
		want    Status
		wantErr error
	}{
		{"accept waiting", Waiting, QueueRules{}, Command{Action: Accept, ActorID: "u1"}, Accepted, nil},
		{"start accepted", Accepted, QueueRules{}, Command{Action: Start}, Started, nil},
		{"complete started", Started, QueueRules{}, Command{Action: Complete}, Completed, nil},
		{"complete needs result", Started, QueueRules{ResultRequired: true}, Command{Action: Complete}, Started, ErrResultRequired},
		{"complete with result", Started, QueueRules{ResultRequired: true}, Command{Action: Complete, Result: "fixed"}, Completed, nil},
		{"reject needs reason", Waiting, QueueRules{}, Command{Action: Reject}, Waiting, ErrReasonRequired},
		{"cancel blocked", Waiting, QueueRules{}, Command{Action: Cancel}, Waiting, ErrCancelNotAllowed},
		{"cancel allowed", Waiting, QueueRules{CancelAllowed: true}, Command{Action: Cancel}, Cancelled, nil},
		{"cannot start waiting", Waiting, QueueRules{}, Command{Action: Start}, Waiting, ErrInvalidTransition},
		{"terminal is final", Completed, QueueRules{CancelAllowed: true}, Command{Action: Cancel}, Completed, ErrInvalidTransition},
		{"transfer to queue resets", Started, QueueRules{}, Command{Action: Transfer, ToQueueID: "maint"}, Waiting, nil},
		{"transfer to user assigns", Waiting, QueueRules{}, Command{Action: Transfer, ToUserID: "u2"}, Accepted, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			in.Status = tc.from
			got, err := Apply(in, tc.rules, tc.cmd)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got.Status != tc.want {
				t.Fatalf("status = %s, want %s", got.Status, tc.want)
			}
			if in.Status != tc.from {
				t.Fatal("Apply mutated its input")
			}
		})
	}
}
