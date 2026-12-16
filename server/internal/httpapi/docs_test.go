package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

func TestDocumentRouting(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	for _, u := range []model.User{
		{ID: "u-qa", Email: "qa@busseinc.com", Name: "QA", Active: true},
		{ID: "u-ops", Email: "ops@busseinc.com", Name: "Ops", Active: true},
		{ID: "u-vp", Email: "vp@busseinc.com", Name: "VP", Active: true},
		{ID: "u-sub", Email: "sub@busseinc.com", Name: "Sub", Active: true},
	} {
		_ = e.a.Store.Users.Put(ctx, u)
	}
	admin := e.login("jmodell@busseinc.com")
	resp, route := e.do("POST", "/api/v1/admin/doc-routes", `{"name":"Deviation","active":true,"steps":[
		{"label":"Quality","approvers":["user:qa@busseinc.com"],"mode":"any","remindMins":60,"escalateMins":120,"escalateTo":["user:vp@busseinc.com"]},
		{"label":"Ops","approvers":["user:ops@busseinc.com","user:vp@busseinc.com"],"mode":"all"}]}`, admin)
	if resp.StatusCode != 201 {
		t.Fatalf("route %d %v", resp.StatusCode, route)
	}
	sub, qa, ops, vp := e.login("sub@busseinc.com"), e.login("qa@busseinc.com"), e.login("ops@busseinc.com"), e.login("vp@busseinc.com")

	resp, d := e.do("POST", "/api/v1/docs", `{"title":"Lot 1234 deviation","routeId":"`+route["id"].(string)+`"}`, sub)
	if resp.StatusCode != 201 || d["status"] != "in_review" {
		t.Fatalf("submit %d %v", resp.StatusCode, d)
	}
	id := d["id"].(string)
	// ops can't see it yet, and can't approve
	if resp, _ := e.do("GET", "/api/v1/docs/"+id, "", ops); resp.StatusCode != 403 {
		t.Fatalf("ops early view %d", resp.StatusCode)
	}
	// waiting box for QA
	req, _ := e.do("GET", "/api/v1/docs?box=waiting", "", qa)
	_ = req
	// QA approves → step 2 waits on ops and vp (all)
	resp, d = e.do("POST", "/api/v1/docs/"+id+"/decision", `{"decision":"approve"}`, qa)
	if resp.StatusCode != 200 || d["step"].(float64) != 1 || len(d["waiting"].([]any)) != 2 {
		t.Fatalf("qa approve %d %v", resp.StatusCode, d)
	}
	// reject needs a reason
	if resp, _ := e.do("POST", "/api/v1/docs/"+id+"/decision", `{"decision":"reject"}`, ops); resp.StatusCode != 400 {
		t.Fatalf("reject without note %d", resp.StatusCode)
	}
	_, d = e.do("POST", "/api/v1/docs/"+id+"/decision", `{"decision":"approve"}`, ops)
	if d["status"] != "in_review" {
		t.Fatalf("all-mode moved early %v", d)
	}
	_, d = e.do("POST", "/api/v1/docs/"+id+"/decision", `{"decision":"approve"}`, vp)
	if d["status"] != "approved" {
		t.Fatalf("final %v", d)
	}
	// approved email reached the submitter with a link
	waitFor(t, func() bool {
		for _, m := range e.mail.Sent() {
			if m.To[0] == "sub@busseinc.com" && strings.HasPrefix(m.Subject, "Approved:") && strings.Contains(m.Text, "/docs/"+id) {
				return true
			}
		}
		return false
	})

	// second doc: escalation after 2h adds the VP to step 1
	_, d2 := e.do("POST", "/api/v1/docs", `{"title":"Second","routeId":"`+route["id"].(string)+`"}`, sub)
	id2 := d2["id"].(string)
	e.clock.Add(121 * time.Minute)
	e.a.TickDocs(ctx)
	got, _ := e.a.Store.Docs.Get(ctx, id2)
	if len(got.Waiting) != 2 || got.Escalated != 0 || got.Reminded != 0 {
		t.Fatalf("escalation: %+v", got)
	}
	// VP rejects; submitter can't withdraw after
	_, d2 = e.do("POST", "/api/v1/docs/"+id2+"/decision", `{"decision":"reject","note":"wrong lot"}`, vp)
	if d2["status"] != "rejected" {
		t.Fatalf("reject %v", d2)
	}
	if resp, _ := e.do("POST", "/api/v1/docs/"+id2+"/withdraw", `{}`, sub); resp.StatusCode != 400 {
		t.Fatalf("withdraw closed %d", resp.StatusCode)
	}
}

func TestRunHistory(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	base := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	for i, lot := range []string{"9589R1-2330614-20CS", "9589R1-2330615-20CS", "1234-999-5PCS"} {
		_ = e.a.Store.TimerRuns.Put(ctx, model.TimerRun{ID: lot, TimerID: "t1", TimerName: "Decor 1", StationID: "cnv1", Lot: lot,
			Item: strings.Split(lot, "-")[0], StartedAt: base.Add(time.Duration(i) * time.Hour), Completed: true, Good: i != 2, WorkedSeconds: 600 * (i + 1), WallSeconds: 900, Status: "completed"})
	}
	admin := e.login("jmodell@busseinc.com")
	_, out := e.do("GET", "/api/v1/timer-runs/history?q=9589R1", "", admin)
	sum := out["summary"].(map[string]any)
	if sum["count"].(float64) != 2 || sum["good"].(float64) != 2 || sum["avgWorkedSeconds"].(float64) != 900 {
		t.Fatalf("summary %v", sum)
	}
	runs := out["runs"].([]any)
	if runs[0].(map[string]any)["lot"] != "9589R1-2330615-20CS" {
		t.Fatalf("order %v", runs[0])
	}
	_, out = e.do("GET", "/api/v1/timer-runs/history?from=2026-12-15", "", admin)
	if out["summary"].(map[string]any)["count"].(float64) != 0 {
		t.Fatalf("date filter %v", out["summary"])
	}
	resp, body := e.raw("/api/v1/timer-runs/history?format=csv", admin)
	if resp.StatusCode != 200 || !strings.HasPrefix(string(body), "started,completed,timer") || strings.Count(string(body), "\n") != 4 {
		t.Fatalf("csv %d %s", resp.StatusCode, body)
	}
}

