// Package auth implements email passcode login for @busseinc.com addresses.
// Codes are stored only as SHA-256 hashes.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"strings"
	"time"
)

var (
	ErrDomain   = errors.New("email domain not allowed")
	ErrBadEmail = errors.New("invalid email")
	ErrExpired  = errors.New("code expired")
	ErrUsed     = errors.New("code already used")
	ErrMismatch = errors.New("code does not match")
	ErrTooMany  = errors.New("too many attempts")
)

const (
	CodeTTL     = 10 * time.Minute
	MaxAttempts = 5
)

// NormalizeEmail lower-cases and checks the domain.
func NormalizeEmail(raw, domain string) (string, error) {
	a, err := mail.ParseAddress(strings.TrimSpace(raw))
	if err != nil {
		return "", ErrBadEmail
	}
	e := strings.ToLower(a.Address)
	if !strings.HasSuffix(e, "@"+strings.ToLower(domain)) {
		return "", ErrDomain
	}
	return e, nil
}

// Challenge is what gets persisted (one active per email).
type Challenge struct {
	Email     string
	CodeHash  string
	ExpiresAt time.Time
	Attempts  int
	Used      bool
}

// NewCode returns a 6-digit code and its challenge.
func NewCode(email string, now time.Time) (string, Challenge, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", Challenge{}, err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	return code, Challenge{Email: email, CodeHash: hash(email, code), ExpiresAt: now.Add(CodeTTL)}, nil
}

// Verify checks a code. It always increments Attempts; caller persists ch.
func Verify(ch *Challenge, code string, now time.Time) error {
	if ch.Used {
		return ErrUsed
	}
	if ch.Attempts >= MaxAttempts {
		return ErrTooMany
	}
	ch.Attempts++
	if now.After(ch.ExpiresAt) {
		return ErrExpired
	}
	if subtle.ConstantTimeCompare([]byte(hash(ch.Email, strings.TrimSpace(code))), []byte(ch.CodeHash)) != 1 {
		return ErrMismatch
	}
	ch.Used = true
	return nil
}

func hash(email, code string) string {
	h := sha256.Sum256([]byte(email + ":" + code))
	return hex.EncodeToString(h[:])
}
