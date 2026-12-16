package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/app"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/hub"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/mail"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/store"
)

type fakeLights struct {
	mu  sync.Mutex
	got map[string]string
}

func (f *fakeLights) Set(_ context.Context, device, _, state string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got[device] = state
	return nil
}

func (f *fakeLights) state(d string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.got[d]
}

type env struct {
	t      *testing.T
	f      *fiber.App
	a      *app.App
	mail   *mail.Capture
	lights *fakeLights
	clock  *testClock
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *testClock) Add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

func setup(t *testing.T) *env {
	t.Helper()
	clock := &testClock{t: time.Date(2026, 12, 15, 14, 0, 0, 0, time.UTC)}
	st := store.NewMemory()
	ctx := context.Background()
	_ = st.Queues.Put(ctx, model.Queue{ID: "parts", Name: "Parts Request", ReasonRequired: true, Reasons: []string{"Missing parts"},
		WaitingWarnAfter: 300, AutoEscalateAfter: 1800, Notify: map[string][]string{"0": {"parts@busseinc.com"}, "1": {"leads@busseinc.com"}}})
	_ = st.Queues.Put(ctx, model.Queue{ID: "maint", Name: "Maintenance Request", ResultRequired: true})
	_ = st.Stations.Put(ctx, model.Station{ID: "cnv1", Name: "CNV1", QueueIDs: []string{"parts", "maint"}, Color: "#2F80ED"})
	_ = st.Andons.Put(ctx, model.Andon{ID: "a1", Name: "Parts_Prep", GoveeDevice: "55:24", GoveeModel: "H6052", QueueIDs: []string{"parts"}})
	_ = st.Users.Put(ctx, model.User{ID: "u-resp", Email: "resp@busseinc.com", Name: "Resp", Active: true, Roles: []string{model.RoleResponder}})
	m := &mail.Capture{}
	lights := &fakeLights{got: map[string]string{}}
	a := &app.App{
		Cfg:   app.Config{EmailDomain: "busseinc.com", AdminEmails: []string{"jmodell@busseinc.com"}, SessionTTL: 24 * time.Hour, KioskTTL: 90 * 24 * time.Hour, PublicURL: "http://sfiq", CodeResendGap: 30 * time.Second},
		Store: st, Mail: m, Hub: hub.New(), Lights: lights, Now: clock.Now,
	}
	return &env{t: t, f: New(a, Options{}), a: a, mail: m, lights: lights, clock: clock}
}

func (e *env) do(method, path, body, cookie string) (*http.Response, map[string]any) {
	e.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: CookieName, Value: cookie})
	}
	resp, err := e.f.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
	if err != nil {
		e.t.Fatal(err)
	}
	var out map[string]any
	b, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(b, &out)
	return resp, out
}

func cookieOf(resp *http.Response) string {
	for _, c := range resp.Cookies() {
		if c.Name == CookieName {
			return c.Value
		}
	}
	return ""
}

var codeRe = regexp.MustCompile(`\b(\d{6})\b`)

func (e *env) login(email string) string {
	e.t.Helper()
	resp, _ := e.do("POST", "/api/v1/auth/code", `{"email":"`+email+`"}`, "")
	if resp.StatusCode != 202 {
		e.t.Fatalf("code status %d", resp.StatusCode)
	}
	last := e.mail.Sent()[len(e.mail.Sent())-1]
	code := codeRe.FindString(last.Subject)
	resp, body := e.do("POST", "/api/v1/auth/verify", `{"email":"`+email+`","code":"`+code+`"}`, "")
	if resp.StatusCode != 200 {
		e.t.Fatalf("verify %d %v", resp.StatusCode, body)
	}
	return cookieOf(resp)
}

func TestLoginFlowAndBootstrapAdmin(t *testing.T) {
	e := setup(t)
	ck := e.login("JModell@BusseInc.com")
	resp, me := e.do("GET", "/api/v1/me", "", ck)
	if resp.StatusCode != 200 {
		t.Fatalf("me %d", resp.StatusCode)
	}
	u := me["user"].(map[string]any)
	if u["email"] != "jmodell@busseinc.com" || u["roles"].([]any)[0] != "admin" {
		t.Fatalf("me = %v", me)
	}
}

