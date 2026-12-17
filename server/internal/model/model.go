// Package model holds the persisted document types. JSON tags match the web
// client's types (web/lib/api/types.ts); BSON tags match the Mongo layout in
// NOTES §2. Durations are stored as integer seconds.
package model

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
)

// NewID returns a random 24-hex-char id (same width as a Mongo ObjectID).
func NewID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

const (
	RoleAdmin      = "admin"
	RoleSupervisor = "supervisor"
	RoleResponder  = "responder"
)

type User struct {
	ID       string   `json:"id" bson:"_id"`
	Email    string   `json:"email" bson:"email"`
	Name     string   `json:"name" bson:"name"`
	Roles    []string `json:"roles" bson:"roles"`
	Active   bool     `json:"active" bson:"active"`
	QueueIDs []string `json:"queueIds" bson:"queueIds"`
	// People directory (spreadsheet import): drives manager-of / dept / role targets.
	Department string `json:"department" bson:"department"`
	Title      string `json:"title" bson:"title"`
	ManagerID  string `json:"managerId" bson:"managerId"`
	Phone      string `json:"phone" bson:"phone"`
	// Hours: the shift this person works. Hunt groups, departments and titles
	// skip people who are off shift or away (unless nobody else is on).
	ShiftID   string    `json:"shiftId" bson:"shiftId"`
	Away      bool      `json:"away" bson:"away"` // vacation / out: skipped like off-shift
	SfiqID    string    `json:"sfiqId,omitempty" bson:"sfiqId,omitempty"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (u User) GetID() string { return u.ID }

func (u User) Has(role string) bool {
	for _, r := range u.Roles {
		if r == role || r == RoleAdmin {
			return true
		}
	}
	return false
}

type Challenge struct {
	ID        string    `json:"id" bson:"_id"` // = email
	Email     string    `json:"email" bson:"email"`
	CodeHash  string    `json:"-" bson:"codeHash"`
	ExpiresAt time.Time `json:"expiresAt" bson:"expiresAt"`
	Attempts  int       `json:"attempts" bson:"attempts"`
	Used      bool      `json:"used" bson:"used"`
	SentAt    time.Time `json:"sentAt" bson:"sentAt"`
}

func (c Challenge) GetID() string { return c.ID }

// Session is a person login or a paired kiosk. ID is the SHA-256 of the token.
type Session struct {
	ID        string    `json:"-" bson:"_id"`
	UserID    string    `json:"userId,omitempty" bson:"userId,omitempty"`
	StationID string    `json:"stationId,omitempty" bson:"stationId,omitempty"`
	ExpiresAt time.Time `json:"expiresAt" bson:"expiresAt"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UserAgent string    `json:"userAgent" bson:"userAgent"`
	// Scope limits what the session may do. "desktop" (tray app token kept in
	// a file on the PC) can only read that person's alerts.
	Scope string `json:"scope,omitempty" bson:"scope,omitempty"`
}

const ScopeDesktop = "desktop"

func (s Session) GetID() string { return s.ID }

// Pairing is a one-time code an admin creates to pair a tablet to a station.
type Pairing struct {
	ID        string    `json:"-" bson:"_id"` // SHA-256 of the code
	StationID string    `json:"stationId" bson:"stationId"`
	ExpiresAt time.Time `json:"expiresAt" bson:"expiresAt"`
}

func (p Pairing) GetID() string { return p.ID }

