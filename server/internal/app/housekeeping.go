package app

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

// SessionInfo is what an admin sees about a person's sign-ins (never the token).
type SessionInfo struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"` // "browser" | "desktop"
	Device    string    `json:"device"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (a *App) userSessions(ctx context.Context, userID string) ([]model.Session, error) {
	all, err := a.Store.Sessions.Find(ctx, nil)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, s := range all {
		if s.UserID == userID && s.ExpiresAt.After(a.now()) {
			out = append(out, s)
		}
	}
	return out, nil
}

// UserSessions lists a person's live sign-ins, newest first.
func (a *App) UserSessions(ctx context.Context, userID string) ([]SessionInfo, error) {
	ss, err := a.userSessions(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(ss))
	for _, s := range ss {
		kind, dev := "browser", s.UserAgent
		if s.Scope == model.ScopeDesktop || strings.HasPrefix(s.UserAgent, "desktop: ") {
			kind, dev = "desktop", strings.TrimPrefix(s.UserAgent, "desktop: ")
		}
		if len(dev) > 120 {
			dev = dev[:120]
		}
		// the session id is a hash of the token; a short prefix is enough to tell rows apart
		out = append(out, SessionInfo{ID: s.ID[:min(8, len(s.ID))], Kind: kind, Device: dev, CreatedAt: s.CreatedAt, ExpiresAt: s.ExpiresAt})
	}
	slices.SortFunc(out, func(x, y SessionInfo) int { return y.CreatedAt.Compare(x.CreatedAt) })
	return out, nil
}

// SignOutUser ends every sign-in a person has (browsers and tray apps).
func (a *App) SignOutUser(ctx context.Context, userID string) (int, error) {
	ss, err := a.userSessions(ctx, userID)
	if err != nil {
		return 0, err
	}
	for _, s := range ss {
		if err := a.Store.Sessions.Delete(ctx, s.ID); err != nil {
			return 0, err
		}
	}
	return len(ss), nil
}

// Housekeep deletes expired sign-ins, sign-in codes and pairing codes so the
// collections don't grow forever. Safe to run any time.
func (a *App) Housekeep(ctx context.Context) {
	now := a.now()
	n := 0
	if ss, err := a.Store.Sessions.Find(ctx, nil); err == nil {
		for _, s := range ss {
			if now.After(s.ExpiresAt) && a.Store.Sessions.Delete(ctx, s.ID) == nil {
				n++
			}
		}
	}
	if cs, err := a.Store.Challenges.Find(ctx, nil); err == nil {
		for _, c := range cs {
			if now.After(c.ExpiresAt.Add(time.Hour)) && a.Store.Challenges.Delete(ctx, c.ID) == nil {
				n++
			}
		}
	}
	if ps, err := a.Store.Pairings.Find(ctx, nil); err == nil {
		for _, p := range ps {
			if now.After(p.ExpiresAt) && a.Store.Pairings.Delete(ctx, p.ID) == nil {
				n++
			}
		}
	}
	if n > 0 {
		slog.Info("housekeeping", "removed", n)
	}
}