func TestLoginRejectsOtherDomainsAndWrongCode(t *testing.T) {
	e := setup(t)
	resp, body := e.do("POST", "/api/v1/auth/code", `{"email":"x@gmail.com"}`, "")
	if resp.StatusCode != 400 || body["error"] != "domain" {
		t.Fatalf("got %d %v", resp.StatusCode, body)
	}
	e.do("POST", "/api/v1/auth/code", `{"email":"resp@busseinc.com"}`, "")
	resp, body = e.do("POST", "/api/v1/auth/verify", `{"email":"resp@busseinc.com","code":"000000x"}`, "")
	if resp.StatusCode != 401 || body["error"] != "mismatch" {
		t.Fatalf("got %d %v", resp.StatusCode, body)
	}
}

func TestUnknownUserGetsNoCodeButSame202(t *testing.T) {
	e := setup(t)
	resp, _ := e.do("POST", "/api/v1/auth/code", `{"email":"stranger@busseinc.com"}`, "")
	if resp.StatusCode != 202 || len(e.mail.Sent()) != 0 {
		t.Fatalf("status %d, sent %d", resp.StatusCode, len(e.mail.Sent()))
	}
}

func TestUnauthenticated(t *testing.T) {
	e := setup(t)
	resp, body := e.do("GET", "/api/v1/tickets", "", "")
	if resp.StatusCode != 401 || body["error"] != "unauthorized" {
		t.Fatalf("got %d %v", resp.StatusCode, body)
	}
}

func (e *env) kiosk(admin string) string {
	e.t.Helper()
	_, pair := e.do("POST", "/api/v1/stations/cnv1/pair", "", admin)
	resp, _ := e.do("POST", "/api/v1/auth/kiosk", `{"code":"`+pair["code"].(string)+`"}`, "")
	if resp.StatusCode != 200 {
		e.t.Fatalf("kiosk redeem %d", resp.StatusCode)
	}
	return cookieOf(resp)
}

func TestKioskTicketLifecycleEscalationAndAndon(t *testing.T) {
	e := setup(t)
	admin := e.login("jmodell@busseinc.com")
	kiosk := e.kiosk(admin)

	// reason required
	resp, body := e.do("POST", "/api/v1/tickets", `{"stationId":"cnv1","queueId":"parts"}`, kiosk)
	if resp.StatusCode != 422 || body["error"] != "reason_required" {
		t.Fatalf("got %d %v", resp.StatusCode, body)
	}
	// kiosk can't raise for another station
	resp, _ = e.do("POST", "/api/v1/tickets", `{"stationId":"other","queueId":"parts","reason":"x"}`, kiosk)
	if resp.StatusCode != 403 {
		t.Fatalf("other station %d", resp.StatusCode)
	}
	resp, tk := e.do("POST", "/api/v1/tickets", `{"stationId":"cnv1","queueId":"parts","reason":"Missing parts"}`, kiosk)
	if resp.StatusCode != 201 || tk["status"] != "waiting" {
		t.Fatalf("create %d %v", resp.StatusCode, tk)
	}
	id := tk["id"].(string)
	// duplicates blocked
	resp, _ = e.do("POST", "/api/v1/tickets", `{"stationId":"cnv1","queueId":"parts","reason":"Missing parts"}`, kiosk)
	if resp.StatusCode != 409 {
		t.Fatalf("dup %d", resp.StatusCode)
	}
	// responder-area light shows the requesting station's color
	waitFor(t, func() bool { return e.lights.state("55:24") == "#2F80ED" })

	// kiosk cannot accept
	resp, _ = e.do("POST", "/api/v1/tickets/"+id+"/actions", `{"action":"accept"}`, kiosk)
	if resp.StatusCode != 403 {
		t.Fatalf("kiosk accept %d", resp.StatusCode)
	}

	// 6 minutes later the tick escalates to level 1 (overdue): leads emailed; light keeps the station color
	e.clock.Add(6 * time.Minute)
	if err := e.a.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		for _, m := range e.mail.Sent() {
			if strings.Contains(m.Subject, "OVERDUE") && m.To[0] == "leads@busseinc.com" {
				return true
			}
		}
		return false
	})
	// 30 minutes: escalated rung -> light stays the station's color (no red override)
	before := e.lights.state("55:24")
	e.clock.Add(25 * time.Minute)
	if err := e.a.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := e.lights.state("55:24"); got != before || got == "#FF0000" {
		t.Fatalf("escalated light = %q, want station color %q", got, before)
	}

	// responder accepts, then completes; andon back to green
	resp_ := e.login("resp@busseinc.com")
	resp, body = e.do("POST", "/api/v1/tickets/"+id+"/actions", `{"action":"start"}`, resp_)
	if resp.StatusCode != 409 || body["error"] != "invalid_transition" {
		t.Fatalf("start before accept: %d %v", resp.StatusCode, body)
	}
	resp, body = e.do("POST", "/api/v1/tickets/"+id+"/actions", `{"action":"accept"}`, resp_)
	if resp.StatusCode != 200 || body["assigneeId"] != "u-resp" {
		t.Fatalf("accept %d %v", resp.StatusCode, body)
	}
	resp, body = e.do("POST", "/api/v1/tickets/"+id+"/actions", `{"action":"complete","result":"delivered"}`, resp_)
	if resp.StatusCode != 200 || body["status"] != "completed" {
		t.Fatalf("complete %d %v", resp.StatusCode, body)
	}
	waitFor(t, func() bool { return e.lights.state("55:24") == "off" })

	// events recorded for reporting
	evs, _ := e.a.Store.TicketEvents.Find(context.Background(), store.Filter{"ticketId": {id}})
	if len(evs) != 5 { // create, escalate x2, accept, complete
		t.Fatalf("events = %d", len(evs))
	}
}

