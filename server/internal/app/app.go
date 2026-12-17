// Package app is the service layer: it ties the pure domain packages (auth,
// ticket, escalation) to storage, mail, lights and live events. HTTP handlers
// call it; it never imports Fiber.
package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/activity"
	"html"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/acttoken"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/auth"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/escalation"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/flow"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/hub"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/mail"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/notify"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/store"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/timerrun"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/workcal"
)

// Lights drives a physical andon. State is one of model.Andon* constants.
type Lights interface {
	Set(ctx context.Context, device, model, state string) error
}

// Alerter posts IT/ops alerts (opsalert.Alerter satisfies it).
type Alerter interface {
	Alert(ctx context.Context, key, text string) (bool, error)
}

type Config struct {
	ActivityWebhook string        // DISCORD_ACTIVITY_WEBHOOK fallback for the request log
	EmailDomain     string        // busseinc.com
	AdminEmails     []string      // bootstrap admins
	AutoCreateUsers bool          // unknown @domain emails become users with no roles
	SessionTTL      time.Duration // person sessions
	KioskTTL        time.Duration // paired tablets
	PublicURL       string        // used in emails
	CodeResendGap   time.Duration
	IdleGreen       bool           // physical lights show green when clear; default off (as Shop Floor IQ did)
	Loc             *time.Location // plant time zone for shifts/breaks (nil = UTC)
	Secret          []byte         // signs one-tap links in alerts (SESSION_SECRET)
}

type App struct {
	Cfg    Config
	Store  *store.Store
	Mail   mail.Mailer
	Hub    *hub.Hub
	Lights Lights // nil = virtual only
	Ops    Alerter
	Now    func() time.Time

	tz           atomic.Pointer[time.Location] // plant time zone from Settings (nil = Cfg.Loc)
	activityHook atomic.Pointer[string]        // Discord activity webhook from Settings
	Activity     *activity.Poster              // running request log (nil = off)

	// wmu serializes read-modify-write of tickets, documents and timer runs
	// (one server process). Without it the scheduler could overwrite an accept
	// with a stale copy, and two people could accept the same request.
	// Never held across email or light calls.
	wmu sync.Mutex

	lightMu  sync.Mutex
	lightCur map[string]string // andon id -> last state pushed to lights

	// deliverSleep overrides notify.Deliver's backoff (tests pass a no-op).
	deliverSleep func(context.Context, time.Duration) error

	healthMu sync.Mutex
	lastTick time.Time
	tickErr  string
}

// Health reports scheduler liveness for /healthz.
func (a *App) Health() (lastTick time.Time, tickErr string) {
	a.healthMu.Lock()
	defer a.healthMu.Unlock()
	return a.lastTick, a.tickErr
}

func (a *App) recordTick(err error) {
	a.healthMu.Lock()
	defer a.healthMu.Unlock()
	a.lastTick = a.now()
	a.tickErr = ""
	if err != nil {
		a.tickErr = err.Error()
	}
}

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrNotFound     = store.ErrNotFound
	ErrInvalid      = errors.New("invalid request")
	ErrDuplicate    = errors.New("an open ticket already exists for this station and queue")
	ErrSlowDown     = errors.New("code recently sent; wait before requesting another")
	ErrMailDown     = errors.New("email is unavailable right now; ask a supervisor or IT for a sign-in code")
)

func (a *App) now() time.Time { return a.Now().UTC() }

