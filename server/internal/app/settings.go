package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/store"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/workcal"
)

// Settings returns the plant settings, filling defaults from Cfg.
func (a *App) Settings(ctx context.Context) (model.Settings, error) {
	s, err := a.Store.Settings.Get(ctx, "plant")
	if errors.Is(err, store.ErrNotFound) {
		s, err = model.Settings{ID: "plant", PlantName: "Busse"}, nil
	}
	if err != nil {
		return s, err
	}
	if s.TimeZone == "" {
		s.TimeZone = a.loc().String()
	}
	s.ActivitySet = a.activityURL() != ""
	return s, nil
}

// activityURL: the admin-set webhook, else DISCORD_ACTIVITY_WEBHOOK.
func (a *App) activityURL() string {
	if v := a.activityHook.Load(); v != nil && *v != "" {
		return *v
	}
	return a.Cfg.ActivityWebhook
}

// ActivityURL is used by the activity poster.
func (a *App) ActivityURL() string { return a.activityURL() }

func validWebhook(u string) bool {
	return strings.HasPrefix(u, "https://discord.com/api/webhooks/") || strings.HasPrefix(u, "https://discordapp.com/api/webhooks/") ||
		strings.HasPrefix(u, "https://ptb.discord.com/api/webhooks/") || strings.HasPrefix(u, "https://canary.discord.com/api/webhooks/")
}

// LoadSettings applies stored settings (call at startup).
func (a *App) LoadSettings(ctx context.Context) {
	s, err := a.Store.Settings.Get(ctx, "plant")
	if err != nil || s.TimeZone == "" {
		return
	}
	if l, err := time.LoadLocation(s.TimeZone); err == nil {
		a.tz.Store(l)
	}
	hook := s.ActivityWebhook
	a.activityHook.Store(&hook)
}

// SaveSettings validates and stores settings; the time zone applies at once.
func (a *App) SaveSettings(ctx context.Context, in model.Settings) (model.Settings, error) {
	in.TimeZone = strings.TrimSpace(in.TimeZone)
	l, err := time.LoadLocation(in.TimeZone)
	if err != nil || in.TimeZone == "" || strings.EqualFold(in.TimeZone, "local") {
		return in, fmt.Errorf("%w: unknown time zone %q (use a name like America/New_York)", ErrInvalid, in.TimeZone)
	}
	in.ID = "plant"
	in.PlantName = strings.TrimSpace(in.PlantName)
	prev, _ := a.Store.Settings.Get(ctx, "plant")
	switch hook := strings.TrimSpace(in.ActivityWebhook); {
	case hook == "":
		in.ActivityWebhook = prev.ActivityWebhook // keep
	case strings.EqualFold(hook, "off"):
		in.ActivityWebhook = ""
	case !validWebhook(hook):
		return in, fmt.Errorf("%w: paste a Discord webhook URL (https://discord.com/api/webhooks/…)", ErrInvalid)
	default:
		in.ActivityWebhook = hook
	}
	in.UpdatedAt = a.now()
	if err := a.Store.Settings.Put(ctx, in); err != nil {
		return in, err
	}
	a.tz.Store(l)
	hook := in.ActivityWebhook
	a.activityHook.Store(&hook)
	in.ActivitySet = a.activityURL() != ""
	in.ActivityWebhook = ""
	return in, nil
}

// offNow: people who are away, or have a shift and aren't on it right now.
// People with no shift are always "on".
func (a *App) offNow(ctx context.Context, users []model.User) map[string]bool {
	shifts, _ := a.Store.Shifts.Find(ctx, nil)
	byID := map[string]workcal.Shift{}
	for _, s := range shifts {
		if st, err := workcal.ParseHHMM(s.Start); err == nil {
			byID[s.ID] = workcal.Shift{Name: s.Name, Days: dayMask(s.Days), Start: st, Duration: s.Minutes}
		}
	}
	now, loc := a.now(), a.loc()
	off := map[string]bool{}
	for _, u := range users {
		if u.Away {
			off[u.ID] = true
			continue
		}
		if s, ok := byID[u.ShiftID]; ok && !workcal.OnShift(s, now, loc) {
			off[u.ID] = true
		}
	}
	return off
}

// Loc is the plant time zone everything works in.
func (a *App) Loc() *time.Location { return a.loc() }
