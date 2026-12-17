// Package httpapi exposes the app over HTTP with Fiber v3. Routes follow
// NOTES §4; error bodies are {"error": code, "message": text}.
package httpapi

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/app"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/auth"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/flow"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/flowdoc"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/hub"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/people"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/store"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/timerrun"
)

const CookieName = "sfiq_session"

type Options struct {
	SecureCookies bool
}

type Server struct {
	App  *app.App
	Opts Options
}

// New builds the Fiber app.
func New(a *app.App, opts Options) *fiber.App {
	s := &Server{App: a, Opts: opts}
	f := fiber.New(fiber.Config{ErrorHandler: errorHandler, AppName: "sfiq", Immutable: true, BodyLimit: 20 << 20}) // Immutable: fasthttp reuses Params/Query buffers otherwise

	f.Get("/healthz", s.health)

	v1 := f.Group("/api/v1")
	v1.Post("/auth/code", s.requestCode)
	v1.Post("/auth/verify", s.verify)
	v1.Post("/auth/kiosk", s.redeemPairing)
	// one-tap links from alerts (no sign-in; the token is the credential)
	v1.Get("/act/:token", s.actView)
	v1.Post("/act/:token", s.actDo)

	// Note: Group("", mw) would apply mw to every later /api/v1 route, so
	// auth and admin checks are attached per route instead.
	authd := routeMW{v1, []fiber.Handler{s.requireAuth}}
	authd.Post("/auth/logout", s.logout)
	authd.Get("/me", s.me)
	authd.Get("/queues", list(func(st *store.Store) store.Repo[model.Queue] { return st.Queues }, s))
	authd.Get("/stations", list(func(st *store.Store) store.Repo[model.Station] { return st.Stations }, s))
	authd.Get("/andons", list(func(st *store.Store) store.Repo[model.Andon] { return st.Andons }, s))
	authd.Get("/timers", s.listTimers)
	authd.Get("/timer-runs", s.openRuns)
	authd.Get("/timer-runs/history", s.runHistory)
	authd.Post("/timer-runs", s.startRun)
	authd.Post("/timer-runs/:id/actions", s.actRun)
	authd.Get("/groups", list(func(st *store.Store) store.Repo[model.Group] { return st.Groups }, s))
	authd.Get("/lines", list(func(st *store.Store) store.Repo[model.Line] { return st.Lines }, s))
	authd.Get("/channels", s.listChannels)
	authd.Get("/queues/:id/responders", s.responders)
	authd.Get("/shifts", list(func(st *store.Store) store.Repo[model.Shift] { return st.Shifts }, s))
	authd.Get("/calendars", list(func(st *store.Store) store.Repo[model.BreakCalendar] { return st.Calendars }, s))
	authd.Get("/users", s.listUserNames)
	authd.Get("/status", s.status)
	authd.Get("/settings", s.getSettings)
	authd.Get("/doc-routes", s.listDocRoutes)
	authd.Get("/docs", s.listDocs)
	authd.Post("/docs", s.submitDoc)
	authd.Get("/docs/:id", s.getDoc)
	authd.Post("/docs/:id/decision", s.decideDoc)
	authd.Post("/docs/:id/withdraw", s.withdrawDoc)
	authd.Post("/docs/:id/files", s.addDocFile)
	authd.Post("/me/desktop-token", s.desktopToken)
	authd.Get("/me/alerts", s.myAlerts)
	authd.Get("/tickets", s.listTickets)
	authd.Post("/tickets", s.createTicket)
	authd.Post("/tickets/:id/actions", s.act)
	authd.Post("/tickets/:id/files", s.addFile)
	authd.Get("/files/:id", s.getFile)
	authd.Post("/queues/:id/presence", s.presence)
	authd.Get("/stream", s.stream)

	admin := routeMW{v1, []fiber.Handler{s.requireAuth, requireRole(model.RoleAdmin)}}
	admin.Post("/stations/:id/pair", s.pair)
	admin.Post("/andons/:id/test", s.testAndon)
	admin.Get("/admin/audit", s.listAudit)
	admin.Post("/admin/users/:id/login-code", s.issueCode)
	admin.Get("/admin/users/:id/sessions", s.userSessions)
	admin.Post("/admin/users/:id/sign-out", s.signOutUser)
	admin.Get("/admin/people.csv", s.peopleCSV)
	admin.Put("/admin/settings", s.putSettings)
	admin.Post("/admin/settings/test-activity", s.testActivity)
	admin.Post("/admin/test-notify", s.testNotify)
	admin.Post("/admin/doc-routes/check", s.checkDocRoute)
	admin.Get("/admin/flows", s.listFlows)
	admin.Post("/admin/flows/simulate", s.simulateFlow)
	admin.Get("/admin/flows/:id", s.getFlow)
	admin.Get("/admin/flows/:id/yaml", s.getFlowYAML)
	admin.Put("/admin/flows/:id", s.saveFlow)
	admin.Post("/admin/flows", s.saveFlow)
	admin.Post("/admin/people/import", s.peopleImport)
	adminCRUD(admin, "users", func(st *store.Store) store.Repo[model.User] { return st.Users }, s, func(u *model.User) { u.Email = strings.ToLower(strings.TrimSpace(u.Email)) })
	adminCRUD(admin, "queues", func(st *store.Store) store.Repo[model.Queue] { return st.Queues }, s, nil)
	adminCRUD(admin, "stations", func(st *store.Store) store.Repo[model.Station] { return st.Stations }, s, nil)
	adminCRUD(admin, "andons", func(st *store.Store) store.Repo[model.Andon] { return st.Andons }, s, nil)
	adminCRUD(admin, "doc-routes", func(st *store.Store) store.Repo[model.DocRoute] { return st.DocRoutes }, s, nil)
	adminCRUD(admin, "groups", func(st *store.Store) store.Repo[model.Group] { return st.Groups }, s, nil)
	adminCRUD(admin, "lines", func(st *store.Store) store.Repo[model.Line] { return st.Lines }, s, nil)
	adminCRUD(admin, "channels", func(st *store.Store) store.Repo[model.Channel] { return st.Channels }, s, nil)
	adminCRUD(admin, "timers", func(st *store.Store) store.Repo[model.Timer] { return st.Timers }, s, nil)
	adminCRUD(admin, "shifts", func(st *store.Store) store.Repo[model.Shift] { return st.Shifts }, s, nil)
	adminCRUD(admin, "calendars", func(st *store.Store) store.Repo[model.BreakCalendar] { return st.Calendars }, s, nil)
	return f
}