func tokenHash(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------- auth ----------

// RequestCode emails a login code. It returns nil for unknown users too so
// callers can't probe which addresses exist; only domain/format errors surface.
func (a *App) RequestCode(ctx context.Context, rawEmail string) error {
	email, err := auth.NormalizeEmail(rawEmail, a.Cfg.EmailDomain)
	if err != nil {
		return err
	}
	if prev, err := a.Store.Challenges.Get(ctx, email); err == nil && !prev.Used && a.now().Sub(prev.SentAt) < a.Cfg.CodeResendGap {
		return ErrSlowDown
	}
	if _, err := a.userForLogin(ctx, email, false); err != nil {
		slog.Info("login code requested for unknown/inactive user", "email", email)
		return nil
	}
	code, ch, err := auth.NewCode(email, a.now())
	if err != nil {
		return err
	}
	if err := a.Store.Challenges.Put(ctx, model.Challenge{ID: email, Email: email, CodeHash: ch.CodeHash, ExpiresAt: ch.ExpiresAt, SentAt: a.now()}); err != nil {
		return err
	}
	err = a.Mail.Send(ctx, mail.Message{
		To:      []string{email},
		Subject: "Shop Floor sign-in code: " + code,
		Text:    fmt.Sprintf("Your sign-in code is %s\n\nIt expires in %d minutes. If you didn't ask for it, ignore this email.\n\n%s", code, int(auth.CodeTTL.Minutes()), a.Cfg.PublicURL),
	})
	if err != nil {
		// Break-glass (Jeff, 2026-12-15): during an internet outage the code is
		// still valid; IT can read it from the server console, or an admin can
		// issue one from Admin. The code itself is only written to the local log.
		slog.Warn("EMAIL DOWN - break-glass sign-in code (valid 10 min)", "email", email, "code", code, "err", err)
		if a.Ops != nil {
			_, _ = a.Ops.Alert(ctx, "smtp", "login email failed: "+err.Error())
		}
		return ErrMailDown
	}
	slog.Info("login code sent", "email", email)
	return nil
}

// IssueCode (admin break-glass) creates a sign-in code for a user and returns
// it instead of emailing it.
func (a *App) IssueCode(ctx context.Context, userID string) (string, time.Time, error) {
	u, err := a.Store.Users.Get(ctx, userID)
	if err != nil {
		return "", time.Time{}, err
	}
	if !u.Active {
		return "", time.Time{}, fmt.Errorf("%w: user is inactive", ErrInvalid)
	}
	code, ch, err := auth.NewCode(u.Email, a.now())
	if err != nil {
		return "", time.Time{}, err
	}
	err = a.Store.Challenges.Put(ctx, model.Challenge{ID: u.Email, Email: u.Email, CodeHash: ch.CodeHash, ExpiresAt: ch.ExpiresAt, SentAt: a.now()})
	return code, ch.ExpiresAt, err
}

// userForLogin finds the user, creating admins/auto users when allowed.
func (a *App) userForLogin(ctx context.Context, email string, create bool) (model.User, error) {
	u, err := store.One(ctx, a.Store.Users, store.Filter{"email": {email}})
	isAdmin := slices.Contains(a.Cfg.AdminEmails, email)
	if errors.Is(err, store.ErrNotFound) && (isAdmin || a.Cfg.AutoCreateUsers) {
		u = model.User{ID: model.NewID(), Email: email, Name: strings.Split(email, "@")[0], Active: true, Roles: []string{}, QueueIDs: []string{}, CreatedAt: a.now(), UpdatedAt: a.now()}
		if isAdmin {
			u.Roles = []string{model.RoleAdmin}
		}
		if create {
			if err := a.Store.Users.Put(ctx, u); err != nil {
				return u, err
			}
		}
		return u, nil
	}
	if err != nil {
		return u, err
	}
	if !u.Active {
		return u, ErrForbidden
	}
	return u, nil
}

// VerifyCode checks the code and returns a new session token + user.
func (a *App) VerifyCode(ctx context.Context, rawEmail, code, userAgent string) (string, model.User, error) {
	email, err := auth.NormalizeEmail(rawEmail, a.Cfg.EmailDomain)
	if err != nil {
		return "", model.User{}, err
	}
	c, err := a.Store.Challenges.Get(ctx, email)
	if err != nil {
		return "", model.User{}, auth.ErrMismatch
	}
	ch := auth.Challenge{Email: c.Email, CodeHash: c.CodeHash, ExpiresAt: c.ExpiresAt, Attempts: c.Attempts, Used: c.Used}
	verr := auth.Verify(&ch, code, a.now())
	c.Attempts, c.Used = ch.Attempts, ch.Used
	if err := a.Store.Challenges.Put(ctx, c); err != nil {
		return "", model.User{}, err
	}
	if verr != nil {
		return "", model.User{}, verr
	}
	u, err := a.userForLogin(ctx, email, true)
	if err != nil {
		return "", model.User{}, ErrUnauthorized
	}
	tok := randomToken()
	err = a.Store.Sessions.Put(ctx, model.Session{ID: tokenHash(tok), UserID: u.ID, ExpiresAt: a.now().Add(a.Cfg.SessionTTL), CreatedAt: a.now(), UserAgent: userAgent})
	return tok, u, err
}

// Principal is who is calling: a person or a paired station.
type Principal struct {
	User      *model.User
	StationID string
	SessionID string
	Scope     string // "" = full session; "desktop" = tray app, alerts only
}

func (p Principal) Has(role string) bool { return p.User != nil && p.User.Has(role) }

func (p Principal) ActorID() string {
	if p.User != nil {
		return p.User.ID
	}
	return "station:" + p.StationID
}

func (a *App) Authenticate(ctx context.Context, tok string) (Principal, error) {
	if tok == "" {
		return Principal{}, ErrUnauthorized
	}
	s, err := a.Store.Sessions.Get(ctx, tokenHash(tok))
	if err != nil || a.now().After(s.ExpiresAt) {
		return Principal{}, ErrUnauthorized
	}
	p := Principal{SessionID: s.ID, StationID: s.StationID, Scope: s.Scope}
	if p.Scope == "" && strings.HasPrefix(s.UserAgent, "desktop: ") {
		p.Scope = model.ScopeDesktop // tokens issued before scopes existed
	}
	if s.UserID != "" {
		u, err := a.Store.Users.Get(ctx, s.UserID)
		if err != nil || !u.Active {
			return Principal{}, ErrUnauthorized
		}
		p.User = &u
	}
	return p, nil
}

func (a *App) Logout(ctx context.Context, p Principal) error {
	return a.Store.Sessions.Delete(ctx, p.SessionID)
}

// CreatePairing (admin) returns a one-time 8-char code, valid 15 minutes.
func (a *App) CreatePairing(ctx context.Context, stationID string) (string, time.Time, error) {
	if _, err := a.Store.Stations.Get(ctx, stationID); err != nil {
		return "", time.Time{}, err
	}
	code := strings.ToUpper(randomToken()[:8])
	exp := a.now().Add(15 * time.Minute)
	return code, exp, a.Store.Pairings.Put(ctx, model.Pairing{ID: tokenHash(code), StationID: stationID, ExpiresAt: exp})
}

// RedeemPairing turns a pairing code into a long-lived kiosk session.
func (a *App) RedeemPairing(ctx context.Context, code, userAgent string) (string, string, error) {
	id := tokenHash(strings.ToUpper(strings.TrimSpace(code)))
	p, err := a.Store.Pairings.Get(ctx, id)
	if err != nil || a.now().After(p.ExpiresAt) {
		return "", "", ErrUnauthorized
	}
	_ = a.Store.Pairings.Delete(ctx, id)
	tok := randomToken()
	err = a.Store.Sessions.Put(ctx, model.Session{ID: tokenHash(tok), StationID: p.StationID, ExpiresAt: a.now().Add(a.Cfg.KioskTTL), CreatedAt: a.now(), UserAgent: userAgent})
	return tok, p.StationID, err
}

// ---------- tickets ----------

type NewTicket struct {
	StationID string `json:"stationId"`
	QueueID   string `json:"queueId"`
	Reason    string `json:"reason"`
	Note      string `json:"note"`
}

func (a *App) CreateTicket(ctx context.Context, p Principal, in NewTicket) (model.Ticket, error) {
	if p.User == nil && p.StationID != in.StationID {
		return model.Ticket{}, ErrForbidden // kiosks raise only for their own station
	}
	st, err := a.Store.Stations.Get(ctx, in.StationID)
	if err != nil {
		return model.Ticket{}, fmt.Errorf("%w: station", ErrNotFound)
	}
	q, err := a.Store.Queues.Get(ctx, in.QueueID)
	if err != nil {
		return model.Ticket{}, fmt.Errorf("%w: queue", ErrNotFound)
	}
	if len(st.QueueIDs) > 0 && !slices.Contains(st.QueueIDs, q.ID) {
		return model.Ticket{}, fmt.Errorf("%w: station cannot call this queue", ErrInvalid)
	}
	if q.ReasonRequired && strings.TrimSpace(in.Reason) == "" {
		return model.Ticket{}, ticket.ErrReasonRequired
	}
	a.wmu.Lock()
	if !q.MultipleAllowed {
		dup, _ := a.Store.Tickets.Find(ctx, store.Filter{"stationId": {st.ID}, "queueId": {q.ID}, "status": store.OpenStatuses})
		if len(dup) > 0 {
			a.wmu.Unlock()
			return dup[0], ErrDuplicate
		}
	}
	now := a.now()
	t := model.Ticket{ID: model.NewID(), QueueID: q.ID, StationID: st.ID, Status: ticket.Waiting,
		Reason: strings.TrimSpace(in.Reason), Note: strings.TrimSpace(in.Note), CreatedBy: p.ActorID(), CreatedAt: now, UpdatedAt: now, RungAt: now}
	dir, _ := a.directory(ctx)
	send := a.climb(&t, q, dir, -1, 0, false)
	err = a.Store.Tickets.Put(ctx, t)
	a.wmu.Unlock()
	if err != nil {
		return t, err
	}
	a.event(ctx, t, "create", p.ActorID(), "", string(t.Status), nil)
	a.Hub.Publish(hub.Event{Type: "ticket.created", StationID: t.StationID, QueueID: t.QueueID, Data: t})
	go send(context.WithoutCancel(ctx), st)
	a.RefreshAndons(ctx)
	return t, nil
}

func (a *App) ActOnTicket(ctx context.Context, p Principal, id string, cmd ticket.Command) (model.Ticket, error) {
	a.wmu.Lock()
	nt, err := a.actOnTicket(ctx, p, id, cmd)
	a.wmu.Unlock()
	if err == nil {
		a.RefreshAndons(ctx)
	}
	return nt, err
}

func (a *App) actOnTicket(ctx context.Context, p Principal, id string, cmd ticket.Command) (model.Ticket, error) {
	t, err := a.Store.Tickets.Get(ctx, id)
	if err != nil {
		return t, err
	}
	// Kiosks may only cancel their own station's tickets; everything else needs a responder.
	if p.User == nil {
		if cmd.Action != ticket.Cancel || t.StationID != p.StationID {
			return t, ErrForbidden
		}
	} else if !p.Has(model.RoleResponder) && !p.Has(model.RoleSupervisor) {
		if !(cmd.Action == ticket.Cancel && t.CreatedBy == p.User.ID) {
			return t, ErrForbidden
		}
	}
	q, err := a.Store.Queues.Get(ctx, t.QueueID)
	if err != nil {
		return t, err
	}
	if cmd.Action == ticket.Transfer && cmd.ToQueueID != "" {
		if _, err := a.Store.Queues.Get(ctx, cmd.ToQueueID); err != nil {
			return t, fmt.Errorf("%w: target queue", ErrNotFound)
		}
	}
	cmd.ActorID, cmd.At = p.ActorID(), a.now()
	from := t.Status
	nt, err := ticket.Apply(t, q.Rules(), cmd)
	if err != nil {
		return t, err
	}
	if err := a.Store.Tickets.Put(ctx, nt); err != nil {
		return t, err
	}
	a.event(ctx, nt, string(cmd.Action), cmd.ActorID, string(from), string(nt.Status), map[string]any{"result": cmd.Result, "reason": cmd.Reason, "toQueueId": cmd.ToQueueID, "toUserId": cmd.ToUserID})
	a.Hub.Publish(hub.Event{Type: "ticket.updated", StationID: nt.StationID, QueueID: nt.QueueID, Data: nt})
	if cmd.Action == ticket.Transfer && nt.QueueID != t.QueueID {
		if nq, err := a.Store.Queues.Get(ctx, nt.QueueID); err == nil {
			st, _ := a.Store.Stations.Get(ctx, nt.StationID)
			dir, _ := a.directory(ctx)
			send := a.climb(&nt, nq, dir, -1, 0, false)
			_ = a.Store.Tickets.Put(ctx, nt)
			go send(context.WithoutCancel(ctx), st)
		}
	}
	return nt, nil
}

type TicketQuery struct {
	Queue, Station, Status string
}

func (a *App) ListTickets(ctx context.Context, p Principal, q TicketQuery) ([]model.Ticket, error) {
	f := store.Filter{}
	if p.User == nil {
		q.Station = p.StationID // kiosks see only their station
	}
	if q.Queue != "" {
		f["queueId"] = []any{q.Queue}
	}
	if q.Station != "" {
		f["stationId"] = []any{q.Station}
	}
	switch q.Status {
	case "", "open":
		f["status"] = store.OpenStatuses
	case "all":
	default:
		f["status"] = []any{q.Status}
	}
	ts, err := a.Store.Tickets.Find(ctx, f)
	if ts == nil {
		ts = []model.Ticket{}
	}
	slices.SortFunc(ts, func(x, y model.Ticket) int { return x.CreatedAt.Compare(y.CreatedAt) })
	return ts, err
}

func (a *App) SetPresence(ctx context.Context, p Principal, queueID string, online bool) (model.Queue, error) {
	if p.User == nil {
		return model.Queue{}, ErrForbidden
	}
	q, err := a.Store.Queues.Get(ctx, queueID)
	if err != nil {
		return q, err
	}
	q.OnlineUserIDs = slices.DeleteFunc(q.OnlineUserIDs, func(id string) bool { return id == p.User.ID })
	if online {
		q.OnlineUserIDs = append(q.OnlineUserIDs, p.User.ID)
	}
	q.UpdatedAt = a.now()
	return q, a.Store.Queues.Put(ctx, q)
}

func (a *App) event(ctx context.Context, t model.Ticket, action, actor, from, to string, payload map[string]any) {
	err := a.Store.TicketEvents.Put(ctx, model.TicketEvent{ID: model.NewID(), TicketID: t.ID, QueueID: t.QueueID, Action: action, ActorID: actor, From: from, To: to, At: a.now(), Payload: payload})
	if err != nil {
		slog.Error("ticket event", "err", err)
	}
	if a.Activity != nil {
		go a.logActivity(context.WithoutCancel(ctx), t, action, actor, payload)
	}
}

// notify emails the queue's hunt group for a level and logs the attempt.
// "0" is a new ticket, "1" overdue, "2" escalated. internal/notify renders
// the text and HTML and retries. No phone or web push.
func (a *App) notify(ctx context.Context, t model.Ticket, q model.Queue, st model.Station, level int, to []string, reminder bool) {
	// One message per person so each gets their own one-tap link.
	for _, addr := range to {
		a.notifyOne(ctx, t, q, st, level, addr, reminder)
	}
}

// ActLink is the one-tap link for one recipient (empty if links are off).
func (a *App) ActLink(ticketID, email string) string {
	if len(a.Cfg.Secret) == 0 || a.Cfg.PublicURL == "" {
		return ""
	}
	tok := acttoken.Sign(a.Cfg.Secret, acttoken.Claims{TicketID: ticketID, Email: email, Exp: a.now().Add(7 * 24 * time.Hour)})
	return a.Cfg.PublicURL + "/act/" + tok
}

func (a *App) notifyOne(ctx context.Context, t model.Ticket, q model.Queue, st model.Station, level int, addr string, reminder bool) {
	q.Notify = map[string][]string{fmt.Sprint(level): {addr}}
	msg, ok := notify.Render(notify.Notice{Ticket: t, Queue: q, Station: st, Level: level, PublicURL: a.Cfg.PublicURL})
	if !ok {
		return
	}
	if reminder {
		msg.Subject = "[Reminder] " + msg.Subject
	}
	if n := len(t.Files); n > 0 {
		note := fmt.Sprintf("📎 %d file%s attached — open the request to see them.", n, map[bool]string{true: "", false: "s"}[n == 1])
		msg.Text = note + "\n\n" + msg.Text
		if i := strings.Index(msg.HTML, "<body"); i >= 0 {
			if j := strings.Index(msg.HTML[i:], ">"); j >= 0 {
				k := i + j + 1
				msg.HTML = msg.HTML[:k] + "<p>" + html.EscapeString(note) + "</p>" + msg.HTML[k:]
			}
		}
	}
	if link := a.ActLink(t.ID, addr); link != "" {
		msg.Text = "Accept / On my way / Pass it on (no sign-in):\n" + link + "\n\n" + msg.Text
		btn := `<p style="margin:16px 0"><a href="` + html.EscapeString(link) + `" style="background:#0b6e6e;color:#fff;padding:12px 20px;border-radius:8px;text-decoration:none;font-weight:600;font-family:Arial,sans-serif">Accept / On my way</a></p>`
		if i := strings.Index(msg.HTML, "<body"); i >= 0 {
			if j := strings.Index(msg.HTML[i:], ">"); j >= 0 {
				k := i + j + 1
				msg.HTML = msg.HTML[:k] + btn + msg.HTML[k:]
			}
		} else if msg.HTML != "" {
			msg.HTML = btn + msg.HTML
		}
	}
	err := notify.Deliver(ctx, a.Mail.Send, msg, notify.Attempts, a.deliverSleep)
	logEntry := model.NotificationLog{ID: model.NewID(), TicketID: t.ID, Level: level, To: msg.To, Subject: msg.Subject, At: a.now()}
	if err != nil {
		logEntry.Error = err.Error() + " (queued in outbox)"
		// Keep it: the scheduler retries until the internet is back (Jeff: push
		// everything once restored), and marks it as delayed.
		_ = a.Store.Outbox.Put(ctx, model.OutboxMessage{ID: model.NewID(), Kind: "alert", TicketID: t.ID, Level: level,
			To: msg.To, Subject: msg.Subject, Text: msg.Text, HTML: msg.HTML, CreatedAt: a.now(), Attempts: notify.Attempts, LastTry: a.now(), LastError: err.Error()})
		if a.Ops != nil {
			_, _ = a.Ops.Alert(ctx, "smtp", "alert email failed, queued for retry: "+err.Error())
		}
	}
	_ = a.Store.Notifications.Put(ctx, logEntry)
}

// OutboxRetryEvery is the minimum gap between retries of a queued email.
const OutboxRetryEvery = time.Minute

// FlushOutbox retries queued emails oldest first. It stops at the first
// failure (the internet is probably still down) to avoid hammering SMTP.
func (a *App) FlushOutbox(ctx context.Context) (sent int, err error) {
	pending, err := a.Store.Outbox.Find(ctx, store.Filter{"sent": {false}})
	if err != nil {
		return 0, err
	}
	slices.SortFunc(pending, func(x, y model.OutboxMessage) int { return x.CreatedAt.Compare(y.CreatedAt) })
	for _, m := range pending {
		if a.now().Sub(m.LastTry) < OutboxRetryEvery {
			continue
		}
		msg := mail.Message{To: m.To, Subject: m.Subject, Text: m.Text, HTML: m.HTML}
		if late := a.now().Sub(m.CreatedAt); late > 2*time.Minute {
			when := m.CreatedAt.In(a.loc()).Format("Jan 2 3:04 PM")
			msg.Subject = "[Delayed — raised " + when + "] " + m.Subject
			note := "This alert was delayed by a network outage. It was raised " + when + "; check the board for current status.\n\n"
			msg.Text = note + m.Text
			if m.HTML != "" {
				msg.HTML = "<p><b>" + note + "</b></p>" + m.HTML
			}
		}
		m.Attempts++
		m.LastTry = a.now()
		if serr := a.Mail.Send(ctx, msg); serr != nil {
			m.LastError = serr.Error()
			_ = a.Store.Outbox.Put(ctx, m)
			return sent, nil
		}
		m.Sent, m.SentAt, m.LastError = true, a.now(), ""
		if err := a.Store.Outbox.Put(ctx, m); err != nil {
			return sent, err
		}
		sent++
	}
	if sent > 0 {
		slog.Info("outbox flushed", "sent", sent)
	}
	return sent, nil
}

func (a *App) loc() *time.Location {
	if l := a.tz.Load(); l != nil {
		return l
	}
	if a.Cfg.Loc != nil {
		return a.Cfg.Loc
	}
	return time.UTC
}

// ---------- comms ladder ----------

// directory loads people, hunt groups and who is busy (holding an
// accepted/started request).
func (a *App) directory(ctx context.Context) (flow.Directory, error) {
	users, err := a.Store.Users.Find(ctx, nil)
	if err != nil {
		return flow.Directory{}, err
	}
	groups, err := a.Store.Groups.Find(ctx, nil)
	if err != nil {
		return flow.Directory{}, err
	}
	busy := map[string]bool{}
	held, _ := a.Store.Tickets.Find(ctx, store.Filter{"status": {string(ticket.Accepted), string(ticket.Started)}})
	for _, t := range held {
		if t.AssigneeID != "" {
			busy[t.AssigneeID] = true
		}
	}
	return flow.Directory{Users: users, Groups: groups, Busy: busy, Off: a.offNow(ctx, users)}, nil
}

// climb moves t from rung `from` to rung `to` (cumulative: every rung in
// between is reached) or re-pings everyone reached. It updates t.Level,
// t.Reached and t.RungAt and returns a func that sends the messages (call it
// after t is saved).
func (a *App) climb(t *model.Ticket, q model.Queue, dir flow.Directory, from, to int, ping bool) func(context.Context, model.Station) {
	ladder := flow.Ladder(q)
	type batch struct {
		level    int
		emails   []string
		channels []string
		reminder bool
	}
	var out []batch
	if ping {
		ch := []string{"email"}
		if to < len(ladder) {
			ch = ladder[to].Channels
		}
		out = append(out, batch{level: to, emails: append([]string(nil), t.Reached...), channels: ch, reminder: true})
	} else {
		for l := from + 1; l <= to && l < len(ladder); l++ {
			rc, problems := dir.Resolve(ladder[l].Notify)
			if len(problems) > 0 {
				slog.Warn("ladder target problem", "queue", q.Name, "rung", l, "problems", problems)
			}
			var fresh []string
			for _, e := range rc.Emails {
				if !slices.Contains(t.Reached, e) {
					fresh = append(fresh, e)
					t.Reached = append(t.Reached, e)
				}
			}
			if len(fresh) == 0 {
				// Rung adds nobody new (e.g. "Overdue" to the same group): tell them
				// again so the overdue/escalated notice still goes out.
				fresh = rc.Emails
			}
			out = append(out, batch{level: l, emails: fresh, channels: ladder[l].Channels})
			if slices.Contains(ladder[l].Channels, "push") {
				for _, e := range rc.Emails {
					if !slices.Contains(t.Pushed, e) {
						t.Pushed = append(t.Pushed, e)
					}
				}
			}
		}
	}
	if to >= 0 {
		t.Level = to
	}
	t.RungAt = a.now()
	snapshot := *t
	return func(ctx context.Context, st model.Station) {
		for _, b := range out {
			if len(b.channels) == 0 || slices.Contains(b.channels, "email") {
				a.notify(ctx, snapshot, q, st, b.level, b.emails, b.reminder)
			}
			for _, ch := range b.channels {
				if ch != "email" && ch != "screen" && ch != "push" && len(b.emails) > 0 {
					// push = desktop app polls /me/alerts. sms / call / teams aren't wired yet (provider TBD); record it.
					_ = a.Store.Notifications.Put(ctx, model.NotificationLog{ID: model.NewID(), TicketID: snapshot.ID, Level: b.level,
						To: b.emails, Subject: ch, Error: "channel not configured yet", At: a.now()})
				}
			}
		}
	}
}

// ---------- scheduler ----------

// Tick raises overdue tickets, notifies, and refreshes andons.
func (a *App) Tick(ctx context.Context) error {
	open, err := a.Store.Tickets.Find(ctx, store.Filter{"status": store.OpenStatuses})
	if err != nil {
		return err
	}
	qs, err := a.Store.Queues.Find(ctx, nil)
	if err != nil {
		return err
	}
	byID := map[string]model.Queue{}
	for _, q := range qs {
		byID[q.ID] = q
	}
	clock, err := a.queueClocks(ctx)
	if err != nil {
		return err
	}
	dir, err := a.directory(ctx)
	if err != nil {
		return err
	}
	for _, stale := range open {
		q, ok := byID[stale.QueueID]
		if !ok {
			continue
		}
		// Re-read under the lock: someone may have accepted or closed it since
		// the list was loaded (sending mail for earlier tickets takes time).
		a.wmu.Lock()
		t, err := a.Store.Tickets.Get(ctx, stale.ID)
		if err != nil || !slices.Contains(store.OpenStatuses, any(string(t.Status))) {
			a.wmu.Unlock()
			continue
		}
		step := flow.Next(t, q, dir, flow.Elapsed(clock(q)), a.now())
		if step.Level == t.Level && !step.Ping {
			a.wmu.Unlock()
			continue
		}
		from := t.Level
		send := a.climb(&t, q, dir, from, step.Level, step.Ping)
		t.UpdatedAt = a.now()
		err = a.Store.Tickets.Put(ctx, t)
		a.wmu.Unlock()
		if err != nil {
			return err
		}
		action := "escalate"
		if step.Ping {
			action = "remind"
		}
		a.event(ctx, t, action, "system", fmt.Sprint(from), fmt.Sprint(t.Level), map[string]any{"why": step.Reason})
		a.Hub.Publish(hub.Event{Type: "ticket.updated", StationID: t.StationID, QueueID: t.QueueID, Data: t})
		st, _ := a.Store.Stations.Get(ctx, t.StationID)
		send(ctx, st)
	}
	a.RefreshAndons(ctx)
	a.TickDocs(ctx)
	if _, err := a.FlushOutbox(ctx); err != nil {
		slog.Error("outbox", "err", err)
	}
	return nil
}

// RefreshAndons recomputes every andon's color, saves changes, broadcasts, and
// pushes to physical lights.
func (a *App) RefreshAndons(ctx context.Context) {
	open, err := a.Store.Tickets.Find(ctx, store.Filter{"status": store.OpenStatuses})
	if err != nil {
		return
	}
	andons, err := a.Store.Andons.Find(ctx, nil)
	if err != nil {
		return
	}
	qs, _ := a.Store.Queues.Find(ctx, nil)
	sts, _ := a.Store.Stations.Find(ctx, nil)
	queues := map[string]model.Queue{}
	for _, q := range qs {
		queues[q.ID] = q
	}
	stations := map[string]model.Station{}
	for _, st := range sts {
		stations[st.ID] = st
	}
	for _, an := range andons {
		s := escalation.AndonState(an, open)
		c := flow.LightColor(an, open, queues, stations)
		if s != an.State || c != an.Color {
			an.State, an.Color, an.UpdatedAt = s, c, a.now()
			_ = a.Store.Andons.Put(ctx, an)
			a.Hub.Publish(hub.Event{Type: "andon.changed", Data: an})
		}
		a.pushLight(ctx, an)
	}
}

// pushLight sends to the physical light only when the state differs from what
// was last pushed, in the background (Govee spacing can take seconds).
func (a *App) pushLight(ctx context.Context, an model.Andon) {
	if a.Lights == nil || an.GoveeDevice == "" {
		return
	}
	a.lightMu.Lock()
	if a.lightCur == nil {
		a.lightCur = map[string]string{}
	}
	phys := an.Color // "#rrggbb" of the requesting station, or "" = off
	if phys == "" && a.Cfg.IdleGreen {
		phys = model.AndonGreen
	}
	if phys == "" {
		phys = model.AndonOff
	}
	if a.lightCur[an.ID] == phys {
		a.lightMu.Unlock()
		return
	}
	a.lightCur[an.ID] = phys
	a.lightMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
		defer cancel()
		if err := a.Lights.Set(ctx, an.GoveeDevice, an.GoveeModel, phys); err != nil {
			a.lightMu.Lock()
			delete(a.lightCur, an.ID) // retry next tick
			a.lightMu.Unlock()
			if a.Ops != nil {
				_, _ = a.Ops.Alert(ctx, "govee:"+an.ID, fmt.Sprintf("andon %q (%s) failed: %v", an.Name, an.GoveeDevice, err))
			}
			return
		}
		an.LastSentAt = a.now()
		if cur, err := a.Store.Andons.Get(ctx, an.ID); err == nil {
			cur.LastSentAt = an.LastSentAt
			_ = a.Store.Andons.Put(ctx, cur)
		}
	}()
}

