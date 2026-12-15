// Package acttoken makes the one-tap links in alerts: an HMAC-signed
// (ticket, recipient, expiry) token, so a person can accept from an email or
// text without signing in. Links only ever open a confirm page; actions are
// POSTed, so email link scanners can't accept requests by prefetching.
package acttoken

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

var (
	ErrBad     = errors.New("invalid link")
	ErrExpired = errors.New("link expired")
)

type Claims struct {
	TicketID string
	Email    string
	Exp      time.Time
}

func mac(secret []byte, payload string) string {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:18])
}

// Sign returns a URL-safe token.
func Sign(secret []byte, c Claims) string {
	payload := c.TicketID + "|" + strings.ToLower(c.Email) + "|" + strconv.FormatInt(c.Exp.Unix(), 36)
	p := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return p + "." + mac(secret, payload)
}

// Verify checks the signature and expiry.
func Verify(secret []byte, tok string, now time.Time) (Claims, error) {
	p, sig, ok := strings.Cut(tok, ".")
	if !ok {
		return Claims{}, ErrBad
	}
	raw, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil {
		return Claims{}, ErrBad
	}
	payload := string(raw)
	if !hmac.Equal([]byte(mac(secret, payload)), []byte(sig)) {
		return Claims{}, ErrBad
	}
	parts := strings.Split(payload, "|")
	if len(parts) != 3 {
		return Claims{}, ErrBad
	}
	exp, err := strconv.ParseInt(parts[2], 36, 64)
	if err != nil {
		return Claims{}, ErrBad
	}
	c := Claims{TicketID: parts[0], Email: parts[1], Exp: time.Unix(exp, 0)}
	if now.After(c.Exp) {
		return c, ErrExpired
	}
	return c, nil
}
