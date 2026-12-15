package importer

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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
	write(t, dir, "api_Queue_24_History.json", `[{"Station":{"Id":104,"Name":"CNV1"}}]`)
	write(t, dir, "api_Station.json", `[{"Id":104,"Name":"CNV1"},{"Id":105,"Name":"CNV2"}]`)
	write(t, dir, "api_Andon.json", `[{"Id":16,"Name":"Decorrugation Room"},{"Id":29,"Name":"Mfg Maintenance"}]`)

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
	if r.Stations[0].QueueIDs[0] != "sfiq-q-24" || len(r.Stations[1].QueueIDs) != 0 {
		t.Fatalf("stations = %+v", r.Stations)
	}
	if r.Andons[0].GoveeDevice == "" || r.Andons[0].QueueIDs[0] != "sfiq-q-24" || r.Andons[1].GoveeDevice != "" {
		t.Fatalf("andons = %+v", r.Andons)
	}
	if len(r.Warnings) != 2 {
		t.Fatalf("warnings = %v", r.Warnings)
	}
}