// TestAndon flashes a light red then restores its state (admin "test" button).
func (a *App) TestAndon(ctx context.Context, id string) error {
	an, err := a.Store.Andons.Get(ctx, id)
	if err != nil {
		return err
	}
	if a.Lights == nil || an.GoveeDevice == "" {
		return fmt.Errorf("%w: no physical light configured", ErrInvalid)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_ = a.Lights.Set(ctx, an.GoveeDevice, an.GoveeModel, model.AndonRed)
		time.Sleep(10 * time.Second)
		_ = a.Lights.Set(ctx, an.GoveeDevice, an.GoveeModel, an.State)
	}()
	return nil
}

// RunScheduler ticks until ctx is done, alerting ops if a tick fails.
func (a *App) RunScheduler(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	a.Housekeep(ctx)
	hk := time.NewTicker(6 * time.Hour)
	defer hk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-hk.C:
			a.Housekeep(ctx)
		case <-t.C:
			err := a.Tick(ctx)
			a.recordTick(err)
			if err != nil {
				slog.Error("tick", "err", err)
				if a.Ops != nil {
					_, _ = a.Ops.Alert(ctx, "tick", "escalation tick failed: "+err.Error())
				}
			}
		}
	}
}

// queueClocks returns, per queue, a working-time measure: inside a shift and
// outside the queue's break calendar. With no shifts configured it's wall time.
func (a *App) queueClocks(ctx context.Context) (func(model.Queue) escalation.Elapsed, error) {
	shifts, err := a.Store.Shifts.Find(ctx, nil)
	if err != nil {
		return nil, err
	}
	cals, err := a.Store.Calendars.Find(ctx, nil)
	if err != nil {
		return nil, err
	}
	base := workcal.Calendar{Loc: a.loc()}
	for _, s := range shifts {
		start, err := workcal.ParseHHMM(s.Start)
		if err != nil {
			slog.Warn("bad shift start", "shift", s.Name, "err", err)
			continue
		}
		base.Shifts = append(base.Shifts, workcal.Shift{Name: s.Name, Days: dayMask(s.Days), Start: start, Duration: s.Minutes})
	}
	byID := map[string]workcal.Breaks{}
	for _, c := range cals {
		b := workcal.Breaks{Days: dayMask(c.Days)}
		for _, br := range c.Breaks {
			st, err1 := workcal.ParseHHMM(br.Start)
			en, err2 := workcal.ParseHHMM(br.End)
			if err1 == nil && err2 == nil {
				b.Windows = append(b.Windows, workcal.Window{Start: st, End: en})
			}
		}
		byID[c.ID] = b
	}
	return func(q model.Queue) escalation.Elapsed {
		cal := base
		if b, ok := byID[q.CalendarID]; ok {
			cal.Breaks = []workcal.Breaks{b}
		}
		return cal.Worked
	}, nil
}

