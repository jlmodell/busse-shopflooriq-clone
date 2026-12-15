package importer

import (
	"testing"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

func TestLoadRequests(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	dir := t.TempDir()
	write(t, dir, "api_User.json", `[{"Id":"abc","UserName":"Decorrugationroom"}]`)
	write(t, dir, "api_Queue_24_History.json", `[
	 {"Id":32081,"RequestedDate":"2026-12-10T07:52:14.08","AcceptedDate":"2026-12-10T07:59:10.69","StartedDate":"2026-12-10T07:59:13.4","CompletedDate":"2026-12-10T08:06:13.79",
	  "StagnationWarningSentDateTime":"2026-12-10T07:56:02.98","StatusString":"Completed","RequestText":"5980A-1000PCS","ResultText":"",
	  "AssignedUser":{"UserName":"Decorrugationroom"},"Station":{"Id":104},"Result":{"Code":"RESOLVED","Description":"Part Request Fulfilled"}},
	 {"Id":1,"RequestedDate":"2022-08-24T11:11:26.5","CompletedDate":"2022-08-24T14:26:39.0","StatusString":"Cancelled","Station":{"Id":80}}]`)
	r := Result{Queues: []model.Queue{{ID: "sfiq-q-24", SfiqID: "24"}}}
	h, err := LoadRequests(dir, r, ny)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Tickets) != 2 {
		t.Fatalf("tickets = %d", len(h.Tickets))
	}
	c := h.Tickets[0]
	if c.Status != "completed" || c.AssigneeID != "sfiq-u-abc" || c.Result != "Part Request Fulfilled" || c.Level != 1 || c.Source != "sfiq" || c.StationID != "sfiq-s-104" {
		t.Fatalf("completed = %+v", c)
	}
	if c.CreatedAt.Hour() != 12 { // 07:52 EST = 12:52 UTC
		t.Fatalf("createdAt %v", c.CreatedAt)
	}
	if h.Tickets[1].Status != "cancelled" {
		t.Fatalf("cancelled = %+v", h.Tickets[1])
	}
	if len(h.Events) != 4+2 { // create/accept/start/complete + create/cancel
		t.Fatalf("events = %d", len(h.Events))
	}
	if got := h.QueueResults["sfiq-q-24"]; len(got) != 1 || got[0] != "Part Request Fulfilled" {
		t.Fatalf("results = %v", got)
	}
}
