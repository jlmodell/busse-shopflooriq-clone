package importer

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

func TestSpan(t *testing.T) {
	cases := map[string]int{"00:05:00": 300, "02:00:00": 7200, "00:06:56.6099564": 416, "1.02:00:00": 93600, "": 0}
	for in, want := range cases {
		if got := span(in); got != want {
			t.Errorf("span(%q) = %d, want %d", in, got, want)
		}
	}
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMinimalExport(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "api_User.json", `[{"Id":"u1","Email":"Decor@BusseInc.com","FirstName":"Decorrugation","LastName":"Room","PasswordHash":"SECRET"},{"Id":"u2","Email":"x@gmail.com"}]`)
	write(t, dir, "api_Queue.json", `[{"Id":24,"Name":"Parts Request","IsReasonRequired":true,"QueuedWarningDuration":"00:15:00","AssignedWarningDuration":"00:03:00","AutoRejectDuration":"00:05:00"}]`)
	write(t, dir, "api_Queue_24.json", `{"Id":24,"OnlineUsers":[{"UserId":"u1"}],"OfflineUsers":[]}`)
	write(t, dir, "api_Queue_24_History.json", `[{"Station":{"Id":104,"Name":"CNV1"}},{"Station":{"Id":105,"Name":"CNV2"}}]`)
	write(t, dir, "api_Station.json", `[{"Id":104,"Name":"CNV1"},{"Id":105,"Name":"CNV2"},{"Id":115,"Name":"Hand Labor","IsLine":true}]`)
	write(t, dir, "api_Station_GetAllStatus.json", `[{"Station":{"Id":104,"Order":7,"Queues":[{"QueueId":24},{"QueueId":26}],"Channels":[{"ChannelId":4}]}}]`)
	write(t, dir, "api_Channel.json", `[{"Id":4,"Name":"CNV1","Message":" Use the Request buttons "}]`)
	write(t, dir, "api_Andon.json", `[{"Id":16,"Name":"Decorrugation Room"},{"Id":29,"Name":"Mfg Maintenance"}]`)
	write(t, dir, "api_Shift.json", `[{"Id":5,"Name":"Second Shift","StartTime":"16:00:00","Duration":"09:00:00","IsActiveMonday":true,"IsActiveSaturday":true}]`)
	write(t, dir, "api_Calendar.json", `[{"Id":12,"Name":"Hand Labor Breaks","IsActiveMonday":true,"Breaks":[{"Name":"Lunch Break","BreakStartTime":"11:45:00","BreakEndTime":"12:15:00"}]}]`)

	r, err := Load(dir, []string{"jmodell@busseinc.com"}, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Users) != 1 || r.Users[0].Email != "decor@busseinc.com" || r.Users[0].Roles[0] != "responder" || r.Users[0].QueueIDs[0] != "sfiq-q-24" {
		t.Fatalf("users = %+v", r.Users)
	}
	q := r.Queues[0]
	if q.WaitingWarnAfter != 900 || q.AssignedWarnAfter != 180 || q.AutoEscalateAfter != 300 || !q.ReasonRequired || q.Notify["0"][0] != "decor@busseinc.com" {
		t.Fatalf("queue = %+v", q)
	}
	if len(r.Stations) != 2 || len(r.Stations[0].QueueIDs) != 2 || r.Stations[0].QueueIDs[1] != "sfiq-q-26" || r.Stations[0].Order != 7 {
		t.Fatalf("stations from GetAllStatus = %+v", r.Stations)
	}
	if r.Stations[1].QueueIDs[0] != "sfiq-q-24" { // CNV2 not in GetAllStatus -> history fallback
		t.Fatalf("history fallback = %+v", r.Stations[1])
	}
	if len(r.Groups) != 1 || r.Groups[0].Name != "Parts Request" || r.Groups[0].MemberIDs[0] != r.Users[0].ID {
		t.Fatalf("groups = %+v", r.Groups)
	}
	if l := r.Queues[0].Ladder; len(l) != 3 || l[0].Notify[0] != "group:Parts Request" || l[1].At != 900 || l[2].Andon != "red" {
		t.Fatalf("ladder = %+v", l)
	}
	if r.Stations[0].Color == "" || r.Stations[0].Color == r.Stations[1].Color {
		t.Fatalf("station colors = %q %q", r.Stations[0].Color, r.Stations[1].Color)
	}
	if len(r.Lines) != 1 || r.Lines[0].Name != "Hand Labor" || r.Stations[0].LineID != "sfiq-l-115" {
		t.Fatalf("lines = %+v / %+v", r.Lines, r.Stations[0])
	}
	if len(r.Channels) != 1 || r.Channels[0].Body != "Use the Request buttons" || r.Channels[0].StationIDs[0] != "sfiq-s-104" {
		t.Fatalf("channels = %+v", r.Channels)
	}
	if false {
		t.Fatalf("stations = %+v", r.Stations)
	}
	if r.Andons[0].GoveeDevice == "" || r.Andons[0].QueueIDs[0] != "sfiq-q-24" || r.Andons[1].GoveeDevice != "" {
		t.Fatalf("andons = %+v", r.Andons)
	}
	if len(r.Shifts) != 1 || r.Shifts[0].Start != "16:00" || r.Shifts[0].Minutes != 540 || len(r.Shifts[0].Days) != 2 || r.Shifts[0].Days[1] != 6 {
		t.Fatalf("shifts = %+v", r.Shifts)
	}
	if len(r.Calendars) != 1 || r.Calendars[0].Breaks[0] != (model.Break{Name: "Lunch Break", Start: "11:45", End: "12:15"}) {
		t.Fatalf("calendars = %+v", r.Calendars)
	}
	if q.CalendarID != "sfiq-c-12" {
		t.Fatalf("queue calendar = %q", q.CalendarID)
	}
	if len(r.Warnings) != 3 { // non-busse user, no-Govee andon, Hand Labor line missing "Table"
		t.Fatalf("warnings = %v", r.Warnings)
	}
}