func dayMask(days []int) [7]bool {
	var m [7]bool
	for _, d := range days {
		if d >= 0 && d < 7 {
			m[d] = true
		}
	}
	return m
}

// ---------- timers ----------

var ErrTimerBusy = errors.New("this timer already has a lot running at this station")

// timerClock measures worked time for a timer: shifts minus its break calendar.
func (a *App) timerClock(ctx context.Context, t model.Timer) (timerrun.Elapsed, error) {
	clocks, err := a.queueClocks(ctx)
	if err != nil {
		return nil, err
	}
	// reuse the queue machinery: a timer's calendar works like a queue's
	return timerrun.Elapsed(clocks(model.Queue{CalendarID: t.CalendarID})), nil
}

// ListTimers returns timers usable at station (all active timers if "").
func (a *App) ListTimers(ctx context.Context, p Principal, station string) ([]model.Timer, error) {
	if p.User == nil {
		station = p.StationID
	}
	f := store.Filter{"active": {true}}
	if station != "" {
		f["stationIds"] = []any{station}
	}
	ts, err := a.Store.Timers.Find(ctx, f)
	if ts == nil {
		ts = []model.Timer{}
	}
	slices.SortFunc(ts, func(x, y model.Timer) int { return strings.Compare(x.Name, y.Name) })
	return ts, err
}

