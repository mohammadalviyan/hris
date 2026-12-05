// Package mailer sends transactional email (invitations, password reset
// links, payslip notices) behind the EMAIL_ENABLED flag.
//
// While the flag is off (the default until a provider is chosen, see
// docs/08-open-questions.md #16) the Log sender sends nothing: in
// development it logs the recipient, subject and link so the flow can be
// tried locally; elsewhere it only logs that an email was skipped, without
// any content. With the flag on, SMTP delivers through an SMTP relay
// (mailpit in development). Tests use Fake.
//
// Messages never carry sensitive data (salaries, NIK, NPWP, bank accounts,
// payslip attachments): only a short text and a link.
package mailer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/mail"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

// Message is one plain-text email.
type Message struct {
	To      string
	Subject string
	// Text is the body. It includes Link when there is one.
	Text string
	// Link is the action link inside Text. The Log sender writes it to the
	// log in development, so local flows work without an email provider.
	Link string
}

// Sender delivers a message.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Config selects and configures the sender (platform.Config carries it).
type Config struct {
	// Enabled is EMAIL_ENABLED. When false, nothing is sent.
	Enabled bool
	// Development logs recipient, subject and link while Enabled is false.
	Development bool
	// SMTPAddr is host:port of the SMTP relay (SMTP_ADDR).
	SMTPAddr string
	// From is the sender address (EMAIL_FROM).
	From string
}

// New returns the sender for cfg.
func New(cfg Config, log *slog.Logger) (Sender, error) {
	if !cfg.Enabled {
		return &Log{log: log, development: cfg.Development}, nil
	}
	return NewSMTP(cfg.SMTPAddr, cfg.From)
}

// Log sends nothing. In development it logs recipient, subject and link;
// otherwise only that the email was skipped.
type Log struct {
	log         *slog.Logger
	development bool
}

// NewLog returns a Log sender.
func NewLog(log *slog.Logger, development bool) *Log {
	return &Log{log: log, development: development}
}

func (l *Log) Send(ctx context.Context, m Message) error {
	if l.development {
		l.log.InfoContext(ctx, "email not sent (EMAIL_ENABLED=false)",
			slog.String("to", m.To), slog.String("subject", m.Subject), slog.String("link", m.Link))
		return nil
	}
	l.log.InfoContext(ctx, "email skipped (EMAIL_ENABLED=false)")
	return nil
}

// SMTP delivers through an SMTP relay without authentication (mailpit in
// development). A production provider adapter replaces it once chosen.
type SMTP struct {
	addr string
	from *mail.Address
}

// NewSMTP returns an SMTP sender for relay addr and sender address from.
func NewSMTP(addr, from string) (*SMTP, error) {
	if addr == "" {
		return nil, errors.New("mailer: SMTP_ADDR is required when EMAIL_ENABLED=true")
	}
	f, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("mailer: EMAIL_FROM: %w", err)
	}
	return &SMTP{addr: addr, from: f}, nil
}

func (s *SMTP) Send(_ context.Context, m Message) error {
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return fmt.Errorf("mailer: recipient: %w", err)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", s.from.String())
	fmt.Fprintf(&b, "To: %s\r\n", to.String())
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
	b.WriteString(strings.ReplaceAll(m.Text, "\n", "\r\n"))
	if err := smtp.SendMail(s.addr, nil, s.from.Address, []string{to.Address}, b.Bytes()); err != nil {
		return fmt.Errorf("mailer: send: %w", err)
	}
	return nil
}

// Fake records messages in memory for tests.
type Fake struct {
	mu   sync.Mutex
	msgs []Message
}

func (f *Fake) Send(_ context.Context, m Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, m)
	return nil
}

// Messages returns a copy of the messages sent so far.
func (f *Fake) Messages() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Message(nil), f.msgs...)
}

// To returns the messages sent to addr.
func (f *Fake) To(addr string) []Message {
	var out []Message
	for _, m := range f.Messages() {
		if strings.EqualFold(m.To, addr) {
			out = append(out, m)
		}
	}
	return out
}
