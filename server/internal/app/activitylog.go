package app

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/activity"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

// logActivity turns a ticket event into a Discord log line. Reminders and
// file uploads are left out to keep the channel readable.
func (a *App) logActivity(ctx context.Context, t model.Ticket, action, actor string, payload map[string]any) {
	st, _ := a.Store.Stations.Get(ctx, t.StationID)
	q, _ := a.Store.Queues.Get(ctx, t.QueueID)
	where := orDash(st.Name) + " → " + orDash(q.Name)
	who := a.actorName(ctx, actor)
	color := st.Color
	if color == "" {
		color = q.Color
	}
	str := func(k string) string {
		if v, ok := payload[k].(string); ok {
			return v
		}
		return ""
	}
	var title string
	var fields []activity.Field
	desc := strings.TrimSpace(strings.Trim(t.Reason+" — "+t.Note, " —"))
	switch action {
	case "create":
		title = "🔔 " + where
		if len(t.Files) > 0 {
			fields = append(fields, activity.Field{Name: "Files", Value: fmt.Sprint(len(t.Files)), Inline: true})
		}
	case "accept":
		verb := "accepted"
		if v, _ := payload["onMyWay"].(bool); v {
			verb = "is on the way"
		}
		title = "✋ " + who + " " + verb + " · " + where
		desc = "after " + humanDur(a.now().Sub(t.CreatedAt))
	case "start":
		title = "🔧 " + who + " started · " + where
		desc = ""
	case "pickup":
		title = "🔄 " + who + " took over · " + where
		desc = ""
	case "complete":
		title = "✅ Done · " + where
		desc = ""
		fields = append(fields,
			activity.Field{Name: "Handled by", Value: orDash(who), Inline: true},
			activity.Field{Name: "Total time", Value: humanDur(a.now().Sub(t.CreatedAt)), Inline: true})
		if t.Result != "" {
			fields = append(fields, activity.Field{Name: "Result", Value: t.Result})
		}
	case "cancel":
		title = "🚫 Cancelled · " + where
		desc = strings.TrimSpace(str("reason"))
	case "reject":
		title = "⛔ Rejected by " + who + " · " + where
		desc = strings.TrimSpace(str("reason"))
	case "transfer":
		title = "↪️ " + who + " transferred · " + where
		desc = ""
	case "escalate":
		rung := "next level"
		if l := q.Ladder; t.Level >= 0 && t.Level < len(l) && l[t.Level].Label != "" {
			rung = l[t.Level].Label
		}
		title = "⬆️ Escalated (" + rung + ") · " + where
		desc = "waiting " + humanDur(a.now().Sub(t.CreatedAt))
		color = "#D32F2F"
	default:
		return // remind, attach, …
	}
	a.Activity.Post(activity.Entry{Title: title, Description: desc, Color: color, URL: a.boardURL(), Fields: fields, At: a.now()})
}

func (a *App) actorName(ctx context.Context, actor string) string {
	switch {
	case actor == "" || actor == "system":
		return "System"
	case strings.HasPrefix(actor, "station:"):
		if st, err := a.Store.Stations.Get(ctx, strings.TrimPrefix(actor, "station:")); err == nil {
			return st.Name + " (station)"
		}
		return "Station"
	case strings.HasPrefix(actor, "email:"):
		return strings.TrimPrefix(actor, "email:")
	}
	if u, err := a.Store.Users.Get(ctx, actor); err == nil {
		return u.Name
	}
	return actor
}

func (a *App) boardURL() string {
	if a.Cfg.PublicURL == "" {
		return ""
	}
	return strings.TrimRight(a.Cfg.PublicURL, "/") + "/board"
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// AnnounceUp / AnnounceDown post server start and stop to the activity channel.
func (a *App) AnnounceUp(version string) error {
	host, _ := os.Hostname()
	return a.Activity.SendNow(activity.Entry{
		Title: "🟢 Shop Floor server started", Color: "#2E7D32", URL: a.boardURL(), At: a.now(),
		Fields: []activity.Field{
			{Name: "Host", Value: orDash(host), Inline: true},
			{Name: "Version", Value: orDash(version), Inline: true},
			{Name: "Plant time", Value: a.now().In(a.loc()).Format("Mon Jan 2 3:04 PM MST"), Inline: true},
			{Name: "Runtime", Value: runtime.Version(), Inline: true},
		},
	})
}

func (a *App) AnnounceDown(reason string, up time.Duration) error {
	return a.Activity.SendNow(activity.Entry{
		Title: "🔴 Shop Floor server stopping", Description: reason, Color: "#D32F2F", At: a.now(),
		Fields: []activity.Field{{Name: "Was up", Value: humanDur(up), Inline: true}},
	})
}

func (a *App) TestActivity(p Principal) error {
	if a.activityURL() == "" {
		return fmt.Errorf("no webhook set")
	}
	name := "someone"
	if p.User != nil {
		name = p.User.Name
	}
	return a.Activity.SendNow(activity.Entry{Title: "🧪 Test from Shop Floor", Description: name + " checked the activity log from Plant settings.", Color: "#2F80ED", At: a.now()})
}