// OpenRuns returns running/paused runs, optionally for one station.
func (a *App) OpenRuns(ctx context.Context, p Principal, station string) ([]model.TimerRun, error) {
	if p.User == nil {
		station = p.StationID
	}
	f := store.Filter{"status": {timerrun.Running, timerrun.Paused}}
	if station != "" {
		f["stationId"] = []any{station}
	}
	rs, err := a.Store.TimerRuns.Find(ctx, f)
	if rs == nil {
		rs = []model.TimerRun{}
	}
	slices.SortFunc(rs, func(x, y model.TimerRun) int { return x.StartedAt.Compare(y.StartedAt) })
	return rs, err
}

type NewRun struct {
	TimerID   string `json:"timerId"`
	StationID string `json:"stationId"`
	Lot       string `json:"lot"`
}

func (a *App) StartRun(ctx context.Context, p Principal, in NewRun) (model.TimerRun, error) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	if p.User == nil && p.StationID != in.StationID {
		return model.TimerRun{}, ErrForbidden
	}
	t, err := a.Store.Timers.Get(ctx, in.TimerID)
	if err != nil {
		return model.TimerRun{}, fmt.Errorf("%w: timer", ErrNotFound)
	}
	st, err := a.Store.Stations.Get(ctx, in.StationID)
	if err != nil {
		return model.TimerRun{}, fmt.Errorf("%w: station", ErrNotFound)
	}
	if len(t.StationIDs) > 0 && !slices.Contains(t.StationIDs, st.ID) {
		return model.TimerRun{}, fmt.Errorf("%w: timer not used at this station", ErrInvalid)
	}
	busy, _ := a.Store.TimerRuns.Find(ctx, store.Filter{"timerId": {t.ID}, "stationId": {st.ID}, "status": {timerrun.Running, timerrun.Paused}})
	if len(busy) > 0 {
		return busy[0], ErrTimerBusy
	}
	r, err := timerrun.Start(model.NewID(), t, st.ID, st.Name, in.Lot, p.ActorID(), a.now())
	if err != nil {
		return r, err
	}
	r.Item, r.LotNumber, r.Qty, r.Unit = parseLot(r.Lot)
	if err := a.Store.TimerRuns.Put(ctx, r); err != nil {
		return r, err
	}
	a.Hub.Publish(hub.Event{Type: "timer.updated", StationID: r.StationID, Data: r})
	return r, nil
}

