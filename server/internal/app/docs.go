package app

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/flow"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/hub"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/mail"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/store"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
)

// Document routing: a document goes through a route's steps; each step's
// approvers (same targets as ladders) approve or reject. Reject ends it;
// approval at the last step finishes it. Reminders and escalation are on
// wall-clock minutes (paperwork isn't shift-bound).

const (
	DocInReview  = "in_review"
	DocApproved  = "approved"
	DocRejected  = "rejected"
	DocWithdrawn = "withdrawn"
	DocChanges   = "changes_requested" // sent back to the sender; resubmit returns it to the same step
)

type NewDoc struct {
	Title   string `json:"title"`
	Note    string `json:"note"`
	RouteID string `json:"routeId"`
	DueDate string `json:"dueDate"` // optional YYYY-MM-DD (plant time; due 17:00 that day)
}

// dueAt parses a YYYY-MM-DD due date as 17:00 plant time.
func (a *App) dueAt(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, nil
	}
	t, err := time.ParseInLocation("2006-01-02", v, a.loc())
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: due date must be YYYY-MM-DD", ErrInvalid)
	}
	return t.Add(17 * time.Hour), nil
}

// businessHours: Mon–Fri 7:00–17:00 plant time.
func (a *App) businessHours(t time.Time) bool {
	lt := t.In(a.loc())
	if lt.Weekday() == time.Saturday || lt.Weekday() == time.Sunday {
		return false
	}
	return lt.Hour() >= 7 && lt.Hour() < 17
}