func TestUserNamesHidesEmails(t *testing.T) {
	e := setup(t)
	ck := e.login("resp@busseinc.com")
	req := httptest.NewRequest("GET", "/api/v1/users", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: ck})
	resp, _ := e.f.Test(req, fiber.TestConfig{Timeout: 0})
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || strings.Contains(string(b), "@") || !strings.Contains(string(b), `"name":"Resp"`) {
		t.Fatalf("users %d %s", resp.StatusCode, b)
	}
}

func TestChannelsAndResponders(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	_ = e.a.Store.Channels.Put(ctx, model.Channel{ID: "ch1", Name: "CNV1", Body: "Use the buttons", StationIDs: []string{"cnv1"}})
	_ = e.a.Store.Channels.Put(ctx, model.Channel{ID: "ch2", Name: "Other", Body: "x", StationIDs: []string{"pad1"}})
	admin := e.login("jmodell@busseinc.com")
	kiosk := e.kiosk(admin)
	get := func(path, ck string) (int, string) {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: CookieName, Value: ck})
		resp, _ := e.f.Test(req, fiber.TestConfig{Timeout: 0})
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	// kiosk sees only its own station's channel even if it asks for another
	code, body := get("/api/v1/channels?station=pad1", kiosk)
	if code != 200 || !strings.Contains(body, "Use the buttons") || strings.Contains(body, `"Other"`) {
		t.Fatalf("channels %d %s", code, body)
	}
	// responders: resp@ isn't assigned to parts yet -> empty; assign + go online
	u, _ := e.a.Store.Users.Get(ctx, "u-resp")
	u.QueueIDs = []string{"parts"}
	_ = e.a.Store.Users.Put(ctx, u)
	code, body = get("/api/v1/queues/parts/responders", kiosk)
	if code != 200 || !strings.Contains(body, `"name":"Resp","online":false`) || strings.Contains(body, "@") {
		t.Fatalf("responders %d %s", code, body)
	}
	rck := e.login("resp@busseinc.com")
	e.do("POST", "/api/v1/queues/parts/presence", `{"online":true}`, rck)
	_, body = get("/api/v1/queues/parts/responders", kiosk)
	if !strings.Contains(body, `"online":true`) {
		t.Fatalf("after presence %s", body)
	}
}

