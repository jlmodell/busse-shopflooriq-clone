package app

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/hub"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/model"
	"github.com/jlmodell/busse-shopflooriq-clone/server/internal/ticket"
)

// File limits. Bytes live in Mongo (one document each, so < 16 MB), which
// keeps them on-prem and inside the normal backup.
const (
	MaxFileBytes      = 15 << 20
	MaxFilesPerTicket = 20
)

var (
	ErrFileTooBig   = errors.New("file too big")
	ErrFileType     = errors.New("file type not allowed")
	ErrTooManyFiles = errors.New("too many files")
)

// allowed maps a sniffed or declared type to what we store and serve.
// No SVG/HTML: they could run script when opened.
var allowedTypes = map[string]bool{
	"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true, "image/heic": true, "image/heif": true,
	"application/pdf": true, "text/plain": true, "text/csv": true,
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":       true, // xlsx
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true, // docx
	"application/vnd.ms-excel": true, "application/msword": true,
}

var byExt = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp",
	".heic": "image/heic", ".heif": "image/heif", ".pdf": "application/pdf", ".txt": "text/plain", ".csv": "text/csv",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel", ".doc": "application/msword",
}

// fileType decides the stored type from the content first, then the name.
func fileType(name string, data []byte) (string, error) {
	sniff := strings.SplitN(http.DetectContentType(data), ";", 2)[0]
	ext := byExt[strings.ToLower(filepath.Ext(name))]
	switch {
	case strings.HasPrefix(sniff, "image/") || sniff == "application/pdf":
		if allowedTypes[sniff] {
			return sniff, nil
		}
		return "", ErrFileType
	case sniff == "text/html" || sniff == "text/xml":
		return "", ErrFileType
	case ext != "":
		return ext, nil // zip-based office files and plain text sniff generically
	}
	return "", ErrFileType
}

func cleanName(n string) string {
	n = filepath.Base(strings.ReplaceAll(n, "\\", "/"))
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`"/\:*?<>|`, r) {
			return '_'
		}
		return r
	}, n)
	if n == "" || n == "." {
		n = "file"
	}
	if len(n) > 120 {
		n = n[:120]
	}
	return n
}

// canSeeTicket: kiosks only their own station; people any ticket.
func (a *App) canSeeTicket(p Principal, t model.Ticket) bool {
	if p.User != nil {
		return true
	}
	return p.StationID != "" && p.StationID == t.StationID
}

// AddFile attaches a photo or document to a request (open or closed).
func (a *App) AddFile(ctx context.Context, p Principal, ticketID, name string, data []byte) (model.Ticket, error) {
	a.wmu.Lock()
	defer a.wmu.Unlock()
	t, err := a.Store.Tickets.Get(ctx, ticketID)
	if err != nil {
		return t, err
	}
	if !a.canSeeTicket(p, t) {
		return t, ErrForbidden
	}
	if len(data) == 0 || len(data) > MaxFileBytes {
		return t, ErrFileTooBig
	}
	if len(t.Files) >= MaxFilesPerTicket {
		return t, ErrTooManyFiles
	}
	typ, err := fileType(name, data)
	if err != nil {
		return t, err
	}
	now := a.now()
	f := model.Attachment{ID: model.NewID(), TicketID: t.ID, Name: cleanName(name), Type: typ, Size: len(data), By: p.ActorID(), CreatedAt: now, Data: data}
	if err := a.Store.Attachments.Put(ctx, f); err != nil {
		return t, err
	}
	t.Files = append(t.Files, ticket.FileRef{ID: f.ID, Name: f.Name, Type: f.Type, Size: f.Size, By: f.By, At: now})
	t.UpdatedAt = now
	if err := a.Store.Tickets.Put(ctx, t); err != nil {
		return t, err
	}
	a.event(ctx, t, "attach", f.By, string(t.Status), string(t.Status), map[string]any{"fileId": f.ID, "name": f.Name})
	a.Hub.Publish(hub.Event{Type: "ticket.updated", StationID: t.StationID, QueueID: t.QueueID, Data: t})
	return t, nil
}

// GetFile returns an attachment if the caller can see its request.
func (a *App) GetFile(ctx context.Context, p Principal, id string) (model.Attachment, error) {
	f, err := a.Store.Attachments.Get(ctx, id)
	if err != nil {
		return f, err
	}
	if f.DocID != "" {
		d, err := a.Store.Docs.Get(ctx, f.DocID)
		if err != nil {
			return model.Attachment{}, err
		}
		if !canSeeDoc(p, d) {
			return model.Attachment{}, ErrForbidden
		}
		return f, nil
	}
	t, err := a.Store.Tickets.Get(ctx, f.TicketID)
	if err != nil {
		return f, err
	}
	if !a.canSeeTicket(p, t) {
		return model.Attachment{}, ErrForbidden
	}
	return f, nil
}