// routeMW registers routes with a fixed middleware chain in front.
type routeMW struct {
	r  fiber.Router
	mw []fiber.Handler
}

func (m routeMW) add(method, path string, h fiber.Handler) {
	hs := append(append([]any{}, anySlice(m.mw[1:])...), h)
	m.r.Add([]string{method}, path, m.mw[0], hs...)
}

func anySlice(hs []fiber.Handler) []any {
	out := make([]any, len(hs))
	for i, h := range hs {
		out[i] = h
	}
	return out
}

func (m routeMW) Get(p string, h fiber.Handler)    { m.add(http.MethodGet, p, h) }
func (m routeMW) Post(p string, h fiber.Handler)   { m.add(http.MethodPost, p, h) }
func (m routeMW) Put(p string, h fiber.Handler)    { m.add(http.MethodPut, p, h) }
func (m routeMW) Delete(p string, h fiber.Handler) { m.add(http.MethodDelete, p, h) }

// health: 200 when storage answers and the scheduler ticked recently (or
// hasn't had time to yet); 503 otherwise. Safe for uptime monitors.
func (s *Server) health(c fiber.Ctx) error {
	out := fiber.Map{"ok": true}
	if _, err := s.App.Store.Queues.Find(c.Context(), store.Filter{"_id": {"__healthcheck__"}}); err != nil {
		out["ok"], out["storage"] = false, "error"
	}
	last, tickErr := s.App.Health()
	if !last.IsZero() {
		age := s.App.Now().Sub(last)
		out["lastTick"] = last
		if age > 2*time.Minute {
			out["ok"], out["scheduler"] = false, fmt.Sprintf("no tick for %s", age.Round(time.Second))
		}
	}
	if tickErr != "" {
		out["ok"], out["scheduler"] = false, "last tick failed"
	}
	if out["ok"] == false {
		return c.Status(http.StatusServiceUnavailable).JSON(out)
	}
	return c.JSON(out)
}

// ---------- errors ----------

type apiError struct {
	status  int
	code    string
	message string
}

func (e apiError) Error() string { return e.message }

func errorHandler(c fiber.Ctx, err error) error {
	status, code := http.StatusInternalServerError, "internal"
	var ae apiError
	var fe *fiber.Error
	switch {
	case errors.As(err, &ae):
		status, code = ae.status, ae.code
	case errors.As(err, &fe):
		status, code = fe.Code, strings.ReplaceAll(strings.ToLower(http.StatusText(fe.Code)), " ", "_")
	case errors.Is(err, auth.ErrBadEmail):
		status, code = 400, "bad_email"
	case errors.Is(err, auth.ErrDomain):
		status, code = 400, "domain"
	case errors.Is(err, auth.ErrExpired):
		status, code = 401, "expired"
	case errors.Is(err, auth.ErrUsed):
		status, code = 401, "used"
	case errors.Is(err, auth.ErrMismatch):
		status, code = 401, "mismatch"
	case errors.Is(err, auth.ErrTooMany):
		status, code = 429, "too_many"
	case errors.Is(err, app.ErrMailDown):
		status, code = 503, "email_unavailable"
	case errors.Is(err, app.ErrSlowDown):
		status, code = 429, "slow_down"
	case errors.Is(err, app.ErrUnauthorized):
		status, code = 401, "unauthorized"
	case errors.Is(err, app.ErrForbidden):
		status, code = 403, "forbidden"
	case errors.Is(err, store.ErrNotFound):
		status, code = 404, "not_found"
	case errors.Is(err, app.ErrDuplicate):
		status, code = 409, "duplicate"
	case errors.Is(err, ticket.ErrInvalidTransition):
		status, code = 409, "invalid_transition"
	case errors.Is(err, ticket.ErrResultRequired):
		status, code = 422, "result_required"
	case errors.Is(err, ticket.ErrReasonRequired):
		status, code = 422, "reason_required"
	case errors.Is(err, ticket.ErrCancelNotAllowed):
		status, code = 422, "cancel_not_allowed"
	case errors.Is(err, app.ErrFileTooBig):
		status, code = 413, "file_too_big"
	case errors.Is(err, app.ErrFileType):
		status, code = 415, "file_type"
	case errors.Is(err, app.ErrTooManyFiles):
		status, code = 422, "too_many_files"
	case errors.Is(err, app.ErrTaken):
		status, code = 409, "taken"
	case errors.Is(err, app.ErrTimerBusy):
		status, code = 409, "timer_busy"
	case errors.Is(err, timerrun.ErrInvalid):
		status, code = 409, "invalid_transition"
	case errors.Is(err, timerrun.ErrReasonRequired):
		status, code = 422, "reason_required"
	case errors.Is(err, timerrun.ErrLotRequired):
		status, code = 422, "lot_required"
	case errors.Is(err, app.ErrInvalid):
		status, code = 400, "invalid"
	}
	msg := err.Error()
	if status >= 500 && code != "email_unavailable" {
		slog.Error("request failed", "method", c.Method(), "path", c.Path(), "err", err)
		msg = "internal error"
	} else {
		slog.Info("request rejected", "method", c.Method(), "path", c.Path(), "status", status, "code", code)
	}
	return c.Status(status).JSON(fiber.Map{"error": code, "message": msg})
}

