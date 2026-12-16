package store

import "github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"

type (
	userT      = model.User
	challengeT = model.Challenge
	sessionT   = model.Session
	pairingT   = model.Pairing
	queueT     = model.Queue
	stationT   = model.Station
	andonT     = model.Andon
	ticketT    = model.Ticket
	eventT     = model.TicketEvent
	notifT     = model.NotificationLog
	shiftT     = model.Shift
	calT       = model.BreakCalendar
	timerT     = model.Timer
	runT       = model.TimerRun
	lineT      = model.Line
	chanT      = model.Channel
	auditT     = model.AuditEntry
	outboxT    = model.OutboxMessage
	groupT     = model.Group
	attachT    = model.Attachment
	settingsT  = model.Settings
	routeT     = model.DocRoute
	docT       = model.DocRequest
)
