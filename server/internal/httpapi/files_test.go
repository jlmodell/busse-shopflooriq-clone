package httpapi

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
)

func (e *env) upload(path, name string, data []byte, cookie string) (*http.Response, []byte) {
	e.t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	fw, _ := w.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = w.Close()
	req := httptest.NewRequest("POST", path, &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: CookieName, Value: cookie})
	}
	resp, err := e.f.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
	if err != nil {
		e.t.Fatal(err)
	}
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func (e *env) raw(path, cookie string) (*http.Response, []byte) {
	req := httptest.NewRequest("GET", path, nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: CookieName, Value: cookie})
	}
	resp, err := e.f.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
	if err != nil {
		e.t.Fatal(err)
	}
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82")

func TestFilesOnRequests(t *testing.T) {
	e := setup(t)
	admin := e.login("jmodell@busseinc.com")
	kiosk := e.kiosk(admin)
	_, tk := e.do("POST", "/api/v1/tickets", `{"stationId":"cnv1","queueId":"parts","reason":"Missing parts"}`, kiosk)
	id := tk["id"].(string)

	// kiosk adds a photo
	resp, body := e.upload("/api/v1/tickets/"+id+"/files", `..\evil/jam "photo".png`, pngBytes, kiosk)
	if resp.StatusCode != 201 || !strings.Contains(string(body), `"type":"image/png"`) {
		t.Fatalf("upload %d %s", resp.StatusCode, body)
	}
	fid := between(string(body), `"files":[{"id":"`, `"`)
	if !strings.Contains(string(body), `"name":"evil_jam _photo_.png"`) && !strings.Contains(string(body), `jam _photo_.png`) {
		t.Fatalf("name not cleaned: %s", body)
	}
	// responder can download it inline with safe headers
	resp, data := e.raw("/api/v1/files/"+fid, admin)
	if resp.StatusCode != 200 || !bytes.Equal(data, pngBytes) || resp.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "inline") {
		t.Fatalf("get %d %v", resp.StatusCode, resp.Header)
	}
	// html disguised as an image is refused
	resp, body = e.upload("/api/v1/tickets/"+id+"/files", "x.png", []byte("<html><script>alert(1)</script>"), kiosk)
	if resp.StatusCode != 415 {
		t.Fatalf("html upload %d %s", resp.StatusCode, body)
	}
	// office doc by extension, served as a download
	resp, body = e.upload("/api/v1/tickets/"+id+"/files", "count.xlsx", []byte("PK\x03\x04 pretend zip"), admin)
	if resp.StatusCode != 201 {
		t.Fatalf("xlsx %d %s", resp.StatusCode, body)
	}
	// not signed in → 401
	if resp, _ := e.raw("/api/v1/files/"+fid, ""); resp.StatusCode != 401 {
		t.Fatalf("anon %d", resp.StatusCode)
	}
}

func between(s, a, b string) string {
	i := strings.Index(s, a)
	if i < 0 {
		return ""
	}
	s = s[i+len(a):]
	return s[:strings.Index(s, b)]
}

func TestDesktopAlertsFollowPushChannel(t *testing.T) {
	e := setup(t)
	admin := e.login("jmodell@busseinc.com")
	kiosk := e.kiosk(admin)
	_ = e.a.Store.Users.Put(t.Context(), model.User{ID: "u-parts", Email: "parts@busseinc.com", Name: "Parts", Active: true})
	parts := e.login("parts@busseinc.com")
	_, tok := e.do("POST", "/api/v1/me/desktop-token", "", parts)
	_, tk := e.do("POST", "/api/v1/tickets", `{"stationId":"cnv1","queueId":"parts","reason":"Missing parts"}`, kiosk)
	id := tk["id"].(string)
	bearer := func() string {
		req := httptest.NewRequest("GET", "/api/v1/me/alerts", nil)
		req.Header.Set("Authorization", "Bearer "+tok["token"].(string))
		resp, _ := e.f.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	// default (legacy-derived) ladder includes push
	waitFor(t, func() bool { return strings.Contains(bearer(), id) })
	// a rung without push leaves Pushed empty: no pop-up
	ctx := t.Context()
	tk2, err := e.a.Store.Tickets.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	tk2.Pushed = nil
	_ = e.a.Store.Tickets.Put(ctx, tk2)
	if strings.Contains(bearer(), id) {
		t.Fatal("alert shown without push")
	}
}

func TestPlantSettings(t *testing.T) {
	e := setup(t)
	admin := e.login("jmodell@busseinc.com")
	_, st := e.do("GET", "/api/v1/settings", "", admin)
	if st["timeZone"] == "" {
		t.Fatalf("default %v", st)
	}
	resp, body := e.do("PUT", "/api/v1/admin/settings", `{"plantName":"Busse","timeZone":"Mars/Base"}`, admin)
	if resp.StatusCode != 400 {
		t.Fatalf("bad tz %d %v", resp.StatusCode, body)
	}
	resp, body = e.do("PUT", "/api/v1/admin/settings", `{"plantName":"Busse","timeZone":"America/Chicago"}`, admin)
	if resp.StatusCode != 200 || body["timeZone"] != "America/Chicago" || e.a.Loc().String() != "America/Chicago" {
		t.Fatalf("save %d %v", resp.StatusCode, body)
	}
}