func badRequest(msg string) error { return apiError{400, "invalid", msg} }

// ---------- auth middleware ----------

func principal(c fiber.Ctx) app.Principal {
	p, _ := c.Locals("principal").(app.Principal)
	return p
}

func (s *Server) requireAuth(c fiber.Ctx) error {
	tok := c.Cookies(CookieName)
	if h := c.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		tok = strings.TrimPrefix(h, "Bearer ") // desktop app
	}
	p, err := s.App.Authenticate(c.Context(), tok)
	if err != nil {
		return err
	}
	// Tray-app tokens can only read alerts. Older tokens (issued before
	// scopes existed) are recognized by their user agent.
	if p.Scope == model.ScopeDesktop && !(c.Method() == http.MethodGet && c.Path() == "/api/v1/me/alerts") {
		return app.ErrForbidden
	}
	c.Locals("principal", p)
	return c.Next()
}

func requireRole(role string) fiber.Handler {
	return func(c fiber.Ctx) error {
		if !principal(c).Has(role) {
			return app.ErrForbidden
		}
		return c.Next()
	}
}

func (s *Server) setCookie(c fiber.Ctx, tok string, ttl time.Duration) {
	c.Cookie(&fiber.Cookie{Name: CookieName, Value: tok, Path: "/", HTTPOnly: true, Secure: s.Opts.SecureCookies, SameSite: "Lax", Expires: time.Now().Add(ttl)})
}

// ---------- handlers ----------

func (s *Server) requestCode(c fiber.Ctx) error {
	var in struct {
		Email string `json:"email"`
	}
	if err := c.Bind().JSON(&in); err != nil {
		return badRequest("body must be JSON {email}")
	}
	if err := s.App.RequestCode(c.Context(), in.Email); err != nil {
		return err
	}
	return c.SendStatus(http.StatusAccepted)
}

func (s *Server) verify(c fiber.Ctx) error {
	var in struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := c.Bind().JSON(&in); err != nil {
		return badRequest("body must be JSON {email, code}")
	}
	tok, u, err := s.App.VerifyCode(c.Context(), in.Email, in.Code, c.Get("User-Agent"))
	if err != nil {
		return err
	}
	s.setCookie(c, tok, s.App.Cfg.SessionTTL)
	return c.JSON(u)
}

func (s *Server) redeemPairing(c fiber.Ctx) error {
	var in struct {
		Code string `json:"code"`
	}
	if err := c.Bind().JSON(&in); err != nil {
		return badRequest("body must be JSON {code}")
	}
	tok, stationID, err := s.App.RedeemPairing(c.Context(), in.Code, c.Get("User-Agent"))
	if err != nil {
		return err
	}
	s.setCookie(c, tok, s.App.Cfg.KioskTTL)
	return c.JSON(fiber.Map{"stationId": stationID})
}

func (s *Server) logout(c fiber.Ctx) error {
	_ = s.App.Logout(c.Context(), principal(c))
	c.Cookie(&fiber.Cookie{Name: CookieName, Value: "", Path: "/", HTTPOnly: true, Secure: s.Opts.SecureCookies, Expires: time.Unix(0, 0)})
	return c.SendStatus(http.StatusNoContent)
}

func (s *Server) me(c fiber.Ctx) error {
	p := principal(c)
	out := fiber.Map{}
	if p.User != nil {
		out["user"] = p.User
	}
	if p.StationID != "" {
		out["stationId"] = p.StationID
	}
	return c.JSON(out)
}

func list[T store.Doc](repo func(*store.Store) store.Repo[T], s *Server) fiber.Handler {
	return func(c fiber.Ctx) error {
		xs, err := repo(s.App.Store).Find(c.Context(), nil)
		if err != nil {
			return err
		}
		if xs == nil {
			xs = []T{}
		}
		return c.JSON(xs)
	}
}

func (s *Server) listTimers(c fiber.Ctx) error {
	ts, err := s.App.ListTimers(c.Context(), principal(c), c.Query("station"))
	if err != nil {
		return err
	}
	return c.JSON(ts)
}

func (s *Server) openRuns(c fiber.Ctx) error {
	rs, err := s.App.OpenRuns(c.Context(), principal(c), c.Query("station"))
	if err != nil {
		return err
	}
	return c.JSON(rs)
}

func (s *Server) startRun(c fiber.Ctx) error {
	var in app.NewRun
	if err := c.Bind().JSON(&in); err != nil || in.TimerID == "" || in.StationID == "" {
		return badRequest("body must be JSON {timerId, stationId, lot}")
	}
	r, err := s.App.StartRun(c.Context(), principal(c), in)
	if err != nil {
		return err
	}
	return c.Status(http.StatusCreated).JSON(r)
}

func (s *Server) actRun(c fiber.Ctx) error {
	var cmd timerrun.Command
	if err := c.Bind().JSON(&cmd); err != nil || cmd.Action == "" {
		return badRequest("body must be JSON {action, good?, reason?}")
	}
	r, err := s.App.ActOnRun(c.Context(), principal(c), c.Params("id"), cmd)
	if err != nil {
		return err
	}
	return c.JSON(r)
}

// listChannels returns instruction text; ?station= filters (kiosks are forced
// to their own station).
func (s *Server) listChannels(c fiber.Ctx) error {
	p := principal(c)
	station := c.Query("station")
	if p.User == nil {
		station = p.StationID
	}
	f := store.Filter{}
	if station != "" {
		f["stationIds"] = []any{station}
	}
	xs, err := s.App.Store.Channels.Find(c.Context(), f)
	if err != nil {
		return err
	}
	out := make([]fiber.Map, 0, len(xs))
	for _, ch := range xs {
		out = append(out, fiber.Map{"id": ch.ID, "name": ch.Name, "body": ch.Body, "stationIds": ch.StationIDs})
	}
	return c.JSON(out)
}