func lower(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// canSeeDoc: the submitter, anyone it was routed to, supervisors and admins.
func canSeeDoc(p Principal, d model.DocRequest) bool {
	if p.User == nil {
		return false
	}
	if p.User.ID == d.CreatedBy || p.Has(model.RoleSupervisor) {
		return true
	}
	return slices.Contains(d.Involved, lower(p.User.Email))
}

// ListDocRoutes: active routes (any signed-in person can submit).
func (a *App) ListDocRoutes(ctx context.Context) ([]model.DocRoute, error) {
	rs, err := a.Store.DocRoutes.Find(ctx, nil)
	if err != nil {
		return nil, err
	}
	out := rs[:0]
	for _, r := range rs {
		if r.Active {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(x, y model.DocRoute) int { return strings.Compare(x.Name, y.Name) })
	return out, nil
}

// CheckRoute resolves every step now and returns readable problems.
func (a *App) CheckRoute(ctx context.Context, r model.DocRoute) []string {
	dir, err := a.directory(ctx)
	if err != nil {
		return []string{err.Error()}
	}
	var probs []string
	if strings.TrimSpace(r.Name) == "" {
		probs = append(probs, "Give the route a name.")
	}
	if len(r.Steps) == 0 {
		probs = append(probs, "Add at least one step.")
	}
	for i, s := range r.Steps {
		rc, p := dir.Resolve(s.Approvers)
		for _, x := range p {
			probs = append(probs, fmt.Sprintf("Step %d: %s", i+1, x))
		}
		if len(rc.Emails) == 0 && len(p) == 0 {
			probs = append(probs, fmt.Sprintf("Step %d: pick who approves.", i+1))
		}
		if len(s.EscalateTo) > 0 {
			if _, p := dir.Resolve(s.EscalateTo); len(p) > 0 {
				probs = append(probs, fmt.Sprintf("Step %d escalation: %s", i+1, strings.Join(p, "; ")))
			}
		}
	}
	return probs
}

func (a *App) SubmitDoc(ctx context.Context, p Principal, in NewDoc) (model.DocRequest, error) {
	if p.User == nil {
		return model.DocRequest{}, ErrForbidden
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return model.DocRequest{}, fmt.Errorf("%w: title required", ErrInvalid)
	}
	r, err := a.Store.DocRoutes.Get(ctx, in.RouteID)
	if err != nil {
		return model.DocRequest{}, err
	}
	if !r.Active || len(r.Steps) == 0 {
		return model.DocRequest{}, fmt.Errorf("%w: that route isn't available", ErrInvalid)
	}
	due, err := a.dueAt(in.DueDate)
	if err != nil {
		return model.DocRequest{}, err
	}
	now := a.now()
	if !due.IsZero() && due.Before(now) {
		return model.DocRequest{}, fmt.Errorf("%w: due date is in the past", ErrInvalid)
	}
	d := model.DocRequest{
		DueAt: due, BusinessHrs: r.BusinessHours,
		ID: model.NewID(), Title: in.Title, Note: strings.TrimSpace(in.Note), RouteID: r.ID, RouteName: r.Name,
		Steps: r.Steps, Status: DocInReview, Step: -1, Reminded: -1, Escalated: -1,
		Files: []ticket.FileRef{}, Decisions: []model.DocDecision{}, Waiting: []string{}, Approved: []string{}, Involved: []string{},
		CreatedBy: p.User.ID, CreatedName: p.User.Name, CreatedAt: now, UpdatedAt: now,
	}
	send, err := a.advance(ctx, &d)
	if err != nil {
		return d, err
	}
	if err := a.Store.Docs.Put(ctx, d); err != nil {
		return d, err
	}
	a.publishDoc(d)
	send(ctx)
	return d, nil
}

// advance moves d to the next step (or finishes it) and returns the sender.
func (a *App) advance(ctx context.Context, d *model.DocRequest) (func(context.Context), error) {
	d.Step++
	d.StepAt = a.now()
	d.Approved = []string{}
	d.Reminded, d.Escalated, d.RemindCount, d.LastRemind = -1, -1, 0, time.Time{}
	if d.Step >= len(d.Steps) {
		d.Status, d.ClosedAt, d.Waiting = DocApproved, a.now(), []string{}
		snap := *d
		return func(ctx context.Context) {
			a.docMail(ctx, snap, []string{a.creatorEmail(ctx, snap)}, "Approved: "+snap.Title,
				fmt.Sprintf("%q was approved by everyone on the %s route.", snap.Title, snap.RouteName))
		}, nil
	}
	dir, err := a.directory(ctx)
	if err != nil {
		return nil, err
	}
	s := d.Steps[d.Step]
	rc, probs := dir.Resolve(s.Approvers)
	if len(probs) > 0 {
		slog.Warn("doc route problem", "route", d.RouteName, "step", d.Step, "problems", probs)
	}
	if len(rc.Emails) == 0 {
		return nil, fmt.Errorf("%w: step %d (%s) has nobody to approve — fix the route", ErrInvalid, d.Step+1, stepLabel(*d, d.Step))
	}
	d.Waiting = rc.Emails
	for _, e := range rc.Emails {
		if !slices.Contains(d.Involved, e) {
			d.Involved = append(d.Involved, e)
		}
	}
	snap := *d
	return func(ctx context.Context) {
		a.docMail(ctx, snap, snap.Waiting, "Approval needed: "+snap.Title,
			fmt.Sprintf("%s sent %q for approval (%s, step %d of %d: %s).", snap.CreatedName, snap.Title, snap.RouteName, snap.Step+1, len(snap.Steps), stepLabel(snap, snap.Step)))
	}, nil
}

func stepLabel(d model.DocRequest, i int) string {
	if i >= 0 && i < len(d.Steps) && d.Steps[i].Label != "" {
		return d.Steps[i].Label
	}
	return fmt.Sprintf("Step %d", i+1)
}

// DecideDoc: approve | reject | comment (comment from anyone who can see it).
func (a *App) DecideDoc(ctx context.Context, p Principal, id, decision, note, to string) (model.DocRequest, error) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	d, err := a.Store.Docs.Get(ctx, id)
	if err != nil {
		return d, err
	}
	if !canSeeDoc(p, d) {
		return d, ErrForbidden
	}
	me := lower(p.User.Email)
	note = strings.TrimSpace(note)
	now := a.now()
	dec := model.DocDecision{Step: d.Step, By: p.User.ID, ByName: p.User.Name, Decision: decision, Note: note, At: now}
	var send func(context.Context)
	switch decision {
	case "comment":
		if note == "" {
			return d, fmt.Errorf("%w: write a comment", ErrInvalid)
		}
		snap := d
		to := slices.DeleteFunc(append([]string{a.creatorEmail(ctx, d)}, d.Waiting...), func(e string) bool { return e == me })
		send = func(ctx context.Context) {
			a.docMail(ctx, snap, to, "Comment on: "+snap.Title, fmt.Sprintf("%s commented on %q:\n\n%s", p.User.Name, snap.Title, note))
		}
	case "approve", "reject":
		if d.Status != DocInReview {
			return d, fmt.Errorf("%w: this document is %s", ErrInvalid, strings.ReplaceAll(d.Status, "_", " "))
		}
		if !slices.Contains(d.Waiting, me) {
			return d, fmt.Errorf("%w: it isn't waiting on you", ErrForbidden)
		}
		if decision == "reject" {
			if note == "" {
				return d, fmt.Errorf("%w: say why it's rejected", ErrInvalid)
			}
			d.Status, d.ClosedAt, d.Waiting = DocRejected, now, []string{}
			snap := d
			send = func(ctx context.Context) {
				a.docMail(ctx, snap, []string{a.creatorEmail(ctx, snap)}, "Rejected: "+snap.Title,
					fmt.Sprintf("%s rejected %q at %s:\n\n%s", p.User.Name, snap.Title, stepLabel(snap, snap.Step), note))
			}
			break
		}
		d.Approved = append(d.Approved, me)
		d.Waiting = slices.DeleteFunc(d.Waiting, func(e string) bool { return e == me })
		if d.Steps[d.Step].Mode != "all" || len(d.Waiting) == 0 {
			d.Decisions = append(d.Decisions, dec) // record before moving on
			dec.Decision = ""
			if send, err = a.advance(ctx, &d); err != nil {
				return d, err
			}
		}
	case "delegate", "return":
		if d.Status != DocInReview {
			return d, fmt.Errorf("%w: this document is %s", ErrInvalid, strings.ReplaceAll(d.Status, "_", " "))
		}
		if !slices.Contains(d.Waiting, me) {
			return d, fmt.Errorf("%w: it isn't waiting on you", ErrForbidden)
		}
		if decision == "return" {
			// Send back for changes: the sender fixes it and resubmits to this step.
			if note == "" {
				return d, fmt.Errorf("%w: say what needs to change", ErrInvalid)
			}
			d.Status, d.Waiting, d.Approved = DocChanges, []string{}, []string{}
			snap := d
			send = func(ctx context.Context) {
				a.docMail(ctx, snap, []string{a.creatorEmail(ctx, snap)}, "Changes needed: "+snap.Title,
					fmt.Sprintf("%s sent %q back at %s:\n\n%s\n\nMake the changes, then press Resubmit on the document.", p.User.Name, snap.Title, stepLabel(snap, snap.Step), note))
			}
			break
		}
		// delegate: hand my spot on this step to someone else
		u, err := a.userByEmail(ctx, strings.TrimSpace(to))
		if err != nil || !u.Active {
			return d, fmt.Errorf("%w: pick an active person to hand it to", ErrInvalid)
		}
		target := lower(u.Email)
		if target == me || slices.Contains(d.Waiting, target) {
			return d, fmt.Errorf("%w: %s is already on this step", ErrInvalid, u.Name)
		}
		for i, e := range d.Waiting {
			if e == me {
				d.Waiting[i] = target
			}
		}
		if !slices.Contains(d.Involved, target) {
			d.Involved = append(d.Involved, target)
		}
		dec.Note = strings.TrimSpace("to " + u.Name + ". " + note)
		snap := d
		send = func(ctx context.Context) {
			body := fmt.Sprintf("%s handed you %q to review (%s, %s). Sent by %s.", p.User.Name, snap.Title, snap.RouteName, stepLabel(snap, snap.Step), snap.CreatedName)
			if note != "" {
				body += "\n\n" + note
			}
			a.docMail(ctx, snap, []string{target}, "Approval needed: "+snap.Title, body)
		}
	case "resubmit":
		if d.Status != DocChanges {
			return d, fmt.Errorf("%w: only a document sent back for changes can be resubmitted", ErrInvalid)
		}
		if p.User.ID != d.CreatedBy {
			return d, ErrForbidden
		}
		d.Status = DocInReview
		d.Decisions = append(d.Decisions, dec)
		dec.Decision = ""
		d.Step-- // advance() re-enters the same step and re-asks its approvers
		if send, err = a.advance(ctx, &d); err != nil {
			return d, err
		}
	default:
		return d, fmt.Errorf("%w: decision must be approve, reject, return, delegate, comment or resubmit", ErrInvalid)
	}
	if dec.Decision != "" {
		d.Decisions = append(d.Decisions, dec)
	}
	d.UpdatedAt = now
	if err := a.Store.Docs.Put(ctx, d); err != nil {
		return d, err
	}
	a.publishDoc(d)
	if send != nil {
		send(ctx)
	}
	return d, nil
}

func (a *App) WithdrawDoc(ctx context.Context, p Principal, id, note string) (model.DocRequest, error) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	d, err := a.Store.Docs.Get(ctx, id)
	if err != nil {
		return d, err
	}
	if p.User == nil || (p.User.ID != d.CreatedBy && !p.Has(model.RoleAdmin)) {
		return d, ErrForbidden
	}
	if d.Status != DocInReview && d.Status != DocChanges {
		return d, fmt.Errorf("%w: already %s", ErrInvalid, d.Status)
	}
	now := a.now()
	waiting := d.Waiting
	d.Status, d.ClosedAt, d.Waiting, d.UpdatedAt = DocWithdrawn, now, []string{}, now
	d.Decisions = append(d.Decisions, model.DocDecision{Step: d.Step, By: p.User.ID, ByName: p.User.Name, Decision: "withdraw", Note: strings.TrimSpace(note), At: now})
	if err := a.Store.Docs.Put(ctx, d); err != nil {
		return d, err
	}
	a.publishDoc(d)
	a.docMail(ctx, d, waiting, "Withdrawn: "+d.Title, fmt.Sprintf("%s withdrew %q. No action needed.", p.User.Name, d.Title))
	return d, nil
}

