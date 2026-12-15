package acttoken

import (
	"errors"
	"testing"
	"time"
)

func TestSignVerify(t *testing.T) {
	sec := []byte("s3cret")
	now := time.Unix(1_800_000_000, 0)
	tok := Sign(sec, Claims{TicketID: "t1", Email: "Ana@BusseInc.com", Exp: now.Add(time.Hour)})
	c, err := Verify(sec, tok, now)
	if err != nil || c.TicketID != "t1" || c.Email != "ana@busseinc.com" {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := Verify([]byte("other"), tok, now); !errors.Is(err, ErrBad) {
		t.Fatalf("wrong secret: %v", err)
	}
	if _, err := Verify(sec, tok[:len(tok)-2]+"xx", now); !errors.Is(err, ErrBad) {
		t.Fatalf("tampered: %v", err)
	}
	if _, err := Verify(sec, tok, now.Add(2*time.Hour)); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired: %v", err)
	}
	if _, err := Verify(sec, "garbage", now); !errors.Is(err, ErrBad) {
		t.Fatal("garbage accepted")
	}
}
