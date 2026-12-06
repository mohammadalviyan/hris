package mailer_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/mailer"
)

var msg = mailer.Message{
	To: "budi@uji.test", Subject: "Atur ulang password HRIS",
	Text: "Buka https://x.test/atur-ulang-password#token=abc", Link: "https://x.test/atur-ulang-password#token=abc",
}

func TestLogSenderWritesLinkOnlyInDevelopment(t *testing.T) {
	for _, dev := range []bool{true, false} {
		var buf bytes.Buffer
		s, err := mailer.New(mailer.Config{Development: dev}, slog.New(slog.NewJSONHandler(&buf, nil)))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Send(context.Background(), msg); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		hasContent := strings.Contains(out, "token=abc") || strings.Contains(out, "budi@uji.test")
		if hasContent != dev {
			t.Errorf("development=%v: log %q", dev, out)
		}
		if !strings.Contains(out, "EMAIL_ENABLED=false") {
			t.Errorf("log does not say email is off: %q", out)
		}
	}
}

func TestNewSMTPNeedsAddressAndSender(t *testing.T) {
	if _, err := mailer.New(mailer.Config{Enabled: true, From: "HRIS <a@b.id>"}, slog.Default()); err == nil {
		t.Error("SMTP without address accepted")
	}
	if _, err := mailer.New(mailer.Config{Enabled: true, SMTPAddr: "localhost:1025", From: "bukan alamat"}, slog.Default()); err == nil {
		t.Error("SMTP with an invalid sender accepted")
	}
	if _, err := mailer.New(mailer.Config{Enabled: true, SMTPAddr: "localhost:1025", From: "HRIS <a@b.id>"}, slog.Default()); err != nil {
		t.Error(err)
	}
}

func TestFake(t *testing.T) {
	var f mailer.Fake
	_ = f.Send(context.Background(), msg)
	_ = f.Send(context.Background(), mailer.Message{To: "lain@uji.test"})
	if len(f.Messages()) != 2 || len(f.To("BUDI@uji.test")) != 1 || f.To("budi@uji.test")[0].Link != msg.Link {
		t.Errorf("fake = %+v", f.Messages())
	}
}
