package smtp

import (
	"strings"
	"testing"
	"time"
)

func TestNewSender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		from      string
		timeout   time.Duration
		ttl       time.Duration
		wantError bool
	}{
		{name: "success_parsed_from", from: "English App <noreply@localhost>", timeout: time.Second, ttl: 10 * time.Minute},
		{name: "fail_invalid_from", from: "not-an-address", timeout: time.Second, ttl: 10 * time.Minute, wantError: true},
		{name: "fail_zero_ttl", from: "noreply@localhost", timeout: time.Second, ttl: 0, wantError: true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sender, err := NewSender("mailpit:1025", tt.from, tt.timeout, tt.ttl)
			if tt.wantError {
				if err == nil {
					t.Fatal("NewSender() error = nil, want error")
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if sender == nil {
				t.Fatal("NewSender() = nil")
			}
		})
	}
}

func TestFormatLoginMessage(t *testing.T) {
	t.Parallel()

	message := formatLoginMessage(
		"English App <noreply@localhost>",
		"ada@example.com",
		"012345",
		10*time.Minute,
	)

	for _, want := range []string{
		"From: English App <noreply@localhost>",
		"To: ada@example.com",
		"Subject: English App login code",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Your login code is 012345",
		"It expires in 10 minutes.",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("message missing %q:\n%s", want, message)
		}
	}

	if !strings.Contains(message, "\r\n") {
		t.Fatal("message must use CRLF line endings")
	}

	oneMinute := formatLoginMessage("noreply@localhost", "ada@example.com", "000001", time.Minute)
	if !strings.Contains(oneMinute, "It expires in 1 minute.") {
		t.Fatalf("singular ttl missing:\n%s", oneMinute)
	}
}
