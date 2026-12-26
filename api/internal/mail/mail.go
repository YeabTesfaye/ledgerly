// Package mail sends invite emails. Locally they land in Mailpit.
package mail

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Sender delivers plain-text email over SMTP without authentication, which
// suits a local mail catcher. A real provider needs TLS and credentials.
type Sender struct {
	Addr string // empty disables sending
	From string
}

// Enabled reports whether an SMTP server is configured.
func (s Sender) Enabled() bool { return s.Addr != "" }

// SendInvite emails a one-time invite code. to must already be a validated
// address. Line breaks are stripped from names to prevent header injection.
func (s Sender) SendInvite(ctx context.Context, to, household, inviter, code string) error {
	clean := strings.NewReplacer("\r", " ", "\n", " ").Replace
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: You are invited to a Ledgerly household\r\n"+
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n"+
		"%s invited you to \"%s\" on Ledgerly.\r\n\r\n"+
		"Open the app, choose \"Join with a code\" and enter:\r\n\r\n    %s\r\n\r\n"+
		"Or open this link on your phone: ledgerly://invite?code=%s\r\n\r\n"+
		"The code works once and expires in 48 hours.\r\n",
		s.From, to, clean(inviter), clean(household), code, code)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return fmt.Errorf("dial smtp: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			_ = conn.Close()
			return fmt.Errorf("set deadline: %w", err)
		}
	}
	host, _, err := net.SplitHostPort(s.Addr)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("parse smtp address: %w", err)
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp greeting: %w", err)
	}
	defer func() { _ = c.Close() }()

	if err := c.Mail(s.From); err != nil {
		return fmt.Errorf("smtp from: %w", err)
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("smtp rcpt: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close: %w", err)
	}
	return c.Quit()
}
