package timerrun

import (
	"errors"
	"testing"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

var t0 = time.Date(2026, 12, 15, 14, 0, 0, 0, time.UTC)

func wall(a, b time.Time) time.Duration { return b.Sub(a) }

func ptr(b bool) *bool { return &b }

func TestLifecycle(t *testing.T) {
	r, err := Start("r1", model.Timer{ID: "t1", Name: "Hand Labor"}, "cnv1", "CNV1", " 9589r1-2330614-20cs ", "station:cnv1", t0)
	if err != nil || r.Lot != "9589R1-2330614-20CS" || r.Status != Running || r.Source != "live" {
		t.Fatalf("start %+v %v", r, err)
	}
	r, _ = Apply(r, Command{Action: "pause"}, "x", t0.Add(10*time.Minute), wall)
	r, _ = Apply(r, Command{Action: "resume"}, "x", t0.Add(40*time.Minute), wall) // 30 min paused
	if r.Status != Running || len(r.Segments) != 2 {
		t.Fatalf("resume %+v", r)
	}
	if got := Worked(r, t0.Add(50*time.Minute), wall); got != 20*time.Minute {
		t.Fatalf("worked while running = %v", got)
	}
	_, err = Apply(r, Command{Action: "complete", Good: ptr(false)}, "x", t0.Add(60*time.Minute), wall)
	if !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("not good without reason: %v", err)
	}
	r, err = Apply(r, Command{Action: "complete", Good: ptr(false), Reason: "Seal failure"}, "x", t0.Add(60*time.Minute), wall)
	if err != nil || r.Status != Completed || r.Good || r.NotGoodReason != "Seal failure" {
		t.Fatalf("complete %+v %v", r, err)
	}
	if r.WorkedSeconds != 30*60 || r.WallSeconds != 60*60 {
		t.Fatalf("worked %d wall %d", r.WorkedSeconds, r.WallSeconds)
	}
	if _, err := Apply(r, Command{Action: "resume"}, "x", t0.Add(61*time.Minute), wall); !errors.Is(err, ErrInvalid) {
		t.Fatalf("closed run accepted action: %v", err)
	}
}

func TestInvalid(t *testing.T) {
	if _, err := Start("r", model.Timer{}, "s", "S", "  ", "a", t0); !errors.Is(err, ErrLotRequired) {
		t.Fatalf("empty lot: %v", err)
	}
	r, _ := Start("r", model.Timer{}, "s", "S", "x", "a", t0)
	if _, err := Apply(r, Command{Action: "resume"}, "a", t0, wall); !errors.Is(err, ErrInvalid) {
		t.Fatal("resume while running should fail")
	}
	if _, err := Apply(r, Command{Action: "complete"}, "a", t0, wall); !errors.Is(err, ErrInvalid) {
		t.Fatal("complete without good flag should fail")
	}
	c, err := Apply(r, Command{Action: "cancel"}, "a", t0.Add(time.Minute), wall)
	if err != nil || c.Status != Cancelled || c.Completed {
		t.Fatalf("cancel %+v %v", c, err)
	}
}
