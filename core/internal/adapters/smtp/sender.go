package smtp

import (
	"context"
	"fmt"
	"net"
	"net/mail"
	netsmtp "net/smtp"
	"strings"
	"time"
)

type Sender struct {
	address string
	from    mail.Address
	timeout time.Duration
	codeTTL time.Duration
}

func NewSender(address, from string, timeout, codeTTL time.Duration) (*Sender, error) {
	parsed, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("parse sender address: %w", err)
	}

	if timeout <= 0 || codeTTL <= 0 {
		return nil, fmt.Errorf("smtp sender requires positive timeout and code ttl")
	}

	return &Sender{address: address, from: *parsed, timeout: timeout, codeTTL: codeTTL}, nil
}

func (sender *Sender) SendLoginCode(ctx context.Context, email, code string) error {
	deadline := time.Now().Add(sender.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	dialer := net.Dialer{Timeout: sender.timeout}

	conn, err := dialer.DialContext(ctx, "tcp", sender.address)
	if err != nil {
		return fmt.Errorf("dial smtp: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("set smtp deadline: %w", err)
	}

	host, _, err := net.SplitHostPort(sender.address)
	if err != nil {
		return fmt.Errorf("parse smtp address: %w", err)
	}

	client, err := netsmtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("start smtp client: %w", err)
	}
	defer func() { _ = client.Close() }()

	if err := client.Mail(sender.from.Address); err != nil {
		return fmt.Errorf("smtp mail from failed")
	}

	if err := client.Rcpt(email); err != nil {
		return fmt.Errorf("smtp rcpt failed")
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data failed")
	}

	message := formatLoginMessage(sender.from.String(), email, code, sender.codeTTL)
	if _, err := writer.Write([]byte(message)); err != nil {
		_ = writer.Close()

		return fmt.Errorf("write smtp body: %w", err)
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("close smtp body failed")
	}

	if err := client.Quit(); err != nil {
		return fmt.Errorf("quit smtp failed")
	}

	return nil
}

func formatLoginMessage(from, to, code string, ttl time.Duration) string {
	return strings.Join([]string{
		"From: " + from,
		"To: " + to,
		"Subject: English App login code",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		"Your login code is " + code,
		"It expires in " + expiryPhrase(ttl) + ".",
		"",
	}, "\r\n")
}

func expiryPhrase(ttl time.Duration) string {
	if ttl >= time.Minute && ttl%time.Minute == 0 {
		minutes := int(ttl / time.Minute)
		if minutes == 1 {
			return "1 minute"
		}

		return fmt.Sprintf("%d minutes", minutes)
	}

	seconds := int(ttl.Round(time.Second) / time.Second)
	if seconds == 1 {
		return "1 second"
	}

	return fmt.Sprintf("%d seconds", seconds)
}
