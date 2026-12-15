// Package people reads and writes the people directory spreadsheet (CSV or
// .xlsx): email, name, department, title, manager_email, phone, active.
// Upload replaces those fields for matching emails and adds new people;
// roles and queue assignments are left alone.
package people

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

var Columns = []string{"email", "name", "department", "title", "manager_email", "phone", "active"}

type Row struct {
	Email, Name, Department, Title, ManagerEmail, Phone string
	Active                                              bool
	Line                                                int
}

// Parse reads CSV or XLSX (detected by content) into rows. Header names are
// matched case-insensitively; "manager" is accepted for manager_email.
func Parse(data []byte) ([]Row, []string, error) {
	var records [][]string
	if bytes.HasPrefix(data, []byte("PK")) { // xlsx is a zip
		f, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			return nil, nil, fmt.Errorf("read xlsx: %w", err)
		}
		defer f.Close()
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, nil, fmt.Errorf("xlsx has no sheets")
		}
		records, err = f.GetRows(sheets[0])
		if err != nil {
			return nil, nil, err
		}
	} else {
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
		r.FieldsPerRecord = -1
		for {
			rec, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, nil, fmt.Errorf("read csv: %w", err)
			}
			records = append(records, rec)
		}
	}
	if len(records) == 0 {
		return nil, nil, fmt.Errorf("empty spreadsheet")
	}
	idx := map[string]int{}
	for i, h := range records[0] {
		h = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(h, " ", "_")))
		if h == "manager" {
			h = "manager_email"
		}
		idx[h] = i
	}
	if _, ok := idx["email"]; !ok {
		return nil, nil, fmt.Errorf("missing an 'email' column (columns: %s)", strings.Join(Columns, ", "))
	}
	get := func(rec []string, col string) string {
		i, ok := idx[col]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	var rows []Row
	var warnings []string
	for n, rec := range records[1:] {
		email := strings.ToLower(get(rec, "email"))
		if email == "" {
			continue
		}
		if !strings.Contains(email, "@") {
			warnings = append(warnings, fmt.Sprintf("row %d: %q is not an email", n+2, email))
			continue
		}
		active := true
		switch strings.ToLower(get(rec, "active")) {
		case "no", "n", "false", "0", "inactive":
			active = false
		}
		rows = append(rows, Row{Email: email, Name: get(rec, "name"), Department: get(rec, "department"), Title: get(rec, "title"),
			ManagerEmail: strings.ToLower(get(rec, "manager_email")), Phone: get(rec, "phone"), Active: active, Line: n + 2})
	}
	return rows, warnings, nil
}

// Merge applies rows to the existing users. newID makes ids for new people.
// Returns the users to save and warnings (unknown managers, cycles).
func Merge(existing []model.User, rows []Row, domain string, newID func() string) ([]model.User, []string) {
	byEmail := map[string]model.User{}
	for _, u := range existing {
		byEmail[strings.ToLower(u.Email)] = u
	}
	var warnings []string
	touched := map[string]bool{}
	for _, r := range rows {
		if domain != "" && !strings.HasSuffix(r.Email, "@"+domain) {
			warnings = append(warnings, fmt.Sprintf("row %d: %s is outside @%s (can't sign in; kept for notifications)", r.Line, r.Email, domain))
		}
		u, ok := byEmail[r.Email]
		if !ok {
			u = model.User{ID: newID(), Email: r.Email, Roles: []string{}, QueueIDs: []string{}}
		}
		if r.Name != "" {
			u.Name = r.Name
		}
		u.Department, u.Title, u.Phone, u.Active = r.Department, r.Title, r.Phone, r.Active
		byEmail[r.Email] = u
		touched[r.Email] = true
	}
	for _, r := range rows {
		u := byEmail[r.Email]
		u.ManagerID = ""
		if r.ManagerEmail != "" {
			if m, ok := byEmail[r.ManagerEmail]; ok && m.ID != u.ID {
				u.ManagerID = m.ID
			} else {
				warnings = append(warnings, fmt.Sprintf("row %d: manager %s not found", r.Line, r.ManagerEmail))
			}
		}
		byEmail[r.Email] = u
	}
	// cycle check (a manages b manages a)
	for _, r := range rows {
		seen := map[string]bool{}
		cur := byEmail[r.Email]
		for cur.ManagerID != "" && !seen[cur.ID] {
			seen[cur.ID] = true
			next := ""
			for _, u := range byEmail {
				if u.ID == cur.ManagerID {
					next = u.Email
				}
			}
			cur = byEmail[next]
		}
		if cur.ManagerID != "" {
			warnings = append(warnings, fmt.Sprintf("row %d: manager chain for %s loops back on itself", r.Line, r.Email))
		}
	}
	var out []model.User
	for e := range touched {
		out = append(out, byEmail[e])
	}
	return out, warnings
}

// CSV writes the directory (round-trip: download, edit in Excel, upload).
func CSV(users []model.User) []byte {
	byID := map[string]string{}
	for _, u := range users {
		byID[u.ID] = u.Email
	}
	var b bytes.Buffer
	b.WriteString("\xef\xbb\xbf") // Excel-friendly UTF-8
	w := csv.NewWriter(&b)
	_ = w.Write(Columns)
	for _, u := range users {
		active := "yes"
		if !u.Active {
			active = "no"
		}
		_ = w.Write([]string{u.Email, u.Name, u.Department, u.Title, byID[u.ManagerID], u.Phone, active})
	}
	w.Flush()
	return b.Bytes()
}