func TestAuditLog(t *testing.T) {
	e := setup(t)
	admin := e.login("jmodell@busseinc.com")
	_, q := e.do("POST", "/api/v1/admin/queues", `{"name":"Box Request","waitingWarnAfter":600}`, admin)
	id := q["id"].(string)
	created := q["createdAt"].(string)
	e.clock.Add(time.Minute)
	_, q2 := e.do("PUT", "/api/v1/admin/queues/"+id, `{"name":"Box Request","waitingWarnAfter":300}`, admin)
	if q2["createdAt"] != created {
		t.Fatalf("PUT lost createdAt: %v vs %v", q2["createdAt"], created)
	}
	e.clock.Add(time.Minute)
	e.do("DELETE", "/api/v1/admin/queues/"+id, "", admin)

	req := httptest.NewRequest("GET", "/api/v1/admin/audit?collection=queues&id="+id, nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: admin})
	resp, _ := e.f.Test(req, fiber.TestConfig{Timeout: 0})
	var entries []map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&entries)
	if len(entries) != 3 {
		t.Fatalf("entries = %d %v", len(entries), entries)
	}
	if entries[0]["action"] != "delete" || entries[2]["action"] != "create" || entries[0]["actorEmail"] != "jmodell@busseinc.com" {
		t.Fatalf("order/actor wrong: %v", entries)
	}
	ch := entries[1]["changed"].([]any)
	if entries[1]["action"] != "update" || len(ch) != 1 || ch[0] != "waitingWarnAfter" {
		t.Fatalf("update diff = %v", entries[1]["changed"])
	}
	// non-admins can't read it
	rck := e.login("resp@busseinc.com")
	req = httptest.NewRequest("GET", "/api/v1/admin/audit", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: rck})
	resp, _ = e.f.Test(req, fiber.TestConfig{Timeout: 0})
	if resp.StatusCode != 403 {
		t.Fatalf("responder audit %d", resp.StatusCode)
	}
}

func TestTimerRunsFromKiosk(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	_ = e.a.Store.Timers.Put(ctx, model.Timer{ID: "t1", Name: "Hand Labor Stopwatch", StationIDs: []string{"cnv1"}, Active: true, NotGoodReasons: []string{"Seal failure"}})
	admin := e.login("jmodell@busseinc.com")
	kiosk := e.kiosk(admin)

	resp, run := e.do("POST", "/api/v1/timer-runs", `{"timerId":"t1","stationId":"cnv1","lot":"9589r1-2330614-20cs"}`, kiosk)
	if resp.StatusCode != 201 || run["item"] != "9589R1" || run["status"] != "running" {
		t.Fatalf("start %d %v", resp.StatusCode, run)
	}
	id := run["id"].(string)
	resp, body := e.do("POST", "/api/v1/timer-runs", `{"timerId":"t1","stationId":"cnv1","lot":"x"}`, kiosk)
	if resp.StatusCode != 409 || body["error"] != "timer_busy" {
		t.Fatalf("second run %d %v", resp.StatusCode, body)
	}
	e.clock.Add(30 * time.Minute)
	resp, body = e.do("POST", "/api/v1/timer-runs/"+id+"/actions", `{"action":"complete","good":false}`, kiosk)
	if resp.StatusCode != 422 || body["error"] != "reason_required" {
		t.Fatalf("not good w/o reason %d %v", resp.StatusCode, body)
	}
	resp, body = e.do("POST", "/api/v1/timer-runs/"+id+"/actions", `{"action":"complete","good":false,"reason":"Seal failure"}`, kiosk)
	if resp.StatusCode != 200 || body["status"] != "completed" || body["notGoodReason"] != "Seal failure" || body["workedSeconds"].(float64) != 1800 {
		t.Fatalf("complete %d %v", resp.StatusCode, body)
	}
	req := httptest.NewRequest("GET", "/api/v1/timer-runs", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: kiosk})
	r2, _ := e.f.Test(req, fiber.TestConfig{Timeout: 0})
	b, _ := io.ReadAll(r2.Body)
	if string(b) != "[]" {
		t.Fatalf("open runs after complete = %s", b)
	}
}

