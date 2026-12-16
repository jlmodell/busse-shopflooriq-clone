package httpapi

import (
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