func (a *App) GetDoc(ctx context.Context, p Principal, id string) (model.DocRequest, error) {
	d, err := a.Store.Docs.Get(ctx, id)
	if err != nil {
		return d, err
	}
	if !canSeeDoc(p, d) {
		return model.DocRequest{}, ErrForbidden
	}
	return d, nil
}

// ListDocs: box = waiting (on me) | mine (I sent) | involved | all (supervisors).
func (a *App) ListDocs(ctx context.Context, p Principal, box string) ([]model.DocRequest, error) {
	if p.User == nil {
		return nil, ErrForbidden
	}
	all, err := a.Store.Docs.Find(ctx, nil)
	if err != nil {
		return nil, err
	}
	me := lower(p.User.Email)
	out := []model.DocRequest{}
	for _, d := range all {
		ok := false
		switch box {
		case "waiting":
			ok = (d.Status == DocInReview && slices.Contains(d.Waiting, me)) || (d.Status == DocChanges && d.CreatedBy == p.User.ID)
		case "mine":
			ok = d.CreatedBy == p.User.ID
		case "all":
			ok = canSeeDoc(p, d)
		default: // involved
			ok = slices.Contains(d.Involved, me) || d.CreatedBy == p.User.ID
		}
		if ok {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(x, y model.DocRequest) int { return y.UpdatedAt.Compare(x.UpdatedAt) })
	return out, nil
}

// AddDocFile attaches a file (submitter or anyone it's routed to).
func (a *App) AddDocFile(ctx context.Context, p Principal, id, name string, data []byte) (model.DocRequest, error) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	d, err := a.Store.Docs.Get(ctx, id)
	if err != nil {
		return d, err
	}
	if !canSeeDoc(p, d) {
		return d, ErrForbidden
	}
	if len(data) == 0 || len(data) > MaxFileBytes {
		return d, ErrFileTooBig
	}
	if len(d.Files) >= MaxFilesPerTicket {
		return d, ErrTooManyFiles
	}
	typ, err := fileType(name, data)
	if err != nil {
		return d, err
	}
	now := a.now()
	f := model.Attachment{ID: model.NewID(), DocID: d.ID, Name: cleanName(name), Type: typ, Size: len(data), By: p.ActorID(), CreatedAt: now, Data: data}
	if err := a.Store.Attachments.Put(ctx, f); err != nil {
		return d, err
	}
	d.Files = append(d.Files, ticket.FileRef{ID: f.ID, Name: f.Name, Type: f.Type, Size: f.Size, By: f.By, At: now})
	d.UpdatedAt = now
	if err := a.Store.Docs.Put(ctx, d); err != nil {
		return d, err
	}
	a.publishDoc(d)
	return d, nil
}

