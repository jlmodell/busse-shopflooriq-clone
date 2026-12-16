package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/store"
)

type RunQuery struct {
	TimerID   string
	StationID string
	Text      string // matches lot, item, lot number
	From, To  time.Time
	Limit     int
}

type RunSummary struct {
	Count         int     `json:"count"`
	Completed     int     `json:"completed"`
	Good          int     `json:"good"`
	NotGood       int     `json:"notGood"`
	AvgWorkedSecs int     `json:"avgWorkedSeconds"`
	AvgWallSecs   int     `json:"avgWallSeconds"`
	MedWorkedSecs int     `json:"medianWorkedSeconds"` // the average is skewed by lots left running overnight
	MedWallSecs   int     `json:"medianWallSeconds"`
	GoodPct       float64 `json:"goodPct"`
}

// RunHistory: finished and open lots, newest first, plus a summary of every
// match (the list itself is capped by Limit).
func (a *App) RunHistory(ctx context.Context, p Principal, q RunQuery) ([]model.TimerRun, RunSummary, error) {
	if p.User == nil {
		return nil, RunSummary{}, ErrForbidden
	}
	f := store.Filter{}
	if q.TimerID != "" {
		f["timerId"] = []any{q.TimerID}
	}
	if q.StationID != "" {
		f["stationId"] = []any{q.StationID}
	}
	runs, err := a.Store.TimerRuns.Find(ctx, f)
	if err != nil {
		return nil, RunSummary{}, err
	}
	text := strings.ToLower(strings.TrimSpace(q.Text))
	out := runs[:0]
	var sum RunSummary
	var worked, wall int
	var ws, ls []int
	for _, r := range runs {
		if !q.From.IsZero() && r.StartedAt.Before(q.From) {
			continue
		}
		if !q.To.IsZero() && !r.StartedAt.Before(q.To) {
			continue
		}
		if text != "" && !strings.Contains(strings.ToLower(r.Lot+" "+r.Item+" "+r.LotNumber), text) {
			continue
		}
		out = append(out, r)
		sum.Count++
		if r.Completed {
			sum.Completed++
			worked += r.WorkedSeconds
			wall += r.WallSeconds
			ws, ls = append(ws, r.WorkedSeconds), append(ls, r.WallSeconds)
			if r.Good {
				sum.Good++
			} else {
				sum.NotGood++
			}
		}
	}
	if sum.Completed > 0 {
		sum.AvgWorkedSecs = worked / sum.Completed
		sum.AvgWallSecs = wall / sum.Completed
		sum.GoodPct = float64(sum.Good) * 100 / float64(sum.Completed)
		slices.Sort(ws)
		slices.Sort(ls)
		sum.MedWorkedSecs, sum.MedWallSecs = ws[len(ws)/2], ls[len(ls)/2]
	}
	slices.SortFunc(out, func(x, y model.TimerRun) int { return y.StartedAt.Compare(x.StartedAt) })
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, sum, nil
}
