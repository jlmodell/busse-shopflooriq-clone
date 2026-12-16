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
)

type NewDoc struct {
	Title   string `json:"title"`
	Note    string `json:"note"`
	RouteID string `json:"routeId"`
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
	now := a.now()
	d := model.DocRequest{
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
func (a *App) DecideDoc(ctx context.Context, p Principal, id, decision, note string) (model.DocRequest, error) {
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
	default:
		return d, fmt.Errorf("%w: decision must be approve, reject or comment", ErrInvalid)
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
	d, err := a.Store.Docs.Get(ctx, id)
	if err != nil {
		return d, err
	}
	if p.User == nil || (p.User.ID != d.CreatedBy && !p.Has(model.RoleAdmin)) {
		return d, ErrForbidden
	}
	if d.Status != DocInReview {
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
			ok = d.Status == DocInReview && slices.Contains(d.Waiting, me)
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

// TickDocs sends reminders and escalations (called from Tick).
func (a *App) TickDocs(ctx context.Context) {
	open, err := a.Store.Docs.Find(ctx, store.Filter{"status": {DocInReview}})
	if err != nil {
		slog.Error("docs tick", "err", err)
		return
	}
	var dir *flow.Directory
	for _, d := range open {
		if d.Step < 0 || d.Step >= len(d.Steps) {
			continue
		}
		s := d.Steps[d.Step]
		age := a.now().Sub(d.StepAt)
		changed := false
		if s.RemindMins > 0 && d.Reminded < d.Step && age >= time.Duration(s.RemindMins)*time.Minute {
			d.Reminded = d.Step
			d.Decisions = append(d.Decisions, model.DocDecision{Step: d.Step, Decision: "reminded", ByName: "System", At: a.now()})
			a.docMail(ctx, d, d.Waiting, "[Reminder] Approval needed: "+d.Title,
				fmt.Sprintf("%q is still waiting on you (%s). Sent by %s.", d.Title, stepLabel(d, d.Step), d.CreatedName))
			changed = true
		}
		if s.EscalateMins > 0 && len(s.EscalateTo) > 0 && d.Escalated < d.Step && age >= time.Duration(s.EscalateMins)*time.Minute {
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
			d.Decisions = append(d.Decisions, model.DocDecision{Step: d.Step, Decision: "escalated", ByName: "System", Note: strings.Join(fresh, ", "), At: a.now()})
			a.docMail(ctx, d, fresh, "[Escalated] Approval needed: "+d.Title,
				fmt.Sprintf("%q has waited %s at %s. You can approve or reject it.", d.Title, age.Round(time.Minute), stepLabel(d, d.Step)))
			changed = true
		}
		if changed {
			d.UpdatedAt = a.now()
			_ = a.Store.Docs.Put(ctx, d)
			a.publishDoc(d)
		}
	}
}

func (a *App) creatorEmail(ctx context.Context, d model.DocRequest) string {
	u, err := a.Store.Users.Get(ctx, d.CreatedBy)
	if err != nil {
		return ""
	}
	return lower(u.Email)
}

func (a *App) publishDoc(d model.DocRequest) {
	a.Hub.Publish(hub.Event{Type: "doc.updated", Data: d})
}

// docMail sends one email per recipient with a link; failures queue in the outbox.
func (a *App) docMail(ctx context.Context, d model.DocRequest, to []string, subject, body string) {
	link := strings.TrimRight(a.Cfg.PublicURL, "/") + "/docs/" + d.ID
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