func (a *App) ActOnRun(ctx context.Context, p Principal, id string, cmd timerrun.Command) (model.TimerRun, error) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	r, err := a.Store.TimerRuns.Get(ctx, id)
	if err != nil {
		return r, err
	}
	if p.User == nil && p.StationID != r.StationID {
		return r, ErrForbidden
	}
	t, err := a.Store.Timers.Get(ctx, r.TimerID)
	if err != nil {
		return r, err
	}
	clock, err := a.timerClock(ctx, t)
	if err != nil {
		return r, err
	}
	nr, err := timerrun.Apply(r, cmd, p.ActorID(), a.now(), clock)
	if err != nil {
		return r, err
	}
	if err := a.Store.TimerRuns.Put(ctx, nr); err != nil {
		return r, err
	}
	a.Hub.Publish(hub.Event{Type: "timer.updated", StationID: nr.StationID, Data: nr})
	return nr, nil
}

// ---------- one-tap actions + status ----------

var ErrTaken = errors.New("someone already accepted this request")

// TokenView is what the one-tap page shows.
type TokenView struct {
	TicketID  string    `json:"ticketId"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Queue     string    `json:"queue"`
	Station   string    `json:"station"`
	Reason    string    `json:"reason"`
	Note      string    `json:"note"`
	Status    string    `json:"status"`
	Holder    string    `json:"holder"` // who accepted it, if anyone
	CreatedAt time.Time `json:"createdAt"`
	Open      bool      `json:"open"`
	CanPass   bool      `json:"canPass"`
}

func (a *App) tokenTicket(ctx context.Context, tok string) (acttoken.Claims, model.Ticket, error) {
	c, err := acttoken.Verify(a.Cfg.Secret, tok, a.now())
	if err != nil {
		return c, model.Ticket{}, fmt.Errorf("%w: %v", ErrUnauthorized, err)
	}
	t, err := a.Store.Tickets.Get(ctx, c.TicketID)
	return c, t, err
}

func (a *App) viewOf(ctx context.Context, c acttoken.Claims, t model.Ticket) TokenView {
	q, _ := a.Store.Queues.Get(ctx, t.QueueID)
	st, _ := a.Store.Stations.Get(ctx, t.StationID)
	v := TokenView{TicketID: t.ID, Email: c.Email, Queue: q.Name, Station: st.Name, Reason: t.Reason, Note: t.Note,
		Status: string(t.Status), CreatedAt: t.CreatedAt, Open: t.Open()}
	if u, err := store.One(ctx, a.Store.Users, store.Filter{"email": {c.Email}}); err == nil {
		v.Name = u.Name
	}
	if t.AssigneeID != "" {
		if u, err := a.Store.Users.Get(ctx, t.AssigneeID); err == nil {
			v.Holder = u.Name
		} else {
			v.Holder = strings.TrimPrefix(t.AssigneeID, "email:")
		}
	}
	v.CanPass = t.Status == ticket.Waiting && t.Level+1 < len(flow.Ladder(q))
	return v
}

// ViewByToken backs GET /act/:token.
func (a *App) ViewByToken(ctx context.Context, tok string) (TokenView, error) {
	c, t, err := a.tokenTicket(ctx, tok)
	if err != nil {
		return TokenView{}, err
	}
	return a.viewOf(ctx, c, t), nil
}

// ActByToken: accept | onmyway | pass, as the link's recipient, no sign-in.
func (a *App) ActByToken(ctx context.Context, tok, action string) (TokenView, error) {
	a.wmu.Lock()
	v, changed, err := a.actByToken(ctx, tok, action)
	a.wmu.Unlock()
	if changed {
		a.RefreshAndons(ctx)
	}
	return v, err
}

func (a *App) actByToken(ctx context.Context, tok, action string) (TokenView, bool, error) {
	c, t, err := a.tokenTicket(ctx, tok)
	if err != nil {
		return TokenView{}, false, err
	}
	actor := "email:" + c.Email
	if u, err := store.One(ctx, a.Store.Users, store.Filter{"email": {c.Email}}); err == nil && u.Active {
		actor = u.ID
	}
	q, err := a.Store.Queues.Get(ctx, t.QueueID)
	if err != nil {
		return TokenView{}, false, err
	}
	switch action {
	case "accept", "onmyway":
		if t.Status != ticket.Waiting {
			if t.AssigneeID == actor {
				return a.viewOf(ctx, c, t), false, nil // already theirs
			}
			return a.viewOf(ctx, c, t), false, ErrTaken
		}
		nt, err := ticket.Apply(t, q.Rules(), ticket.Command{Action: ticket.Accept, ActorID: actor, At: a.now()})
		if err != nil {
			return TokenView{}, false, err
		}
		if err := a.Store.Tickets.Put(ctx, nt); err != nil {
			return TokenView{}, false, err
		}
		a.event(ctx, nt, "accept", actor, string(t.Status), string(nt.Status), map[string]any{"via": "link", "onMyWay": action == "onmyway"})
		a.Hub.Publish(hub.Event{Type: "ticket.updated", StationID: nt.StationID, QueueID: nt.QueueID, Data: nt})
		return a.viewOf(ctx, c, nt), true, nil
	case "pass":
		// "Can't — pass it on": climb to the next rung now.
		ladder := flow.Ladder(q)
		if t.Status != ticket.Waiting || t.Level+1 >= len(ladder) {
			return a.viewOf(ctx, c, t), false, fmt.Errorf("%w: nothing to pass to", ErrInvalid)
		}
		dir, _ := a.directory(ctx)
		from := t.Level
		send := a.climb(&t, q, dir, from, from+1, false)
		t.UpdatedAt = a.now()
		if err := a.Store.Tickets.Put(ctx, t); err != nil {
			return TokenView{}, false, err
		}
		a.event(ctx, t, "escalate", actor, fmt.Sprint(from), fmt.Sprint(t.Level), map[string]any{"why": "passed on by " + c.Email})
		a.Hub.Publish(hub.Event{Type: "ticket.updated", StationID: t.StationID, QueueID: t.QueueID, Data: t})
		st, _ := a.Store.Stations.Get(ctx, t.StationID)
		go send(context.WithoutCancel(ctx), st)
		return a.viewOf(ctx, c, t), true, nil
	}
	return TokenView{}, false, fmt.Errorf("%w: action must be accept, onmyway or pass", ErrInvalid)
}

// StatusItem is one entry of the who's-working bar.
type StatusItem struct {
	TicketID  string    `json:"ticketId"`
	Person    string    `json:"person,omitempty"`
	PersonID  string    `json:"personId,omitempty"`
	Queue     string    `json:"queue"`
	QueueID   string    `json:"queueId"`
	Station   string    `json:"station"`
	StationID string    `json:"stationId"`
	Status    string    `json:"status"`
	Level     int       `json:"level"`
	Rung      string    `json:"rung"`
	Color     string    `json:"color"` // station color
	Since     time.Time `json:"since"`
}

// Status: who is working what, and what's still waiting (oldest first).
func (a *App) Status(ctx context.Context) (working, waiting []StatusItem, err error) {
	open, err := a.Store.Tickets.Find(ctx, store.Filter{"status": store.OpenStatuses})
	if err != nil {
		return nil, nil, err
	}
	qs, _ := a.Store.Queues.Find(ctx, nil)
	sts, _ := a.Store.Stations.Find(ctx, nil)
	us, _ := a.Store.Users.Find(ctx, nil)
	qn, sn, un := map[string]model.Queue{}, map[string]model.Station{}, map[string]string{}
	for _, q := range qs {
		qn[q.ID] = q
	}
	for _, s := range sts {
		sn[s.ID] = s
	}
	for _, u := range us {
		un[u.ID] = u.Name
	}
	working, waiting = []StatusItem{}, []StatusItem{}
	for _, t := range open {
		q, st := qn[t.QueueID], sn[t.StationID]
		it := StatusItem{TicketID: t.ID, Queue: q.Name, QueueID: q.ID, Station: st.Name, StationID: st.ID, Status: string(t.Status), Level: t.Level, Color: st.Color, Since: t.CreatedAt}
		if l := flow.Ladder(q); t.Level < len(l) {
			it.Rung = l[t.Level].Label
		}
		if t.Status == ticket.Waiting {
			waiting = append(waiting, it)
			continue
		}
		it.PersonID = t.AssigneeID
		it.Person = un[t.AssigneeID]
		if it.Person == "" {
			it.Person = strings.TrimPrefix(t.AssigneeID, "email:")
		}
		if !t.AcceptedAt.IsZero() {
			it.Since = t.AcceptedAt
		}
		working = append(working, it)
	}
	slices.SortFunc(working, func(x, y StatusItem) int { return x.Since.Compare(y.Since) })
	slices.SortFunc(waiting, func(x, y StatusItem) int {
		if x.Level != y.Level {
			return y.Level - x.Level
		}
		return x.Since.Compare(y.Since)
	})
	return working, waiting, nil
}

// DesktopToken creates a 180-day session for the tray app.
func (a *App) DesktopToken(ctx context.Context, p Principal, ua string) (string, error) {
	if p.User == nil {
		return "", ErrForbidden
	}
	tok := randomToken()
	now := a.now()
	err := a.Store.Sessions.Put(ctx, model.Session{ID: tokenHash(tok), UserID: p.User.ID, ExpiresAt: now.Add(180 * 24 * time.Hour), CreatedAt: now, UserAgent: "desktop: " + ua, Scope: model.ScopeDesktop})
	return tok, err
}

// Alert is a waiting request the user has been notified about.
type Alert struct {
	Kind string `json:"kind"` // "request" | "doc"
	StatusItem
	Reason string `json:"reason"`
	Note   string `json:"note"`
	ActURL string `json:"actUrl"`
}

func (a *App) MyAlerts(ctx context.Context, p Principal) ([]Alert, error) {
	if p.User == nil {
		return nil, ErrForbidden
	}
	_, waiting, err := a.Status(ctx)
	if err != nil {
		return nil, err
	}
	me := strings.ToLower(p.User.Email)
	out := []Alert{}
	for _, w := range waiting {
		t, err := a.Store.Tickets.Get(ctx, w.TicketID)
		if err != nil {
			continue
		}
		hit := false
		for _, e := range t.Pushed { // only rungs with desktop pop-ups
			if strings.EqualFold(e, me) {
				hit = true
				break
			}
		}
		if hit {
			out = append(out, Alert{Kind: "request", StatusItem: w, Reason: t.Reason, Note: t.Note, ActURL: a.ActLink(t.ID, me)})
		}
	}
	out = append(out, a.testAlertsFor(strings.ToLower(p.User.Email))...)
	// documents waiting on me (desktop pop-up + Open button); a reminder re-pops it
	docs, _ := a.ListDocs(ctx, p, "waiting")
	for _, d := range docs {
		if d.Status != DocInReview {
			continue
		}
		out = append(out, Alert{Kind: "doc", StatusItem: StatusItem{TicketID: "doc:" + d.ID, Queue: d.RouteName, Station: d.Title, Since: d.StepAt, Level: d.RemindCount, Rung: stepLabel(d, d.Step)},
			Reason: "From " + d.CreatedName, ActURL: strings.TrimRight(a.Cfg.PublicURL, "/") + "/docs/" + d.ID})
	}
	return out, nil
}