type Queue struct {
	ID                string              `json:"id" bson:"_id"`
	Name              string              `json:"name" bson:"name"`
	Notify            map[string][]string `json:"notify" bson:"notify"` // "1","2",... → emails
	Reasons           []string            `json:"reasons" bson:"reasons"`
	Results           []string            `json:"results" bson:"results"`
	ReasonRequired    bool                `json:"reasonRequired" bson:"reasonRequired"`
	ResultRequired    bool                `json:"resultRequired" bson:"resultRequired"`
	MultipleAllowed   bool                `json:"multipleAllowed" bson:"multipleAllowed"`
	CancelAllowed     bool                `json:"cancelAllowed" bson:"cancelAllowed"`
	WaitingWarnAfter  int                 `json:"waitingWarnAfter" bson:"waitingWarnAfter"`   // seconds
	AssignedWarnAfter int                 `json:"assignedWarnAfter" bson:"assignedWarnAfter"` // seconds
	AutoEscalateAfter int                 `json:"autoEscalateAfter" bson:"autoEscalateAfter"` // seconds
	DepthThreshold    int                 `json:"depthThreshold" bson:"depthThreshold"`
	Escalation        []any               `json:"escalation" bson:"escalation"`
	OnlineUserIDs     []string            `json:"onlineUserIds" bson:"onlineUserIds"`
	CalendarID        string              `json:"calendarId" bson:"calendarId"` // break calendar; "" = shifts only
	// Comms flow (docs/COMMS.md). Empty Ladder = derived from the legacy
	// notify/timer fields above, so old queues keep working unchanged.
	Ladder    []Rung    `json:"ladder" bson:"ladder"`
	StopOn    string    `json:"stopOn" bson:"stopOn"`     // "accept" (default) | "complete": when the ladder stops climbing
	Repeat    int       `json:"repeat" bson:"repeat"`     // seconds; re-ping everyone reached after the last rung (0 = never)
	SkipBusy  bool      `json:"skipBusy" bson:"skipBusy"` // jump a rung whose people are all busy on other open requests
	Color     string    `json:"color" bson:"color"`       // "#rrggbb" for this comm in the UI
	Message   string    `json:"message" bson:"message"`   // default message; {station} {note} {reason} {queue}
	SfiqID    string    `json:"sfiqId,omitempty" bson:"sfiqId,omitempty"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (q Queue) GetID() string { return q.ID }

func (q Queue) Rules() ticket.QueueRules {
	return ticket.QueueRules{ReasonRequired: q.ReasonRequired, ResultRequired: q.ResultRequired, CancelAllowed: q.CancelAllowed}
}

type Station struct {
	ID             string    `json:"id" bson:"_id"`
	Name           string    `json:"name" bson:"name"`
	LineID         string    `json:"lineId" bson:"lineId"`
	Order          int       `json:"order" bson:"order"`
	QueueIDs       []string  `json:"queueIds" bson:"queueIds"`
	AndonIDs       []string  `json:"andonIds" bson:"andonIds"`
	RequireConfirm bool      `json:"requireConfirm" bson:"requireConfirm"`
	Color          string    `json:"color" bson:"color"` // "#rrggbb": responder-area lights show this when this station needs them
	SfiqID         string    `json:"sfiqId,omitempty" bson:"sfiqId,omitempty"`
	CreatedAt      time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (s Station) GetID() string { return s.ID }

// Andon states.
const (
	AndonGreen  = "green"  // nothing open
	AndonYellow = "yellow" // open tickets, none overdue
	AndonRed    = "red"    // something overdue / escalated
	AndonOff    = "off"
)

type Andon struct {
	ID          string    `json:"id" bson:"_id"`
	Name        string    `json:"name" bson:"name"`
	GoveeDevice string    `json:"goveeDevice" bson:"goveeDevice"`
	GoveeModel  string    `json:"goveeModel" bson:"goveeModel"`
	StationIDs  []string  `json:"stationIds" bson:"stationIds"` // light shows tickets raised at these stations
	QueueIDs    []string  `json:"queueIds" bson:"queueIds"`     // ...and tickets waiting in these queues (responder-side lights)
	State       string    `json:"state" bson:"state"`
	Color       string    `json:"color" bson:"color"` // what the light shows now: "#rrggbb" or "" (off)
	LastSentAt  time.Time `json:"lastSentAt,omitzero" bson:"lastSentAt,omitempty"`
	SfiqID      string    `json:"sfiqId,omitempty" bson:"sfiqId,omitempty"`
	CreatedAt   time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (a Andon) GetID() string { return a.ID }

type Ticket = ticket.Ticket

// TicketEvent is append-only; Metabase reads it.
type TicketEvent struct {
	ID       string         `json:"id" bson:"_id"`
	TicketID string         `json:"ticketId" bson:"ticketId"`
	QueueID  string         `json:"queueId" bson:"queueId"`
	Action   string         `json:"action" bson:"action"`
	ActorID  string         `json:"actorId" bson:"actorId"`
	From     string         `json:"from" bson:"from"`
	To       string         `json:"to" bson:"to"`
	At       time.Time      `json:"at" bson:"at"`
	Payload  map[string]any `json:"payload,omitempty" bson:"payload,omitempty"`
}

func (e TicketEvent) GetID() string { return e.ID }

type NotificationLog struct {
	ID       string    `json:"id" bson:"_id"`
	TicketID string    `json:"ticketId" bson:"ticketId"`
	Level    int       `json:"level" bson:"level"`
	To       []string  `json:"to" bson:"to"`
	Subject  string    `json:"subject" bson:"subject"`
	Error    string    `json:"error,omitempty" bson:"error,omitempty"`
	At       time.Time `json:"at" bson:"at"`
}

func (n NotificationLog) GetID() string { return n.ID }

// Shift is a plant shift. Escalation clocks only run inside shifts.
type Shift struct {
	ID        string    `json:"id" bson:"_id"`
	Name      string    `json:"name" bson:"name"`
	Days      []int     `json:"days" bson:"days"`   // 0=Sunday..6=Saturday
	Start     string    `json:"start" bson:"start"` // "06:30"
	Minutes   int       `json:"minutes" bson:"minutes"`
	SfiqID    string    `json:"sfiqId,omitempty" bson:"sfiqId,omitempty"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (s Shift) GetID() string { return s.ID }

type Break struct {
	Name  string `json:"name" bson:"name"`
	Start string `json:"start" bson:"start"` // "11:45"
	End   string `json:"end" bson:"end"`     // "12:15"
}

// BreakCalendar is a named set of daily breaks (Hand Labor, Machines, ...).
type BreakCalendar struct {
	ID        string    `json:"id" bson:"_id"`
	Name      string    `json:"name" bson:"name"`
	Days      []int     `json:"days" bson:"days"`
	Breaks    []Break   `json:"breaks" bson:"breaks"`
	SfiqID    string    `json:"sfiqId,omitempty" bson:"sfiqId,omitempty"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (c BreakCalendar) GetID() string { return c.ID }

// Timer is a per-lot job stopwatch definition (Hand Labor, Parts Prep, ...).
type Timer struct {
	ID         string   `json:"id" bson:"_id"`
	Name       string   `json:"name" bson:"name"`
	StationIDs []string `json:"stationIds" bson:"stationIds"`
	CalendarID string   `json:"calendarId" bson:"calendarId"` // breaks excluded from worked time
	Active     bool     `json:"active" bson:"active"`
	// NotGoodReasons are quick-picks when a lot is completed "not good" (Other = free text).
	NotGoodReasons []string  `json:"notGoodReasons" bson:"notGoodReasons"`
	SfiqID         string    `json:"sfiqId,omitempty" bson:"sfiqId,omitempty"`
	CreatedAt      time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (t Timer) GetID() string { return t.ID }

// TimerRun is one timed lot. Imported history and (later) live runs share it,
// so Metabase sees one continuous table.
type TimerRun struct {
	ID            string    `json:"id" bson:"_id"`
	TimerID       string    `json:"timerId" bson:"timerId"`
	TimerName     string    `json:"timerName" bson:"timerName"`
	StationID     string    `json:"stationId" bson:"stationId"`
	StationName   string    `json:"stationName" bson:"stationName"`
	Lot           string    `json:"lot" bson:"lot"`             // as entered, e.g. "9589R1-2330614-20CS"
	Item          string    `json:"item" bson:"item"`           // parsed when Lot is ITEM-LOT-QTY[UNIT]
	LotNumber     string    `json:"lotNumber" bson:"lotNumber"` // "2330614"
	Qty           int       `json:"qty" bson:"qty"`
	Unit          string    `json:"unit" bson:"unit"` // "CS", "PCS"
	StartedAt     time.Time `json:"startedAt" bson:"startedAt"`
	CompletedAt   time.Time `json:"completedAt,omitzero" bson:"completedAt,omitempty"`
	Completed     bool      `json:"completed" bson:"completed"`
	Good          bool      `json:"good" bson:"good"`
	NotGoodReason string    `json:"notGoodReason,omitempty" bson:"notGoodReason,omitempty"`
	Status        string    `json:"status" bson:"status"` // running | paused | completed | cancelled
	Segments      []Segment `json:"segments,omitempty" bson:"segments,omitempty"`
	StartedBy     string    `json:"startedBy,omitempty" bson:"startedBy,omitempty"`
	CompletedBy   string    `json:"completedBy,omitempty" bson:"completedBy,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt,omitzero" bson:"updatedAt,omitempty"`
	WallSeconds   int       `json:"wallSeconds" bson:"wallSeconds"`
	WorkedSeconds int       `json:"workedSeconds" bson:"workedSeconds"` // in-shift, outside breaks
	SfiqSeconds   int       `json:"sfiqSeconds" bson:"sfiqSeconds"`     // SFIQ's own Duration, for reconciliation
	Source        string    `json:"source" bson:"source"`               // "sfiq" | "live"
	SfiqID        string    `json:"sfiqId,omitempty" bson:"sfiqId,omitempty"`
}

func (r TimerRun) GetID() string { return r.ID }

// Segment is a stretch when the stopwatch was running. End is zero while running.
type Segment struct {
	Start time.Time `json:"start" bson:"start"`
	End   time.Time `json:"end,omitzero" bson:"end,omitempty"`
}

// Line groups stations for the TV board ("Packaging Machines", "Hand Labor", ...).
type Line struct {
	ID         string    `json:"id" bson:"_id"`
	Name       string    `json:"name" bson:"name"`
	StationIDs []string  `json:"stationIds" bson:"stationIds"`
	Order      int       `json:"order" bson:"order"`
	SfiqID     string    `json:"sfiqId,omitempty" bson:"sfiqId,omitempty"`
	CreatedAt  time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (l Line) GetID() string { return l.ID }

// Channel is instruction text shown on station screens.
type Channel struct {
	ID         string    `json:"id" bson:"_id"`
	Name       string    `json:"name" bson:"name"`
	Body       string    `json:"body" bson:"body"`
	StationIDs []string  `json:"stationIds" bson:"stationIds"`
	SfiqID     string    `json:"sfiqId,omitempty" bson:"sfiqId,omitempty"`
	CreatedAt  time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (c Channel) GetID() string { return c.ID }

// AuditEntry records an admin change (who, what, before/after).
type AuditEntry struct {
	ID         string    `json:"id" bson:"_id"`
	ActorID    string    `json:"actorId" bson:"actorId"`
	ActorEmail string    `json:"actorEmail" bson:"actorEmail"`
	Collection string    `json:"collection" bson:"collection"`
	DocID      string    `json:"docId" bson:"docId"`
	Action     string    `json:"action" bson:"action"`   // create | update | delete
	Changed    []string  `json:"changed" bson:"changed"` // top-level fields that differ
	Before     any       `json:"before,omitempty" bson:"before,omitempty"`
	After      any       `json:"after,omitempty" bson:"after,omitempty"`
	At         time.Time `json:"at" bson:"at"`
}

func (a AuditEntry) GetID() string { return a.ID }

// OutboxMessage is an email that couldn't be sent (e.g. internet outage).
// The scheduler retries it; when finally sent late, it's marked as delayed.
type OutboxMessage struct {
	ID        string    `json:"id" bson:"_id"`
	Kind      string    `json:"kind" bson:"kind"` // "alert"
	TicketID  string    `json:"ticketId,omitempty" bson:"ticketId,omitempty"`
	Level     int       `json:"level" bson:"level"`
	To        []string  `json:"to" bson:"to"`
	Subject   string    `json:"subject" bson:"subject"`
	Text      string    `json:"text" bson:"text"`
	HTML      string    `json:"html,omitempty" bson:"html,omitempty"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	Attempts  int       `json:"attempts" bson:"attempts"`
	LastTry   time.Time `json:"lastTry" bson:"lastTry"`
	LastError string    `json:"lastError" bson:"lastError"`
	Sent      bool      `json:"sent" bson:"sent"`
	SentAt    time.Time `json:"sentAt,omitzero" bson:"sentAt,omitempty"`
}

func (o OutboxMessage) GetID() string { return o.ID }

// Rung is one step of a comms ladder. Rungs are cumulative: people reached
// earlier stay on the request.
type Rung struct {
	At       int      `json:"at" bson:"at"`             // seconds of working time after the request is raised
	Label    string   `json:"label" bson:"label"`       // e.g. "Dept manager"
	Notify   []string `json:"notify" bson:"notify"`     // targets: group:Name, group:Name/all, user:email, email:addr, dept:Name, manager-of:<target>, role:Title
	Channels []string `json:"channels" bson:"channels"` // screen, email, push, sms, call, teams (unbuilt ones are logged as skipped)
	Andon    string   `json:"andon" bson:"andon"`       // "" = station color, "red", or "#rrggbb"
}

// Group is a hunt group: who gets the first rung for a department.
type Group struct {
	ID        string    `json:"id" bson:"_id"`
	Name      string    `json:"name" bson:"name"`
	MemberIDs []string  `json:"memberIds" bson:"memberIds"` // users, in call order
	Emails    []string  `json:"emails" bson:"emails"`       // extra addresses (shared mailboxes, distribution lists)
	Strategy  string    `json:"strategy" bson:"strategy"`   // "all" (default) | "first-available"
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (g Group) GetID() string { return g.ID }

// Attachment holds a file's bytes (kept in Mongo so backups cover it).
type Attachment struct {
	ID        string    `json:"id" bson:"_id"`
	TicketID  string    `json:"ticketId" bson:"ticketId"`
	DocID     string    `json:"docId,omitempty" bson:"docId,omitempty"` // set instead of TicketID for routed documents
	Name      string    `json:"name" bson:"name"`
	Type      string    `json:"type" bson:"type"`
	Size      int       `json:"size" bson:"size"`
	By        string    `json:"by" bson:"by"`
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	Data      []byte    `json:"-" bson:"data"`
}

func (a Attachment) GetID() string { return a.ID }

// Settings is the plant-wide configuration (one document, ID "plant").
type Settings struct {
	ID        string `json:"-" bson:"_id"`
	PlantName string `json:"plantName" bson:"plantName"`
	TimeZone  string `json:"timeZone" bson:"timeZone"` // IANA, e.g. America/New_York; every clock, shift and break uses it
	// ActivityWebhook: Discord channel webhook for the running request log and
	// server up/down notices. Only admins see it; "" on save keeps it, "off" clears it.
	ActivityWebhook string    `json:"activityWebhook,omitempty" bson:"activityWebhook"`
	ActivitySet     bool      `json:"activityWebhookSet" bson:"-"`
	UpdatedAt       time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (s Settings) GetID() string { return s.ID }

// ---------- document routing ----------

// RouteStep is one approval step. Approvers are ladder targets
// (group:, user:, dept:, role:, manager-of:, email:).
type RouteStep struct {
	Label        string   `json:"label" bson:"label"`
	Approvers    []string `json:"approvers" bson:"approvers"`
	Mode         string   `json:"mode" bson:"mode"`                 // "any" (first approval moves on) | "all"
	RemindMins   int      `json:"remindMins" bson:"remindMins"`     // remind the waiting approvers after this long (0 = never)
	RepeatRemind bool     `json:"repeatRemind" bson:"repeatRemind"` // keep reminding every RemindMins until they decide
	EscalateMins int      `json:"escalateMins" bson:"escalateMins"` // then also notify EscalateTo (0 = never)
	EscalateTo   []string `json:"escalateTo" bson:"escalateTo"`
}

// DocRoute is a reusable approval route ("Deviation", "Purchase over $5k").
type DocRoute struct {
	ID          string      `json:"id" bson:"_id"`
	Name        string      `json:"name" bson:"name"`
	Description string      `json:"description" bson:"description"`
	Steps       []RouteStep `json:"steps" bson:"steps"`
	Active      bool        `json:"active" bson:"active"`
	// BusinessHours holds reminders, escalations and due-date nudges until
	// Mon–Fri 7:00–17:00 plant time (the clocks keep running).
	BusinessHours bool `json:"businessHours" bson:"businessHours"`
	// DefaultDueDays pre-fills a due date when sending (0 = none).
	DefaultDueDays int       `json:"defaultDueDays" bson:"defaultDueDays"`
	CreatedAt      time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt" bson:"updatedAt"`
}

func (r DocRoute) GetID() string { return r.ID }

type DocDecision struct {
	Step     int       `json:"step" bson:"step"`
	By       string    `json:"by" bson:"by"` // user id
	ByName   string    `json:"byName" bson:"byName"`
	Decision string    `json:"decision" bson:"decision"` // approve | reject | comment | withdraw | escalated | reminded
	Note     string    `json:"note" bson:"note"`
	At       time.Time `json:"at" bson:"at"`
}

// DocRequest is one document moving through a route.
type DocRequest struct {
	ID          string           `json:"id" bson:"_id"`
	Title       string           `json:"title" bson:"title"`
	Note        string           `json:"note" bson:"note"`
	RouteID     string           `json:"routeId" bson:"routeId"`
	RouteName   string           `json:"routeName" bson:"routeName"`
	Steps       []RouteStep      `json:"steps" bson:"steps"`   // snapshot when submitted
	Status      string           `json:"status" bson:"status"` // in_review | approved | rejected | withdrawn
	Step        int              `json:"step" bson:"step"`
	StepAt      time.Time        `json:"stepAt" bson:"stepAt"`
	Waiting     []string         `json:"waiting" bson:"waiting"`         // emails still to decide on this step
	Approved    []string         `json:"approved" bson:"approved"`       // emails that approved this step
	Involved    []string         `json:"involved" bson:"involved"`       // everyone ever asked (can view)
	Reminded    int              `json:"-" bson:"reminded"`              // step index last reminded (-1 none)
	RemindCount int              `json:"remindCount" bson:"remindCount"` // reminders sent on the current step
	LastRemind  time.Time        `json:"lastRemindAt,omitzero" bson:"lastRemindAt,omitempty"`
	DueAt       time.Time        `json:"dueAt,omitzero" bson:"dueAt,omitempty"` // optional, set by the sender
	DueSoonSent bool             `json:"-" bson:"dueSoonSent"`
	LastOverdue time.Time        `json:"-" bson:"lastOverdue,omitempty"`
	BusinessHrs bool             `json:"businessHours" bson:"businessHours"` // copied from the route
	Escalated   int              `json:"-" bson:"escalated"`                 // step index last escalated (-1 none)
	Files       []ticket.FileRef `json:"files" bson:"files"`
	Decisions   []DocDecision    `json:"decisions" bson:"decisions"`
	CreatedBy   string           `json:"createdBy" bson:"createdBy"`
	CreatedName string           `json:"createdName" bson:"createdName"`
	CreatedAt   time.Time        `json:"createdAt" bson:"createdAt"`
	UpdatedAt   time.Time        `json:"updatedAt" bson:"updatedAt"`
	ClosedAt    time.Time        `json:"closedAt,omitzero" bson:"closedAt,omitempty"`
}

func (d DocRequest) GetID() string { return d.ID }
