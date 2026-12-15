package importer

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
)

type sfRequest struct {
	ID                                       int `json:"Id"`
	StagnationWarningSentDateTime            string
	RequestedDate, AcceptedDate, StartedDate string
	CompletedDate                            string
	StatusString                             string
	RequestText, ResultText                  string
	AssignedUser                             *struct{ UserName string }
	Station                                  struct {
		ID int `json:"Id"`
	}
	Result *struct{ Code, Description string }
}

// History is closed Shop Floor IQ requests as tickets plus their events, and
// the result descriptions seen per queue (to seed queue.Results quick-picks).
type History struct {
	Tickets      []model.Ticket
	Events       []model.TicketEvent
	QueueResults map[string][]string
}

// LoadRequests converts every api_Queue_N_History.json into closed tickets.
func LoadRequests(dir string, r Result, loc *time.Location) (History, error) {
	h := History{QueueResults: map[string][]string{}}
	var users []struct {
		ID       string `json:"Id"`
		UserName string
	}
	if err := readJSON(dir, "api_User.json", &users); err != nil {
		return h, err
	}
	byUserName := map[string]string{}
	for _, u := range users {
		byUserName[strings.ToLower(u.UserName)] = ID("u", u.ID)
	}
	for _, q := range r.Queues {
		var reqs []sfRequest
		if err := readJSON(dir, fmt.Sprintf("api_Queue_%s_History.json", q.SfiqID), &reqs); err != nil {
			continue
		}
		seen := map[string]bool{}
		for _, x := range reqs {
			t := model.Ticket{
				ID: ID("r", x.ID), QueueID: q.ID, StationID: ID("s", x.Station.ID), Reason: strings.TrimSpace(x.RequestText),
				Result: strings.TrimSpace(x.ResultText), CreatedBy: "sfiq", CreatedAt: sfTime(x.RequestedDate, loc),
				AcceptedAt: sfTime(x.AcceptedDate, loc), ClosedAt: sfTime(x.CompletedDate, loc), Source: "sfiq",
			}
			t.UpdatedAt = t.ClosedAt
			if x.AssignedUser != nil {
				t.AssigneeID = byUserName[strings.ToLower(x.AssignedUser.UserName)]
			}
			if x.Result != nil && strings.TrimSpace(x.Result.Description) != "" {
				d := strings.TrimSpace(x.Result.Description)
				if t.Result == "" {
					t.Result = d
				}
				if !seen[d] {
					seen[d] = true
					h.QueueResults[q.ID] = append(h.QueueResults[q.ID], d)
				}
			}
			if x.StagnationWarningSentDateTime != "" {
				t.Level = 1
			}
			switch x.StatusString {
			case "Completed":
				t.Status = ticket.Completed
			case "Cancelled":
				t.Status = ticket.Cancelled
			case "Rejected":
				t.Status = ticket.Rejected
			default:
				continue // only closed history
			}
			h.Tickets = append(h.Tickets, t)
			ev := func(n int, action, from, to string, at time.Time, actor string) {
				if at.IsZero() {
					return
				}
				h.Events = append(h.Events, model.TicketEvent{ID: fmt.Sprintf("%s-%d", t.ID, n), TicketID: t.ID, QueueID: q.ID,
					Action: action, ActorID: actor, From: from, To: to, At: at})
			}
			ev(0, "create", "", "waiting", t.CreatedAt, "sfiq")
			ev(1, "accept", "waiting", "accepted", t.AcceptedAt, t.AssigneeID)
			ev(2, "start", "accepted", "started", sfTime(x.StartedDate, loc), t.AssigneeID)
			ev(3, map[ticket.Status]string{ticket.Completed: "complete", ticket.Cancelled: "cancel", ticket.Rejected: "reject"}[t.Status], "", string(t.Status), t.ClosedAt, t.AssigneeID)
		}
		sort.Strings(h.QueueResults[q.ID])
	}
	return h, nil
}