func TestPeopleImportAndGroups(t *testing.T) {
	e := setup(t)
	admin := e.login("jmodell@busseinc.com")
	csv := "email,name,department,title,manager_email\nresp@busseinc.com,Resp R,Warehouse,Picker,boss@busseinc.com\nboss@busseinc.com,Boss,Warehouse,Warehouse Manager,\n"
	req := httptest.NewRequest("POST", "/api/v1/admin/people/import?dry=true", strings.NewReader(csv))
	req.AddCookie(&http.Cookie{Name: CookieName, Value: admin})
	resp, _ := e.f.Test(req, fiber.TestConfig{Timeout: 0})
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != 200 || out["added"].(float64) != 1 || out["updated"].(float64) != 1 {
		t.Fatalf("dry %d %v", resp.StatusCode, out)
	}
	if u, _ := e.a.Store.Users.Get(context.Background(), "u-resp"); u.Department != "" {
		t.Fatal("dry run saved")
	}
	req = httptest.NewRequest("POST", "/api/v1/admin/people/import", strings.NewReader(csv))
	req.AddCookie(&http.Cookie{Name: CookieName, Value: admin})
	resp, _ = e.f.Test(req, fiber.TestConfig{Timeout: 0})
	if resp.StatusCode != 200 {
		t.Fatalf("import %d", resp.StatusCode)
	}
	u, _ := e.a.Store.Users.Get(context.Background(), "u-resp")
	if u.Department != "Warehouse" || u.ManagerID == "" || u.Roles[0] != "responder" {
		t.Fatalf("resp after import = %+v", u)
	}
	resp2, g := e.do("POST", "/api/v1/admin/groups", `{"name":"Warehouse","memberIds":["u-resp"],"strategy":"first-available"}`, admin)
	if resp2.StatusCode != 201 || g["strategy"] != "first-available" {
		t.Fatalf("group %d %v", resp2.StatusCode, g)
	}
}

func TestFlowYAMLRoundTripSaveAndSimulate(t *testing.T) {
	e := setup(t)
	admin := e.login("jmodell@busseinc.com")
	ctx := context.Background()
	_ = e.a.Store.Groups.Put(ctx, model.Group{ID: "g1", Name: "Parts", MemberIDs: []string{"u-resp"}})
	_ = e.a.Store.Stations.Put(ctx, model.Station{ID: "pad1", Name: "Pad Print 1", QueueIDs: []string{"maint"}, Color: "#27AE60"})

	put := func(path, body string) (int, map[string]any) {
		req := httptest.NewRequest("PUT", path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: CookieName, Value: admin})
		resp, _ := e.f.Test(req, fiber.TestConfig{Timeout: 0})
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	bad := "name: Parts Request\nstations: [Pad Prnt 1]\nladder:\n  - at: 0m\n    notify: [group:Partz]\n"
	code, out := put("/api/v1/admin/flows/parts", bad)
	if code != 422 || len(out["problems"].([]any)) != 2 {
		t.Fatalf("bad flow %d %v", code, out)
	}
	good := "name: Parts Request\nstations: [CNV1, Pad Print 1]\nrequire: {reason: true, result: false}\nladder:\n  - at: 0m\n    notify: [group:Parts]\n  - at: 20m\n    label: Lead\n    notify: [email:lead@busseinc.com]\n    andon: red\n"
	code, out = put("/api/v1/admin/flows/parts?dry=true", good)
	if code != 200 || out["ok"] != true {
		t.Fatalf("dry %d %v", code, out)
	}
	code, out = put("/api/v1/admin/flows/parts", good)
	if code != 200 {
		t.Fatalf("save %d %v", code, out)
	}
	pad, _ := e.a.Store.Stations.Get(ctx, "pad1")
	if !slices.Contains(pad.QueueIDs, "parts") {
		t.Fatalf("Pad Print 1 didn't get the Parts button: %v", pad.QueueIDs)
	}
	q, _ := e.a.Store.Queues.Get(ctx, "parts")
	if len(q.Ladder) != 2 || q.Ladder[1].At != 1200 {
		t.Fatalf("ladder = %+v", q.Ladder)
	}
	// export as YAML
	req := httptest.NewRequest("GET", "/api/v1/admin/flows/parts/yaml", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: admin})
	resp, _ := e.f.Test(req, fiber.TestConfig{Timeout: 0})
	y, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(y), "group:Parts") || !strings.Contains(string(y), "at: 20m") {
		t.Fatalf("yaml:\n%s", y)
	}
	// simulate the saved text for Pad Print 1
	req = httptest.NewRequest("POST", "/api/v1/admin/flows/simulate?station=pad1", strings.NewReader(string(y)))
	req.AddCookie(&http.Cookie{Name: CookieName, Value: admin})
	resp, _ = e.f.Test(req, fiber.TestConfig{Timeout: 0})
	var sim struct {
		Timeline []struct {
			Reaches []string
			Light   string
		}
	}
	_ = json.NewDecoder(resp.Body).Decode(&sim)
	if len(sim.Timeline) != 2 || sim.Timeline[0].Light != "#27AE60" || sim.Timeline[1].Light != "#27AE60" || !strings.Contains(sim.Timeline[0].Reaches[0], "Resp") {
		t.Fatalf("sim = %+v", sim)
	}
}

