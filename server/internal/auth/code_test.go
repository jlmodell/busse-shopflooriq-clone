package auth

import (
	"errors"
	"testing"
	"time"
)

func TestNormalizeEmail(t *testing.T) {
	cases := map[string]error{
		"JModell@BusseInc.com":   nil,
		" a@busseinc.com ":       nil,
		"a@gmail.com":            ErrDomain,
		"a@notbusseinc.com":      ErrDomain,
		"a@busseinc.com.evil.io": ErrDomain,
		"not-an-email":           ErrBadEmail,
	}
	for in, want := range cases {
		if _, err := NormalizeEmail(in, "busseinc.com"); !errors.Is(err, want) {
			t.Errorf("%q: err=%v want %v", in, err, want)
		}
	}
}

func TestVerify(t *testing.T) {
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	code, ch, err := NewCode("a@busseinc.com", now)
	if err != nil || len(code) != 6 {
		t.Fatalf("NewCode: %q %v", code, err)
	}
	if err := Verify(&ch, "000000x", now); !errors.Is(err, ErrMismatch) {
		t.Fatalf("wrong code: %v", err)
	}
	if err := Verify(&ch, code, now.Add(CodeTTL+time.Second)); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired: %v", err)
	}
	if err := Verify(&ch, code, now); err != nil {
		t.Fatalf("good code: %v", err)
	}
	if err := Verify(&ch, code, now); !errors.Is(err, ErrUsed) {
		t.Fatalf("reuse: %v", err)
	}

	_, ch2, _ := NewCode("b@busseinc.com", now)
	for i := 0; i < MaxAttempts; i++ {
		_ = Verify(&ch2, "bad", now)
	}
	if err := Verify(&ch2, "bad", now); !errors.Is(err, ErrTooMany) {
		t.Fatalf("lockout: %v", err)
	}
}