// TickDocs sends reminders, escalations and due-date nudges (called from Tick).
// Routes with business hours hold these until Mon–Fri 7:00–17:00 plant time.
func (a *App) TickDocs(ctx context.Context) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	open, err := a.Store.Docs.Find(ctx, store.Filter{"status": {DocInReview, DocChanges}})
	if err != nil {
		slog.Error("docs tick", "err", err)
		return
	}
	now := a.now()
	var dir *flow.Directory
	for _, d := range open {
		if d.Step < 0 || d.Step >= len(d.Steps) {
			continue
		}
		if d.BusinessHrs && !a.businessHours(now) {
			continue
		}
		s := d.Steps[d.Step]
		age := now.Sub(d.StepAt)
		changed := false
		log := func(kind, note string) {
			d.Decisions = append(d.Decisions, model.DocDecision{Step: d.Step, Decision: kind, ByName: "System", Note: note, At: now})
			changed = true
		}
		every := time.Duration(s.RemindMins) * time.Minute

		if d.Status == DocInReview && s.RemindMins > 0 {
			first := d.Reminded < d.Step && age >= every
			again := s.RepeatRemind && d.Reminded == d.Step && now.Sub(d.LastRemind) >= every
			if first || again {
				d.Reminded, d.LastRemind = d.Step, now
				d.RemindCount++
				n := ""
				if d.RemindCount > 1 {
					n = fmt.Sprintf(" #%d", d.RemindCount)
				}
				log("reminded", strings.TrimSpace(n))
				a.docMail(ctx, d, d.Waiting, "[Reminder"+n+"] Approval needed: "+d.Title,
					fmt.Sprintf("%q is still waiting on you (%s) — %s so far. Sent by %s.%s", d.Title, stepLabel(d, d.Step), humanDur(age), d.CreatedName, dueLine(d, a)))
			}
		}

		if d.Status == DocInReview && s.EscalateMins > 0 && len(s.EscalateTo) > 0 && d.Escalated < d.Step && age >= time.Duration(s.EscalateMins)*time.Minute {
			if dir == nil {
				x, err := a.directory(ctx)
				if err != nil {
					return
				}
				dir = &x
			}
			rc, _ := dir.Resolve(s.EscalateTo)
			var fresh []string
			for _, e := range rc.Emails {
				if !slices.Contains(d.Waiting, e) {
					d.Waiting = append(d.Waiting, e)
					fresh = append(fresh, e)
				}
				if !slices.Contains(d.Involved, e) {
					d.Involved = append(d.Involved, e)
				}
			}
			d.Escalated = d.Step
			log("escalated", strings.Join(fresh, ", "))
			a.docMail(ctx, d, fresh, "[Escalated] Approval needed: "+d.Title,
				fmt.Sprintf("%q has waited %s at %s. You can approve or reject it.%s", d.Title, humanDur(age), stepLabel(d, d.Step), dueLine(d, a)))
		}

		if !d.DueAt.IsZero() {
			// who's holding it up: approvers, or the sender when it's back for changes
			holders := d.Waiting
			if d.Status == DocChanges {
				holders = []string{a.creatorEmail(ctx, d)}
			}
			switch {
			case now.Before(d.DueAt) && !d.DueSoonSent && d.DueAt.Sub(now) <= 24*time.Hour:
				d.DueSoonSent = true
				log("due_soon", "")
				a.docMail(ctx, d, holders, "[Due soon] "+d.Title,
					fmt.Sprintf("%q is due %s and is waiting on you (%s).", d.Title, a.dueText(d.DueAt), stepLabel(d, d.Step)))
			case !now.Before(d.DueAt) && now.Sub(d.LastOverdue) >= 24*time.Hour:
				d.LastOverdue = now
				log("overdue", "")
				to := append(slices.Clone(holders), a.creatorEmail(ctx, d))
				a.docMail(ctx, d, slices.Compact(slices.Sorted(slices.Values(to))), "[Overdue] "+d.Title,
					fmt.Sprintf("%q was due %s and is still at %s, waiting on %s.", d.Title, a.dueText(d.DueAt), stepLabel(d, d.Step), strings.Join(holders, ", ")))
			}
		}

		if changed {
			d.UpdatedAt = now
			_ = a.Store.Docs.Put(ctx, d)
			a.publishDoc(d)
		}
	}
}