func TestOneTapAcceptAndStatus(t *testing.T) {
	e := setup(t)
	e.a.Cfg.Secret = []byte("test-secret")
	admin := e.login("jmodell@busseinc.com")
	kiosk := e.kiosk(admin)
	_, tk := e.do("POST", "/api/v1/tickets", `{"stationId":"cnv1","queueId":"parts","reason":"Missing parts"}`, kiosk)
	id := tk["id"].(string)
	// the alert email carries a one-tap link for its recipient
	var link string
	waitFor(t, func() bool {
		for _, m := range e.mail.Sent() {
			if m.To[0] == "parts@busseinc.com" && strings.Contains(m.Text, "/act/") {
				link = m.Text[strings.Index(m.Text, "/act/")+5:]
				link = link[:strings.IndexAny(link, "\n")]
				return true
			}
		}
		return false
	})
	resp, v := e.do("GET", "/api/v1/act/"+link, "", "")
	if resp.StatusCode != 200 || v["station"] != "CNV1" || v["open"] != true {
		t.Fatalf("view %d %v", resp.StatusCode, v)
	}
	resp, v = e.do("POST", "/api/v1/act/"+link, `{"action":"onmyway"}`, "")
	if resp.StatusCode != 200 || v["status"] != "accepted" {
		t.Fatalf("accept %d %v", resp.StatusCode, v)
	}
	got, _ := e.a.Store.Tickets.Get(context.Background(), id)
	if got.AssigneeID != "email:parts@busseinc.com" {
		t.Fatalf("assignee = %q", got.AssigneeID)
	}
	// a second person's link now says it's taken
	other := e.a.ActLink(id, "leads@busseinc.com")
	tok := other[strings.Index(other, "/act/")+5:]
	resp, v = e.do("POST", "/api/v1/act/"+tok, `{"action":"accept"}`, "")
	if resp.StatusCode != 409 || v["error"] != "taken" {
		t.Fatalf("second accept %d %v", resp.StatusCode, v)
	}
	// forged link rejected
	resp, _ = e.do("GET", "/api/v1/act/"+tok+"x", "", "")
	if resp.StatusCode != 401 {
		t.Fatalf("forged %d", resp.StatusCode)
	}
	// status bar
	req := httptest.NewRequest("GET", "/api/v1/status", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: kiosk})
	r2, _ := e.f.Test(req, fiber.TestConfig{Timeout: 0})
	var st struct {
		Working []map[string]any
		Waiting []map[string]any
	}
	_ = json.NewDecoder(r2.Body).Decode(&st)
	if len(st.Working) != 1 || st.Working[0]["person"] != "parts@busseinc.com" || st.Working[0]["station"] != "CNV1" || len(st.Waiting) != 0 {
		t.Fatalf("status = %+v", st)
	}
}

func TestAdminOnly(t *testing.T) {
	e := setup(t)
	ck := e.login("resp@busseinc.com")
	resp, _ := e.do("GET", "/api/v1/admin/queues", "", ck)
	if resp.StatusCode != 403 {
		t.Fatalf("responder admin access %d", resp.StatusCode)
	}
	admin := e.login("jmodell@busseinc.com")
	resp, q := e.do("POST", "/api/v1/admin/queues", `{"name":"Box Request","waitingWarnAfter":600}`, admin)
	if resp.StatusCode != 201 || q["id"] == "" || q["name"] != "Box Request" {
		t.Fatalf("create queue %d %v", resp.StatusCode, q)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met")
}
