package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/activity"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

func TestDiscordActivityLog(t *testing.T) {
	e := setup(t)
	var mu sync.Mutex
	var titles []string
	var colors []float64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m struct {
			Embeds []struct {
				Title string  `json:"title"`
				Color float64 `json:"color"`
			} `json:"embeds"`
		}
		_ = json.Unmarshal(b, &m)
		mu.Lock()
		titles = append(titles, m.Embeds[0].Title)
		colors = append(colors, m.Embeds[0].Color)
		mu.Unlock()
		w.WriteHeader(204)
	}))
	defer srv.Close()
	e.a.Cfg.ActivityWebhook = srv.URL
	e.a.Activity = activity.New(e.a.ActivityURL)
	st, _ := e.a.Store.Stations.Get(t.Context(), "cnv1")
	st.Color = "#2E7D32"
	_ = e.a.Store.Stations.Put(t.Context(), st)

	if err := e.a.AnnounceUp("test"); err != nil {
		t.Fatal(err)
	}
	admin := e.login("jmodell@busseinc.com")
	kiosk := e.kiosk(admin)
	_, tk := e.do("POST", "/api/v1/tickets", `{"stationId":"cnv1","queueId":"parts","reason":"Missing parts"}`, kiosk)
	id := tk["id"].(string)
	e.do("POST", "/api/v1/tickets/"+id+"/actions", `{"action":"accept"}`, admin)
	e.do("POST", "/api/v1/tickets/"+id+"/actions", `{"action":"complete","result":"Part Request Fulfilled"}`, admin)

	waitFor(t, func() bool { mu.Lock(); defer mu.Unlock(); return len(titles) >= 4 })
	mu.Lock()
	defer mu.Unlock()
	all := strings.Join(titles, "\n")
	for _, want := range []string{"🟢 Shop Floor server started", "🔔 ", "✋ ", "✅ Done"} {
		if !strings.Contains(all, want) {
			t.Fatalf("missing %q in\n%s", want, all)
		}
	}
	if colors[1] != 0x2E7D32 {
		t.Fatalf("station color not used: %v", colors)
	}
	// the webhook URL is never sent to browsers
	_, s := e.do("GET", "/api/v1/settings", "", admin)
	if s["activityWebhook"] != nil || s["activityWebhookSet"] != true {
		t.Fatalf("settings leak/flag: %v", s)
	}
}

func TestTestNotification(t *testing.T) {
	e := setup(t)
	_ = e.a.Store.Users.Put(t.Context(), model.User{ID: "u-r", Email: "r@busseinc.com", Name: "Resp", Active: true})
	admin := e.login("jmodell@busseinc.com")
	resp, out := e.do("POST", "/api/v1/admin/test-notify", `{"userId":"u-r","channels":["email","desktop","sms"],"message":"hello"}`, admin)
	if resp.StatusCode != 200 {
		t.Fatalf("%d %v", resp.StatusCode, out)
	}
	res := out["results"].([]any)
	if res[0].(map[string]any)["ok"] != true || res[1].(map[string]any)["ok"] != false || res[2].(map[string]any)["ok"] != false {
		t.Fatalf("results %v", res)
	}
	waitFor(t, func() bool {
		for _, m := range e.mail.Sent() {
			if m.To[0] == "r@busseinc.com" && strings.HasPrefix(m.Subject, "[Test]") {
				return true
			}
		}
		return false
	})
	// the test pop-up shows in their alerts feed
	r := e.login("r@busseinc.com")
	_, tok := e.do("POST", "/api/v1/me/desktop-token", "", r)
	req := httptest.NewRequest("GET", "/api/v1/me/alerts", nil)
	req.Header.Set("Authorization", "Bearer "+tok["token"].(string))
	hr, _ := e.f.Test(req)
	b, _ := io.ReadAll(hr.Body)
	if !strings.Contains(string(b), `"kind":"test"`) || !strings.Contains(string(b), "hello") {
		t.Fatalf("alerts %s", b)
	}
	// non-admins can't
	if resp, _ := e.do("POST", "/api/v1/admin/test-notify", `{"userId":"u-r","channels":["email"]}`, r); resp.StatusCode != 403 {
		t.Fatalf("non-admin %d", resp.StatusCode)
	}
}
