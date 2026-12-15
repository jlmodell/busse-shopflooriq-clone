package mail

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestFormatPlainWhenNoHTML(t *testing.T) {
	body, err := Format("it@busseinc.com", Message{To: []string{"a@busseinc.com"}, Subject: "code", Text: "line\ntwo"}, time.Date(2026, 12, 15, 16, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)
	if strings.Contains(s, "multipart") || !strings.Contains(s, "Content-Type: text/plain; charset=UTF-8\r\n\r\nline\r\ntwo\r\n") {
		t.Fatalf("plain body:\n%s", s)
	}
}

func TestFormatMultipartWhenHTMLSet(t *testing.T) {
	body, err := Format("it@busseinc.com", Message{
		To: []string{"hunt@busseinc.com", "lead@busseinc.com"}, Subject: "[OVERDUE] Parts — Pack",
		Text: "plain", HTML: "<p>html</p>",
	}, time.Date(2026, 12, 15, 16, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)
	if !strings.Contains(s, "multipart/alternative") || !strings.Contains(s, "text/plain") || !strings.Contains(s, "<p>html</p>") {
		t.Fatalf("multipart body:\n%s", s)
	}
	if !strings.Contains(s, "To: hunt@busseinc.com, lead@busseinc.com") {
		t.Fatalf("to header:\n%s", s)
	}
}

func TestFormatRejectsHeaderNewline(t *testing.T) {
	_, err := Format("it@busseinc.com", Message{To: []string{"a@busseinc.com"}, Subject: "bad\nBcc: x", Text: "t"}, time.Time{})
	if !errors.Is(err, ErrBadHeader) {
		t.Fatalf("err = %v", err)
	}
}

func TestFormatEmptyTo(t *testing.T) {
	body, err := Format("it@busseinc.com", Message{Subject: "x", Text: "t"}, time.Time{})
	if err != nil || body != nil {
		t.Fatalf("body %q err %v", body, err)
	}
}