func TestDocRemindersDueAndHandOffs(t *testing.T) {
	e := setup(t) // clock: Tue 2026-12-15 14:00, plant zone UTC in tests
	ctx := t.Context()
	for _, u := range []model.User{
		{ID: "u-qa", Email: "qa@busseinc.com", Name: "QA", Active: true},
		{ID: "u-qa2", Email: "qa2@busseinc.com", Name: "QA Two", Active: true},
		{ID: "u-sub", Email: "sub@busseinc.com", Name: "Sub", Active: true},
	} {
		_ = e.a.Store.Users.Put(ctx, u)
	}
	admin := e.login("jmodell@busseinc.com")
	_, r1 := e.do("POST", "/api/v1/admin/doc-routes", `{"name":"Questionnaire","active":true,"businessHours":true,"steps":[
		{"label":"QA","approvers":["user:qa@busseinc.com"],"mode":"any","remindMins":60,"repeatRemind":true}]}`, admin)
	_, r2 := e.do("POST", "/api/v1/admin/doc-routes", `{"name":"Plain","active":true,"steps":[
		{"label":"QA","approvers":["user:qa@busseinc.com"],"mode":"any"}]}`, admin)
	sub, qa, qa2 := e.login("sub@busseinc.com"), e.login("qa@busseinc.com"), e.login("qa2@busseinc.com")

	// repeating reminders, held outside business hours
	_, a := e.do("POST", "/api/v1/docs", `{"title":"Customer questionnaire","routeId":"`+r1["id"].(string)+`"}`, sub)
	count := func(id string) int { d, _ := e.a.Store.Docs.Get(ctx, id); return d.RemindCount }
	e.clock.Add(61 * time.Minute)
	e.a.TickDocs(ctx)
	e.clock.Add(61 * time.Minute)
	e.a.TickDocs(ctx)
	if n := count(a["id"].(string)); n != 2 {
		t.Fatalf("reminders %d", n)
	}
	e.clock.Add(2 * time.Hour) // 18:02 — after hours
	e.a.TickDocs(ctx)
	if n := count(a["id"].(string)); n != 2 {
		t.Fatalf("reminded after hours: %d", n)
	}

	// due soon, then overdue (route without business hours)
	resp, b := e.do("POST", "/api/v1/docs", `{"title":"Supplier survey","routeId":"`+r2["id"].(string)+`","dueDate":"2026-12-16"}`, sub)
	if resp.StatusCode != 201 {
		t.Fatalf("submit %d %v", resp.StatusCode, b)
	}
	id := b["id"].(string)
	e.a.TickDocs(ctx)
	if d, _ := e.a.Store.Docs.Get(ctx, id); !d.DueSoonSent {
		t.Fatal("no due-soon nudge")
	}
	if resp, _ := e.do("POST", "/api/v1/docs", `{"title":"x","routeId":"`+r2["id"].(string)+`","dueDate":"2026-12-01"}`, sub); resp.StatusCode != 400 {
		t.Fatal("past due date accepted")
	}

	// QA hands it to QA Two, who sends it back; sender resubmits; QA Two approves
	resp, b = e.do("POST", "/api/v1/docs/"+id+"/decision", `{"decision":"delegate","to":"qa2@busseinc.com","note":"you know this supplier"}`, qa)
	if resp.StatusCode != 200 || b["waiting"].([]any)[0] != "qa2@busseinc.com" {
		t.Fatalf("delegate %d %v", resp.StatusCode, b)
	}
	if resp, _ := e.do("POST", "/api/v1/docs/"+id+"/decision", `{"decision":"approve"}`, qa); resp.StatusCode != 403 {
		t.Fatalf("delegator still approving %d", resp.StatusCode)
	}
	_, b = e.do("POST", "/api/v1/docs/"+id+"/decision", `{"decision":"return","note":"section 4 missing"}`, qa2)
	if b["status"] != "changes_requested" {
		t.Fatalf("return %v", b)
	}
	_, inbox := e.doList("/api/v1/docs?box=waiting", sub)
	if len(inbox) != 1 {
		t.Fatalf("sender's waiting box %v", inbox)
	}
	e.clock.Add(24 * time.Hour) // past due while back with the sender
	e.a.TickDocs(ctx)
	if d, _ := e.a.Store.Docs.Get(ctx, id); d.LastOverdue.IsZero() {
		t.Fatal("no overdue nudge")
	}
	sub, qa = e.login("sub@busseinc.com"), e.login("qa@busseinc.com") // test sessions are short
	_, b = e.do("POST", "/api/v1/docs/"+id+"/decision", `{"decision":"resubmit","note":"added section 4"}`, sub)
	if b["status"] != "in_review" || b["step"].(float64) != 0 {
		t.Fatalf("resubmit %v", b)
	}
	_, b = e.do("POST", "/api/v1/docs/"+id+"/decision", `{"decision":"approve"}`, qa)
	if b["status"] != "approved" {
		t.Fatalf("approve after resubmit %v", b)
	}
}

func (e *env) doList(path, cookie string) (*http.Response, []any) {
	resp, body := e.raw(path, cookie)
	var out []any
	_ = json.Unmarshal(body, &out)
	return resp, out
}
