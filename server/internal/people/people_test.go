package people

import (
	"fmt"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

const sheet = "Email,Name,Department,Title,Manager,Phone,Active\n" +
	"ana@busseinc.com,Ana,Warehouse,Picker,mgr@busseinc.com,555-0101,yes\n" +
	"mgr@busseinc.com,Max,Warehouse,Warehouse Manager,dir@busseinc.com,,\n" +
	"dir@busseinc.com,Dee,,Director of Operations,,,\n" +
	"bob@busseinc.com,Bob,Warehouse,,nobody@busseinc.com,,no\n"

func ids() func() string {
	n := 0
	return func() string { n++; return fmt.Sprintf("new%d", n) }
}

func TestCSVMerge(t *testing.T) {
	rows, warn, err := Parse([]byte("\xef\xbb\xbf" + sheet))
	if err != nil || len(warn) != 0 || len(rows) != 4 {
		t.Fatalf("parse %v %v %d", err, warn, len(rows))
	}
	existing := []model.User{{ID: "u-ana", Email: "ana@busseinc.com", Roles: []string{"responder"}, Active: true}}
	users, warns := Merge(existing, rows, "busseinc.com", ids())
	by := map[string]model.User{}
	for _, u := range users {
		by[u.Email] = u
	}
	ana := by["ana@busseinc.com"]
	if ana.ID != "u-ana" || ana.Roles[0] != "responder" || ana.Department != "Warehouse" || ana.ManagerID != by["mgr@busseinc.com"].ID || ana.Phone != "555-0101" {
		t.Fatalf("ana = %+v", ana)
	}
	if by["bob@busseinc.com"].Active || len(warns) != 1 || !strings.Contains(warns[0], "nobody@") {
		t.Fatalf("bob/warnings = %+v %v", by["bob@busseinc.com"], warns)
	}
	// round trip
	out := string(CSV(users))
	if !strings.Contains(out, "ana@busseinc.com,Ana,Warehouse,Picker,mgr@busseinc.com,555-0101,yes") {
		t.Fatalf("csv = %s", out)
	}
}

func TestXLSX(t *testing.T) {
	f := excelize.NewFile()
	for r, line := range strings.Split(strings.TrimSpace(sheet), "\n") {
		for c, v := range strings.Split(line, ",") {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			_ = f.SetCellValue("Sheet1", cell, v)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := Parse(buf.Bytes())
	if err != nil || len(rows) != 4 || rows[1].Title != "Warehouse Manager" {
		t.Fatalf("xlsx rows %v %+v", err, rows)
	}
}

func TestMissingEmailColumn(t *testing.T) {
	if _, _, err := Parse([]byte("name\nAna\n")); err == nil {
		t.Fatal("expected error")
	}
}

func TestManagerCycle(t *testing.T) {
	rows, _, _ := Parse([]byte("email,manager_email\na@busseinc.com,b@busseinc.com\nb@busseinc.com,a@busseinc.com\n"))
	_, warns := Merge(nil, rows, "busseinc.com", ids())
	if len(warns) == 0 || !strings.Contains(strings.Join(warns, ";"), "loops") {
		t.Fatalf("warns = %v", warns)
	}
}