// responders lists who is assigned to a queue and whether they're on duty
// (no emails, so kiosks may call it).
func (s *Server) responders(c fiber.Ctx) error {
	q, err := s.App.Store.Queues.Get(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	us, err := s.App.Store.Users.Find(c.Context(), store.Filter{"queueIds": {q.ID}})
	if err != nil {
		return err
	}
	online := map[string]bool{}
	for _, id := range q.OnlineUserIDs {
		online[id] = true
	}
	out := make([]fiber.Map, 0, len(us))
	for _, u := range us {
		if u.Active {
			out = append(out, fiber.Map{"id": u.ID, "name": u.Name, "online": online[u.ID]})
		}
	}
	return c.JSON(out)
}

func (s *Server) actView(c fiber.Ctx) error {
	v, err := s.App.ViewByToken(c.Context(), c.Params("token"))
	if err != nil {
		return err
	}
	return c.JSON(v)
}

func (s *Server) actDo(c fiber.Ctx) error {
	var in struct {
		Action string `json:"action"`
	}
	if err := c.Bind().JSON(&in); err != nil {
		return badRequest("body must be JSON {action: accept|onmyway|pass}")
	}
	v, err := s.App.ActByToken(c.Context(), c.Params("token"), in.Action)
	if errors.Is(err, app.ErrTaken) {
		return c.Status(http.StatusConflict).JSON(fiber.Map{"error": "taken", "message": v.Holder + " already accepted this request", "view": v})
	}
	if err != nil {
		return err
	}
	return c.JSON(v)
}

func (s *Server) status(c fiber.Ctx) error {
	working, waiting, err := s.App.Status(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"working": working, "waiting": waiting})
}

// listUserNames returns id+name only, so boards can show who holds a ticket.
func (s *Server) listUserNames(c fiber.Ctx) error {
	us, err := s.App.Store.Users.Find(c.Context(), nil)
	if err != nil {
		return err
	}
	out := make([]fiber.Map, 0, len(us))
	for _, u := range us {
		out = append(out, fiber.Map{"id": u.ID, "name": u.Name})
	}
	return c.JSON(out)
}

func (s *Server) listTickets(c fiber.Ctx) error {
	ts, err := s.App.ListTickets(c.Context(), principal(c), app.TicketQuery{Queue: c.Query("queue"), Station: c.Query("station"), Status: c.Query("status")})
	if err != nil {
		return err
	}
	return c.JSON(ts)
}

func (s *Server) createTicket(c fiber.Ctx) error {
	var in app.NewTicket
	if err := c.Bind().JSON(&in); err != nil || in.StationID == "" || in.QueueID == "" {
		return badRequest("body must be JSON {stationId, queueId, reason?, note?}")
	}
	t, err := s.App.CreateTicket(c.Context(), principal(c), in)
	if err != nil {
		return err
	}
	return c.Status(http.StatusCreated).JSON(t)
}

func (s *Server) act(c fiber.Ctx) error {
	var cmd ticket.Command
	if err := c.Bind().JSON(&cmd); err != nil || cmd.Action == "" {
		return badRequest("body must be JSON {action, ...}")
	}
	t, err := s.App.ActOnTicket(c.Context(), principal(c), c.Params("id"), cmd)
	if err != nil {
		return err
	}
	return c.JSON(t)
}

func (s *Server) presence(c fiber.Ctx) error {
	var in struct {
		Online bool `json:"online"`
	}
	if err := c.Bind().JSON(&in); err != nil {
		return badRequest("body must be JSON {online}")
	}
	q, err := s.App.SetPresence(c.Context(), principal(c), c.Params("id"), in.Online)
	if err != nil {
		return err
	}
	return c.JSON(q)
}

func (s *Server) pair(c fiber.Ctx) error {
	code, exp, err := s.App.CreatePairing(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"code": code, "expiresAt": exp, "url": s.App.Cfg.PublicURL + "/kiosk?pair=" + code})
}