func (a *App) dueText(t time.Time) string {
	return t.In(a.loc()).Format("Mon Jan 2 at 3:04 PM")
}

func dueLine(d model.DocRequest, a *App) string {
	if d.DueAt.IsZero() {
		return ""
	}
	return " Due " + a.dueText(d.DueAt) + "."
}

func humanDur(d time.Duration) string {
	h := int(d.Hours())
	switch {
	case h >= 48:
		return fmt.Sprintf("%d days", h/24)
	case h >= 1:
		return fmt.Sprintf("%dh %dm", h, int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dm", int(d.Minutes()))
}

func (a *App) userByEmail(ctx context.Context, email string) (model.User, error) {
	us, err := a.Store.Users.Find(ctx, nil)
	if err != nil {
		return model.User{}, err
	}
	for _, u := range us {
		if strings.EqualFold(u.Email, email) || u.ID == email { // email or user id
			return u, nil
		}
	}
	return model.User{}, store.ErrNotFound
}

func (a *App) creatorEmail(ctx context.Context, d model.DocRequest) string {
	u, err := a.Store.Users.Get(ctx, d.CreatedBy)
	if err != nil {
		return ""
	}
	return lower(u.Email)
}

func (a *App) publishDoc(d model.DocRequest) {
	// Only the id: every connected screen (kiosks included) receives hub
	// events, and documents are private to the people on their route.
	a.Hub.Publish(hub.Event{Type: "doc.updated", Data: map[string]string{"id": d.ID}})
}

// docMail sends one email per recipient with a link; failures queue in the outbox.
func (a *App) docMail(ctx context.Context, d model.DocRequest, to []string, subject, body string) {
	link := strings.TrimRight(a.Cfg.PublicURL, "/") + "/docs/" + d.ID
	to = slices.Clone(to)
	ctx = context.WithoutCancel(ctx)
	go a.docMailSend(ctx, d, to, subject, body, link) // never hold the write lock across SMTP
}

func (a *App) docMailSend(ctx context.Context, d model.DocRequest, to []string, subject, body, link string) {
	for _, e := range to {
		if e == "" {
			continue
		}
		text := body + "\n\nOpen it: " + link + "\n"
		htm := `<p>` + strings.ReplaceAll(html.EscapeString(body), "\n", "<br>") + `</p>` +
			`<p style="margin:16px 0"><a href="` + html.EscapeString(link) + `" style="background:#7a1f2b;color:#fff;padding:12px 20px;border-radius:8px;text-decoration:none;font-weight:600;font-family:Arial,sans-serif">Open document</a></p>`
		msg := mail.Message{To: []string{e}, Subject: subject, Text: text, HTML: htm}
		if err := a.Mail.Send(ctx, msg); err != nil {
			_ = a.Store.Outbox.Put(ctx, model.OutboxMessage{ID: model.NewID(), Kind: "doc", To: msg.To, Subject: msg.Subject, Text: msg.Text, HTML: msg.HTML,
				CreatedAt: a.now(), Attempts: 1, LastTry: a.now(), LastError: err.Error()})
		}
		_ = a.Store.Notifications.Put(ctx, model.NotificationLog{ID: model.NewID(), TicketID: "doc:" + d.ID, To: msg.To, Subject: msg.Subject, At: a.now()})
	}
}
