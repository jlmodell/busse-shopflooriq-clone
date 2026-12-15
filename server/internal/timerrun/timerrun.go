// Package timerrun is the per-lot stopwatch state machine (pure, no I/O).
//
//	start -> running <-> paused -> completed (good | not good + reason)
//	running|paused -> cancelled
//
// Worked time counts only running segments, measured with an Elapsed func
// (in-shift, outside breaks; see internal/workcal).
package timerrun

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

const (
	Running   = "running"
	Paused    = "paused"
	Completed = "completed"
	Cancelled = "cancelled"
)

var (
	ErrInvalid        = errors.New("invalid timer action")
	ErrReasonRequired = errors.New("not-good reason required")
	ErrLotRequired    = errors.New("lot required")
)

type Elapsed func(from, to time.Time) time.Duration

// Open reports whether the run is still on the clock (running or paused).
func Open(r model.TimerRun) bool { return r.Status == Running || r.Status == Paused }

// Start returns a new running run. lot is trimmed and upper-cased.
func Start(id string, t model.Timer, stationID, stationName, lot, actor string, now time.Time) (model.TimerRun, error) {
	lot = strings.ToUpper(strings.TrimSpace(lot))
	if lot == "" {
		return model.TimerRun{}, ErrLotRequired
	}
	return model.TimerRun{
		ID: id, TimerID: t.ID, TimerName: t.Name, StationID: stationID, StationName: stationName, Lot: lot,
		StartedAt: now, Status: Running, Segments: []model.Segment{{Start: now}}, StartedBy: actor, Source: "live", UpdatedAt: now,
	}, nil
}

type Command struct {
	Action string `json:"action"` // pause | resume | complete | cancel
	Good   *bool  `json:"good,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Apply performs cmd. On complete it fills wall/worked seconds.
func Apply(r model.TimerRun, cmd Command, actor string, now time.Time, worked Elapsed) (model.TimerRun, error) {
	segs := append([]model.Segment(nil), r.Segments...)
	closeSeg := func() {
		if n := len(segs); n > 0 && segs[n-1].End.IsZero() {
			segs[n-1].End = now
		}
	}
	switch {
	case cmd.Action == "pause" && r.Status == Running:
		closeSeg()
		r.Status = Paused
	case cmd.Action == "resume" && r.Status == Paused:
		segs = append(segs, model.Segment{Start: now})
		r.Status = Running
	case cmd.Action == "complete" && Open(r):
		if cmd.Good == nil {
			return r, fmt.Errorf("%w: good must be true or false", ErrInvalid)
		}
		if !*cmd.Good && strings.TrimSpace(cmd.Reason) == "" {
			return r, ErrReasonRequired
		}
		closeSeg()
		r.Status, r.Completed, r.Good, r.CompletedAt, r.CompletedBy = Completed, true, *cmd.Good, now, actor
		if !r.Good {
			r.NotGoodReason = strings.TrimSpace(cmd.Reason)
		}
	case cmd.Action == "cancel" && Open(r):
		closeSeg()
		r.Status, r.CompletedAt, r.CompletedBy = Cancelled, now, actor
	default:
		return r, fmt.Errorf("%w: %s while %s", ErrInvalid, cmd.Action, r.Status)
	}
	r.Segments, r.UpdatedAt = segs, now
	r.WallSeconds = int(now.Sub(r.StartedAt).Seconds())
	r.WorkedSeconds = int(Worked(r, now, worked).Seconds())
	return r, nil
}

// Worked sums the running segments up to now.
func Worked(r model.TimerRun, now time.Time, el Elapsed) time.Duration {
	var d time.Duration
	for _, s := range r.Segments {
		end := s.End
		if end.IsZero() {
			end = now
		}
		d += el(s.Start, end)
	}
	return d
}