// issueCode is break-glass sign-in for internet outages: an admin reads the
// code to the person. Audited.
func (s *Server) issueCode(c fiber.Ctx) error {
	code, exp, err := s.App.IssueCode(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	s.audit(c, "users", c.Params("id"), "issue_login_code", nil, nil)
	return c.JSON(fiber.Map{"code": code, "expiresAt": exp})
}

// ---------- comms flows (docs/COMMS.md) ----------

func (s *Server) flowEnv(ctx context.Context) (flowdoc.Env, error) {
	var env flowdoc.Env
	var err error
	if env.Stations, err = s.App.Store.Stations.Find(ctx, nil); err != nil {
		return env, err
	}
	sort.Slice(env.Stations, func(i, j int) bool { return env.Stations[i].Order < env.Stations[j].Order })
	if env.Lines, err = s.App.Store.Lines.Find(ctx, nil); err != nil {
		return env, err
	}
	if env.Calendars, err = s.App.Store.Calendars.Find(ctx, nil); err != nil {
		return env, err
	}
	users, err := s.App.Store.Users.Find(ctx, nil)
	if err != nil {
		return env, err
	}
	groups, err := s.App.Store.Groups.Find(ctx, nil)
	if err != nil {
		return env, err
	}
	env.Dir = flow.Directory{Users: users, Groups: groups}
	return env, nil
}

func (s *Server) listFlows(c fiber.Ctx) error {
	qs, err := s.App.Store.Queues.Find(c.Context(), nil)
	if err != nil {
		return err
	}
	env, err := s.flowEnv(c.Context())
	if err != nil {
		return err
	}
	out := make([]fiber.Map, 0, len(qs))
	for _, q := range qs {
		d := flowdoc.FromQueue(q, env)
		out = append(out, fiber.Map{"id": q.ID, "name": q.Name, "color": q.Color, "stations": d.Stations, "rungs": len(d.Ladder)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
	return c.JSON(out)
}

func (s *Server) getFlow(c fiber.Ctx) error {
	q, err := s.App.Store.Queues.Get(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	env, err := s.flowEnv(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(flowdoc.FromQueue(q, env))
}

func (s *Server) getFlowYAML(c fiber.Ctx) error {
	q, err := s.App.Store.Queues.Get(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	env, err := s.flowEnv(c.Context())
	if err != nil {
		return err
	}
	y, err := flowdoc.Marshal(flowdoc.FromQueue(q, env))
	if err != nil {
		return err
	}
	c.Set("Content-Type", "text/yaml; charset=utf-8")
	if c.Query("download") == "true" {
		c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.yaml"`, strings.ReplaceAll(strings.ToLower(q.Name), " ", "-")))
	}
	return c.Send(y)
}

// saveFlow: PUT /admin/flows/:id (update) or POST /admin/flows (create). Body
// is YAML or JSON. ?dry=true validates only. 422 with problems[] when invalid.
func (s *Server) saveFlow(c fiber.Ctx) error {
	d, err := flowdoc.Parse(c.Body())
	if err != nil {
		return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "invalid_flow", "message": err.Error(), "problems": []string{err.Error()}})
	}
	env, err := s.flowEnv(c.Context())
	if err != nil {
		return err
	}
	id := c.Params("id")
	base := model.Queue{ID: model.NewID(), Notify: map[string][]string{}, Escalation: []any{}, OnlineUserIDs: []string{}, CreatedAt: s.App.Now().UTC()}
	var before *model.Queue
	if id != "" {
		q, err := s.App.Store.Queues.Get(c.Context(), id)
		if err != nil {
			return err
		}
		base, before = q, &q
	}
	res, problems := flowdoc.Build(d, base, env)
	if len(problems) > 0 {
		return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "invalid_flow", "message": fmt.Sprintf("%d problem(s)", len(problems)), "problems": problems})
	}
	if c.Query("dry") == "true" {
		return c.JSON(fiber.Map{"ok": true, "flow": flowdoc.FromQueue(res.Queue, env), "stationIds": res.StationIDs})
	}
	q := res.Queue
	q.UpdatedAt = s.App.Now().UTC()
	if err := s.App.Store.Queues.Put(c.Context(), q); err != nil {
		return err
	}
	// station buttons: add/remove this comm (stations with no list call every queue; leave them)
	want := map[string]bool{}
	for _, sid := range res.StationIDs {
		want[sid] = true
	}
	for _, st := range env.Stations {
		if len(st.QueueIDs) == 0 {
			continue
		}
		has := slices.Contains(st.QueueIDs, q.ID)
		switch {
		case want[st.ID] && !has:
			st.QueueIDs = append(st.QueueIDs, q.ID)
		case !want[st.ID] && has:
			st.QueueIDs = slices.DeleteFunc(st.QueueIDs, func(x string) bool { return x == q.ID })
		default:
			continue
		}
		st.UpdatedAt = q.UpdatedAt
		if err := s.App.Store.Stations.Put(c.Context(), st); err != nil {
			return err
		}
	}
	action := "update"
	if before == nil {
		action = "create"
	}
	s.audit(c, "queues", q.ID, "flow_"+action, before, &q)
	s.App.RefreshAndons(context.WithoutCancel(c.Context()))
	env2, _ := s.flowEnv(c.Context())
	status := http.StatusOK
	if before == nil {
		status = http.StatusCreated
	}
	return c.Status(status).JSON(fiber.Map{"ok": true, "id": q.ID, "flow": flowdoc.FromQueue(q, env2)})
}

// simulateFlow: dry-run timeline for a (possibly unsaved) flow body.
// ?station=<id> picks the requesting station (for its light color).
func (s *Server) simulateFlow(c fiber.Ctx) error {
	d, err := flowdoc.Parse(c.Body())
	if err != nil {
		return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"error": "invalid_flow", "message": err.Error(), "problems": []string{err.Error()}})
	}
	env, err := s.flowEnv(c.Context())
	if err != nil {
		return err
	}
	res, problems := flowdoc.Build(d, model.Queue{}, env)
	var st model.Station
	for _, x := range env.Stations {
		if x.ID == c.Query("station") || (c.Query("station") == "" && len(res.StationIDs) > 0 && x.ID == res.StationIDs[0]) {
			st = x
		}
	}
	if problems == nil {
		problems = []string{}
	}
	return c.JSON(fiber.Map{"station": st.Name, "problems": problems, "timeline": flowdoc.Simulate(res.Queue, st, env.Dir)})
}

// peopleCSV downloads the people directory (edit in Excel, upload back).
func (s *Server) peopleCSV(c fiber.Ctx) error {
	us, err := s.App.Store.Users.Find(c.Context(), nil)
	if err != nil {
		return err
	}
	sort.Slice(us, func(i, j int) bool { return us[i].Name < us[j].Name })
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="people.csv"`)
	return c.Send(people.CSV(us))
}

// peopleImport accepts a CSV or .xlsx (multipart field "file", or the raw
// body). ?dry=true previews without saving.
func (s *Server) peopleImport(c fiber.Ctx) error {
	data := c.Body()
	if fh, err := c.FormFile("file"); err == nil {
		f, err := fh.Open()
		if err != nil {
			return badRequest("could not read the upload")
		}
		defer f.Close()
		if data, err = io.ReadAll(io.LimitReader(f, 5<<20)); err != nil {
			return badRequest("could not read the upload")
		}
	}
	rows, warnings, err := people.Parse(data)
	if err != nil {
		return badRequest(err.Error())
	}
	existing, err := s.App.Store.Users.Find(c.Context(), nil)
	if err != nil {
		return err
	}
	users, more := people.Merge(existing, rows, s.App.Cfg.EmailDomain, model.NewID)
	warnings = append(warnings, more...)
	known := map[string]bool{}
	for _, u := range existing {
		known[u.ID] = true
	}
	added := 0
	for _, u := range users {
		if !known[u.ID] {
			added++
		}
	}
	dry := c.Query("dry") == "true"
	if !dry {
		now := s.App.Now().UTC()
		for _, u := range users {
			if u.CreatedAt.IsZero() {
				u.CreatedAt = now
			}
			u.UpdatedAt = now
			if err := s.App.Store.Users.Put(c.Context(), u); err != nil {
				return err
			}
		}
		s.audit(c, "users", "people-import", "import", nil, map[string]any{"rows": len(rows), "added": added, "updated": len(users) - added})
	}
	if warnings == nil {
		warnings = []string{}
	}
	return c.JSON(fiber.Map{"dry": dry, "rows": len(rows), "added": added, "updated": len(users) - added, "warnings": warnings})
}

func (s *Server) testAndon(c fiber.Ctx) error {
	if err := s.App.TestAndon(c.Context(), c.Params("id")); err != nil {
		return err
	}
	return c.SendStatus(http.StatusAccepted)
}

// stream sends Server-Sent Events until the client disconnects.
func (s *Server) stream(c fiber.Ctx) error {
	p := principal(c)
	station := c.Query("station")
	if p.User == nil {
		station = p.StationID
	}
	sub := s.App.Hub.Subscribe(station, c.Query("queue"))
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")
	return c.SendStreamWriter(func(w *bufio.Writer) {
		defer s.App.Hub.Unsubscribe(sub)
		ping := time.NewTicker(25 * time.Second)
		defer ping.Stop()
		fmt.Fprint(w, ": connected\n\n")
		if w.Flush() != nil {
			return
		}
		for {
			select {
			case frame := <-sub.C:
				if _, err := w.Write(frame); err != nil {
					return
				}
			case <-ping.C:
				fmt.Fprint(w, ": ping\n\n")
			}
			if w.Flush() != nil {
				return
			}
		}
	})
}

// ---------- admin CRUD ----------

type stamped interface {
	store.Doc
}

func adminCRUD[T stamped](r routeMW, name string, repo func(*store.Store) store.Repo[T], s *Server, normalize func(*T)) {
	base := "/admin/" + name
	r.Get(base, list(repo, s))
	r.Get(base+"/:id", func(c fiber.Ctx) error {
		d, err := repo(s.App.Store).Get(c.Context(), c.Params("id"))
		if err != nil {
			return err
		}
		return c.JSON(d)
	})
	save := func(c fiber.Ctx, id string, status int) error {
		var d T
		if err := c.Bind().JSON(&d); err != nil {
			return badRequest("invalid JSON body")
		}
		d = withIDAndTimes(d, id, s.App.Now().UTC(), status == http.StatusCreated)
		var before *T
		if status != http.StatusCreated {
			if prev, err := repo(s.App.Store).Get(c.Context(), id); err == nil {
				before = &prev
				d = keepCreatedAt(d, prev)
			}
		}
		if normalize != nil {
			normalize(&d)
		}
		if err := repo(s.App.Store).Put(c.Context(), d); err != nil {
			return err
		}
		action := "update"
		if before == nil {
			action = "create"
		}
		s.audit(c, name, id, action, before, &d)
		if name == "andons" || name == "stations" || name == "queues" {
			s.App.RefreshAndons(context.WithoutCancel(c.Context()))
		}
		if name == "channels" {
			s.App.Hub.Publish(hub.Event{Type: "channel.changed", Data: d})
		}
		return c.Status(status).JSON(d)
	}
	r.Post(base, func(c fiber.Ctx) error { return save(c, model.NewID(), http.StatusCreated) })
	r.Put(base+"/:id", func(c fiber.Ctx) error {
		if _, err := repo(s.App.Store).Get(c.Context(), c.Params("id")); err != nil {
			return err
		}
		return save(c, c.Params("id"), http.StatusOK)
	})
	r.Delete(base+"/:id", func(c fiber.Ctx) error {
		prev, err := repo(s.App.Store).Get(c.Context(), c.Params("id"))
		if err != nil {
			return err
		}
		if err := repo(s.App.Store).Delete(c.Context(), c.Params("id")); err != nil {
			return err
		}
		s.audit(c, name, c.Params("id"), "delete", &prev, nil)
		return c.SendStatus(http.StatusNoContent)
	})
}

// audit records an admin change; failures are logged, never block the save.
func (s *Server) audit(c fiber.Ctx, coll, id, action string, before, after any) {
	p := principal(c)
	e := model.AuditEntry{ID: model.NewID(), ActorID: p.ActorID(), Collection: coll, DocID: id, Action: action, At: s.App.Now().UTC(), Changed: []string{}}
	if p.User != nil {
		e.ActorEmail = p.User.Email
	}
	bm, am := toMap(before), toMap(after)
	if bm != nil {
		e.Before = bm
	}
	if am != nil {
		e.After = am
	}
	e.Changed = changedFields(bm, am)
	if err := s.App.Store.Audit.Put(context.WithoutCancel(c.Context()), e); err != nil {
		slog.Error("audit write failed", "err", err)
	}
}

func toMap(v any) map[string]any {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer && rv.IsNil() {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

var auditIgnore = map[string]bool{"updatedAt": true, "createdAt": true, "state": true, "lastSentAt": true, "onlineUserIds": true}

func changedFields(before, after map[string]any) []string {
	keys := map[string]bool{}
	for k := range before {
		keys[k] = true
	}
	for k := range after {
		keys[k] = true
	}
	out := []string{}
	for k := range keys {
		if auditIgnore[k] {
			continue
		}
		bj, _ := json.Marshal(before[k])
		aj, _ := json.Marshal(after[k])
		if string(bj) != string(aj) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// keepCreatedAt carries createdAt over from the stored doc on update.
func keepCreatedAt[T any](d, prev T) T {
	switch v := any(&d).(type) {
	case *model.User:
		v.CreatedAt = any(prev).(model.User).CreatedAt
	case *model.Queue:
		v.CreatedAt = any(prev).(model.Queue).CreatedAt
	case *model.Station:
		v.CreatedAt = any(prev).(model.Station).CreatedAt
	case *model.Andon:
		v.CreatedAt = any(prev).(model.Andon).CreatedAt
	case *model.Group:
		v.CreatedAt = any(prev).(model.Group).CreatedAt
	case *model.DocRoute:
		v.CreatedAt = any(prev).(model.DocRoute).CreatedAt
	case *model.Line:
		v.CreatedAt = any(prev).(model.Line).CreatedAt
	case *model.Channel:
		v.CreatedAt = any(prev).(model.Channel).CreatedAt
	case *model.Timer:
		v.CreatedAt = any(prev).(model.Timer).CreatedAt
	case *model.Shift:
		v.CreatedAt = any(prev).(model.Shift).CreatedAt
	case *model.BreakCalendar:
		v.CreatedAt = any(prev).(model.BreakCalendar).CreatedAt
	}
	return d
}

// listAudit: newest first, optional ?collection=&id=, max 500.
func (s *Server) listAudit(c fiber.Ctx) error {
	f := store.Filter{}
	if v := c.Query("collection"); v != "" {
		f["collection"] = []any{v}
	}
	if v := c.Query("id"); v != "" {
		f["docId"] = []any{v}
	}
	xs, err := s.App.Store.Audit.Find(c.Context(), f)
	if err != nil {
		return err
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i].At.After(xs[j].At) })
	if len(xs) > 500 {
		xs = xs[:500]
	}
	if xs == nil {
		xs = []model.AuditEntry{}
	}
	return c.JSON(xs)
}

// withIDAndTimes sets the id and timestamps on the known document types.
func withIDAndTimes[T any](d T, id string, now time.Time, created bool) T {
	switch v := any(&d).(type) {
	case *model.User:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
		if v.Roles == nil {
			v.Roles = []string{}
		}
		if v.QueueIDs == nil {
			v.QueueIDs = []string{}
		}
	case *model.Queue:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
	case *model.Station:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
	case *model.Andon:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
	case *model.DocRoute:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
		if v.Steps == nil {
			v.Steps = []model.RouteStep{}
		}
	case *model.Group:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
		if v.MemberIDs == nil {
			v.MemberIDs = []string{}
		}
		if v.Emails == nil {
			v.Emails = []string{}
		}
		if v.Strategy == "" {
			v.Strategy = "all"
		}
	case *model.Line:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
		if v.StationIDs == nil {
			v.StationIDs = []string{}
		}
	case *model.Channel:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
		if v.StationIDs == nil {
			v.StationIDs = []string{}
		}
	case *model.Timer:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
		if v.StationIDs == nil {
			v.StationIDs = []string{}
		}
		if v.NotGoodReasons == nil {
			v.NotGoodReasons = []string{}
		}
	case *model.Shift:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
	case *model.BreakCalendar:
		v.ID, v.UpdatedAt = id, now
		if created {
			v.CreatedAt = now
		}
	}
	return d
}

// desktopToken (person only) issues a long-lived bearer token for the
// Windows tray app; it shows up as its own session.
func (s *Server) desktopToken(c fiber.Ctx) error {
	tok, err := s.App.DesktopToken(c.Context(), principal(c), c.Get("User-Agent"))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"token": tok})
}

// myAlerts lists open requests waiting on the caller (they've been notified).
func (s *Server) myAlerts(c fiber.Ctx) error {
	items, err := s.App.MyAlerts(c.Context(), principal(c))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"alerts": items})
}

// addFile takes multipart field "file" (one per call).
func (s *Server) addFile(c fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return badRequest("multipart form with a \"file\" field required")
	}
	if fh.Size > app.MaxFileBytes {
		return app.ErrFileTooBig
	}
	f, err := fh.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, app.MaxFileBytes+1))
	if err != nil {
		return err
	}
	t, err := s.App.AddFile(c.Context(), principal(c), c.Params("id"), fh.Filename, data)
	if err != nil {
		return err
	}
	return c.Status(http.StatusCreated).JSON(t)
}

func (s *Server) getFile(c fiber.Ctx) error {
	f, err := s.App.GetFile(c.Context(), principal(c), c.Params("id"))
	if err != nil {
		return err
	}
	disp := "attachment"
	if strings.HasPrefix(f.Type, "image/") || f.Type == "application/pdf" {
		disp = "inline"
	}
	c.Set("Content-Type", f.Type)
	c.Set("Content-Disposition", disp+"; filename*=UTF-8''"+url.PathEscape(f.Name))
	c.Set("X-Content-Type-Options", "nosniff")
	csp := "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'"
	if f.Type != "application/pdf" {
		csp += "; sandbox" // browsers' built-in PDF viewers don't load in a sandboxed document
	}
	c.Set("Content-Security-Policy", csp)
	c.Set("Cache-Control", "private, max-age=86400")
	return c.Send(f.Data)
}

func (s *Server) getSettings(c fiber.Ctx) error {
	st, err := s.App.Settings(c.Context())
	if err != nil {
		return err
	}
	st.ActivityWebhook = "" // never sent to browsers; admins see activityWebhookSet
	return c.JSON(st)
}

func (s *Server) putSettings(c fiber.Ctx) error {
	var in model.Settings
	if err := c.Bind().JSON(&in); err != nil {
		return badRequest("body must be JSON {plantName, timeZone}")
	}
	before, _ := s.App.Settings(c.Context())
	out, err := s.App.SaveSettings(c.Context(), in)
	if err != nil {
		return err
	}
	before.ActivityWebhook = "" // keep the webhook URL out of the audit log
	s.audit(c, "settings", "plant", "update", &before, &out)
	s.App.RefreshAndons(context.WithoutCancel(c.Context()))
	return c.JSON(out)
}

// ---------- document routing ----------

func (s *Server) listDocRoutes(c fiber.Ctx) error {
	rs, err := s.App.ListDocRoutes(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(rs)
}

func (s *Server) checkDocRoute(c fiber.Ctx) error {
	var r model.DocRoute
	if err := c.Bind().JSON(&r); err != nil {
		return badRequest("invalid JSON body")
	}
	p := s.App.CheckRoute(c.Context(), r)
	if p == nil {
		p = []string{}
	}
	return c.JSON(fiber.Map{"problems": p})
}

func (s *Server) listDocs(c fiber.Ctx) error {
	ds, err := s.App.ListDocs(c.Context(), principal(c), c.Query("box"))
	if err != nil {
		return err
	}
	return c.JSON(ds)
}

func (s *Server) submitDoc(c fiber.Ctx) error {
	var in app.NewDoc
	if err := c.Bind().JSON(&in); err != nil {
		return badRequest("body must be JSON {title, note, routeId}")
	}
	d, err := s.App.SubmitDoc(c.Context(), principal(c), in)
	if err != nil {
		return err
	}
	return c.Status(http.StatusCreated).JSON(d)
}

func (s *Server) getDoc(c fiber.Ctx) error {
	d, err := s.App.GetDoc(c.Context(), principal(c), c.Params("id"))
	if err != nil {
		return err
	}
	return c.JSON(d)
}

func (s *Server) decideDoc(c fiber.Ctx) error {
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
		To       string `json:"to"`
	}
	if err := c.Bind().JSON(&in); err != nil {
		return badRequest("body must be JSON {decision, note, to}")
	}
	d, err := s.App.DecideDoc(c.Context(), principal(c), c.Params("id"), in.Decision, in.Note, in.To)
	if err != nil {
		return err
	}
	return c.JSON(d)
}

func (s *Server) withdrawDoc(c fiber.Ctx) error {
	var in struct {
		Note string `json:"note"`
	}
	_ = c.Bind().JSON(&in)
	d, err := s.App.WithdrawDoc(c.Context(), principal(c), c.Params("id"), in.Note)
	if err != nil {
		return err
	}
	return c.JSON(d)
}

func (s *Server) addDocFile(c fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return badRequest("multipart form with a \"file\" field required")
	}
	if fh.Size > app.MaxFileBytes {
		return app.ErrFileTooBig
	}
	f, err := fh.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, app.MaxFileBytes+1))
	if err != nil {
		return err
	}
	d, err := s.App.AddDocFile(c.Context(), principal(c), c.Params("id"), fh.Filename, data)
	if err != nil {
		return err
	}
	return c.Status(http.StatusCreated).JSON(d)
}

// runHistory: GET /timer-runs/history?timer=&station=&q=&from=YYYY-MM-DD&to=YYYY-MM-DD&limit=&format=csv
// Dates are plant-local days; "to" is inclusive.
func (s *Server) runHistory(c fiber.Ctx) error {
	loc := s.App.Loc()
	day := func(v string, add int) time.Time {
		t, err := time.ParseInLocation("2006-01-02", v, loc)
		if err != nil {
			return time.Time{}
		}
		return t.AddDate(0, 0, add)
	}
	limit := 500
	if c.Query("format") == "csv" {
		limit = 0
	} else if n, err := strconv.Atoi(c.Query("limit")); err == nil && n > 0 && n <= 5000 {
		limit = n
	}
	runs, sum, err := s.App.RunHistory(c.Context(), principal(c), app.RunQuery{
		TimerID: c.Query("timer"), StationID: c.Query("station"), Text: c.Query("q"),
		From: day(c.Query("from"), 0), To: day(c.Query("to"), 1), Limit: limit,
	})
	if err != nil {
		return err
	}
	if c.Query("format") != "csv" {
		return c.JSON(fiber.Map{"runs": runs, "summary": sum})
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"started", "completed", "timer", "station", "lot", "item", "lot_number", "qty", "unit", "status", "good", "not_good_reason", "worked_minutes", "wall_minutes", "source"})
	ts := func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		return t.In(loc).Format("2006-01-02 15:04")
	}
	for _, r := range runs {
		_ = w.Write([]string{ts(r.StartedAt), ts(r.CompletedAt), r.TimerName, r.StationName, r.Lot, r.Item, r.LotNumber, strconv.Itoa(r.Qty), r.Unit, r.Status,
			strconv.FormatBool(r.Good), r.NotGoodReason, fmt.Sprintf("%.1f", float64(r.WorkedSeconds)/60), fmt.Sprintf("%.1f", float64(r.WallSeconds)/60), r.Source})
	}
	w.Flush()
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="lot-history.csv"`)
	return c.SendString(b.String())
}

// testActivity posts a test line to the activity channel.
func (s *Server) testActivity(c fiber.Ctx) error {
	if err := s.App.TestActivity(principal(c)); err != nil {
		return fiber.NewError(http.StatusBadGateway, "Discord didn't accept it: "+err.Error())
	}
	return c.JSON(fiber.Map{"ok": true})
}

func (s *Server) testNotify(c fiber.Ctx) error {
	var in app.TestNotify
	if err := c.Bind().JSON(&in); err != nil {
		return badRequest("body must be JSON {userId, channels, message}")
	}
	res, err := s.App.SendTestNotification(c.Context(), principal(c), in)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"results": res})
}

func (s *Server) userSessions(c fiber.Ctx) error {
	ss, err := s.App.UserSessions(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	return c.JSON(ss)
}

// signOutUser ends all of a person's sign-ins (lost laptop, someone left).
func (s *Server) signOutUser(c fiber.Ctx) error {
	n, err := s.App.SignOutUser(c.Context(), c.Params("id"))
	if err != nil {
		return err
	}
	s.audit(c, "users", c.Params("id"), "sign-out", nil, fiber.Map{"sessions": n})
	return c.JSON(fiber.Map{"signedOut": n})
}
