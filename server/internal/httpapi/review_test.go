package httpapi

import (
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

func (e *env) bearer(method, path, tok string) (int, string) {
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := e.f.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
	if err != nil {
		e.t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// The tray app's token sits in a file on the PC, so it must only read alerts.
func TestDesktopTokenIsAlertsOnly(t *testing.T) {
	e := setup(t)
	admin := e.login("jmodell@busseinc.com")
	_, tok := e.do("POST", "/api/v1/me/desktop-token", "", admin)
	dt := tok["token"].(string)
	if code, _ := e.bearer("GET", "/api/v1/me/alerts", dt); code != 200 {
		t.Fatalf("alerts %d", code)
	}
	for _, x := range [][2]string{{"GET", "/api/v1/me"}, {"GET", "/api/v1/tickets"}, {"GET", "/api/v1/admin/users"}, {"POST", "/api/v1/me/desktop-token"}, {"PUT", "/api/v1/admin/settings"}, {"GET", "/api/v1/stream"}} {
		if code, body := e.bearer(x[0], x[1], dt); code != 403 {
			t.Fatalf("%s %s with desktop token = %d %s", x[0], x[1], code, body)
		}
	}
	// admin can see and end the person's sign-ins
	_, me := e.do("GET", "/api/v1/me", "", admin)
	uid := me["user"].(map[string]any)["id"].(string)
	_, list := e.doList("/api/v1/admin/users/"+uid+"/sessions", admin)
	if len(list) != 2 {
		t.Fatalf("sessions %v", list)
	}
	_, out := e.do("POST", "/api/v1/admin/users/"+uid+"/sign-out", "", admin)
	if out["signedOut"].(float64) != 2 {
		t.Fatalf("sign-out %v", out)
	}
	if code, _ := e.bearer("GET", "/api/v1/me/alerts", dt); code != 401 {
		t.Fatalf("token still works: %d", code)
	}
}

// Two responders tapping Accept at once: exactly one gets it.
func TestConcurrentAcceptOnlyOneWins(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	admin := e.login("jmodell@busseinc.com")
	kiosk := e.kiosk(admin)
	var cookies []string
	for _, n := range []string{"a", "b", "c", "d"} {
		_ = e.a.Store.Users.Put(ctx, model.User{ID: "u-" + n, Email: n + "@busseinc.com", Name: n, Active: true, Roles: []string{model.RoleResponder}})
		cookies = append(cookies, e.login(n+"@busseinc.com"))
	}
	_, tk := e.do("POST", "/api/v1/tickets", `{"stationId":"cnv1","queueId":"parts","reason":"Missing parts"}`, kiosk)
	id := tk["id"].(string)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for _, c := range cookies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, _ := e.do("POST", "/api/v1/tickets/"+id+"/actions", `{"action":"accept"}`, c)
			if resp.StatusCode == 200 {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d accepts succeeded, want 1", ok)
	}
	// and a double-tapped request button makes one request, not two
	wg = sync.WaitGroup{}
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e.do("POST", "/api/v1/tickets", `{"stationId":"cnv1","queueId":"maint","reason":"Jam"}`, kiosk)
		}()
	}
	wg.Wait()
	all, _ := e.a.Store.Tickets.Find(ctx, nil)
	n := 0
	for _, x := range all {
		if x.QueueID == "maint" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d maint requests, want 1", n)
	}
}

// Document events on the live feed must not carry the document.
func TestDocEventsCarryOnlyID(t *testing.T) {
	e := setup(t)
	sub := e.a.Hub.Subscribe("cnv1", "") // what a kiosk gets
	defer e.a.Hub.Unsubscribe(sub)
	admin := e.login("jmodell@busseinc.com")
	_, r := e.do("POST", "/api/v1/admin/doc-routes", `{"name":"R","active":true,"steps":[{"label":"A","approvers":["user:jmodell@busseinc.com"],"mode":"any"}]}`, admin)
	e.do("POST", "/api/v1/docs", `{"title":"Confidential deviation","routeId":"`+r["id"].(string)+`"}`, admin)
	frame := string(<-sub.C)
	if !strings.Contains(frame, "doc.updated") || strings.Contains(frame, "Confidential") {
		t.Fatalf("frame: %s", frame)
	}
}
