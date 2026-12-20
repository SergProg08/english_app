package auth_test

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/SergProg08/english_app/core/internal/entities/user"
	"github.com/SergProg08/english_app/core/internal/use_cases/auth"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestService_RequestMagicLink(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("store down")
	smtpErr := errors.New("smtp down")

	cases := []struct {
		name       string
		email      string
		store      *stubStore
		mailer     *stubMailer
		wantError  error
		wantIssue  int
		wantMail   int
		wantDigits bool
	}{
		{
			name:       "success_valid_email",
			email:      "User@Example.com",
			store:      &stubStore{issued: true},
			mailer:     &stubMailer{},
			wantIssue:  1,
			wantMail:   1,
			wantDigits: true,
		},
		{
			name:      "success_rate_limited",
			email:     "ada@example.com",
			store:     &stubStore{issued: false},
			mailer:    &stubMailer{},
			wantIssue: 1,
		},
		{
			name:      "fail_invalid_email",
			email:     "not-an-email",
			store:     &stubStore{issued: true},
			mailer:    &stubMailer{},
			wantError: user.ErrInvalidEmail,
		},
		{
			name:      "fail_store",
			email:     "ada@example.com",
			store:     &stubStore{issueErr: storeErr},
			mailer:    &stubMailer{},
			wantError: storeErr,
			wantIssue: 1,
		},
		{
			name:      "fail_smtp",
			email:     "ada@example.com",
			store:     &stubStore{issued: true},
			mailer:    &stubMailer{err: smtpErr},
			wantError: smtpErr,
			wantIssue: 1,
			wantMail:  1,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := auth.New(tt.store, tt.mailer, []byte("secret"), time.Minute, time.Hour, time.Hour)
			err := service.RequestMagicLink(t.Context(), tt.email)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("RequestMagicLink() error = %v, want %v", err, tt.wantError)
				}
			} else if err != nil {
				t.Fatal(err)
			}

			if tt.store.issueCalls != tt.wantIssue {
				t.Fatalf("issued codes = %d, want %d", tt.store.issueCalls, tt.wantIssue)
			}

			if tt.mailer.calls != tt.wantMail {
				t.Fatalf("smtp calls = %d, want %d", tt.mailer.calls, tt.wantMail)
			}

			if tt.wantDigits {
				if len(tt.mailer.code) != user.LoginCodeLength {
					t.Fatalf("login code length = %d, want %d", len(tt.mailer.code), user.LoginCodeLength)
				}

				if !uuidPattern.MatchString(tt.store.codeID) {
					t.Fatalf("code id %q is not a version 4 UUID", tt.store.codeID)
				}

				if tt.store.maxPerHour != 5 || tt.store.window != time.Hour {
					t.Fatalf("rate limit = %d/%s, want 5/1h", tt.store.maxPerHour, tt.store.window)
				}
			}
		})
	}
}

func TestService_Verify(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("store down")
	account := user.User{ID: "user-1", Email: "ada@example.com"}

	cases := []struct {
		name      string
		email     string
		code      string
		store     *stubStore
		wantError error
		wantUser  string
	}{
		{
			name:     "success_session",
			email:    "ada@example.com",
			code:     "012345",
			store:    &stubStore{loginUser: account, acceptLogin: true},
			wantUser: account.ID,
		},
		{
			name:      "fail_invalid_format",
			email:     "ada@example.com",
			code:      "12",
			store:     &stubStore{},
			wantError: user.ErrInvalidLogin,
		},
		{
			name:      "fail_rejected_code",
			email:     "ada@example.com",
			code:      "012345",
			store:     &stubStore{loginErr: user.ErrInvalidLogin},
			wantError: user.ErrInvalidLogin,
		},
		{
			name:      "fail_store",
			email:     "ada@example.com",
			code:      "012345",
			store:     &stubStore{loginErr: storeErr},
			wantError: storeErr,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := auth.New(tt.store, &stubMailer{}, []byte("secret"), time.Minute, time.Hour, time.Hour)
			session, err := service.Verify(t.Context(), tt.email, tt.code)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("Verify() error = %v, want %v", err, tt.wantError)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if session.User.ID != tt.wantUser || session.Token == "" {
				t.Fatalf("Verify() user = %q token_empty=%t", session.User.ID, session.Token == "")
			}

			if tt.store.maxAttempts != 5 {
				t.Fatalf("max attempts = %d, want 5", tt.store.maxAttempts)
			}
		})
	}
}

func TestService_CurrentUser(t *testing.T) {
	t.Parallel()

	account := user.User{ID: "user-1", Email: "ada@example.com"}

	cases := []struct {
		name        string
		token       string
		store       *stubStore
		wantError   error
		wantRefresh bool
	}{
		{
			name:      "fail_missing_token",
			store:     &stubStore{},
			wantError: user.ErrUnauthorized,
		},
		{
			name:      "fail_revoked_session",
			token:     "revoked",
			store:     &stubStore{sessionErr: user.ErrUnauthorized},
			wantError: user.ErrUnauthorized,
		},
		{
			name:  "success_fresh_visit",
			token: "fresh-token",
			store: &stubStore{sessionUser: account, lastSeenAt: time.Now()},
		},
		{
			name:        "success_refresh_due",
			token:       "stale-token",
			store:       &stubStore{sessionUser: account, lastSeenAt: time.Now().Add(-2 * time.Hour)},
			wantRefresh: true,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := auth.New(tt.store, &stubMailer{}, []byte("secret"), time.Minute, time.Hour, time.Hour)
			got, session, err := service.CurrentUser(t.Context(), tt.token)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("CurrentUser() error = %v, want %v", err, tt.wantError)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if got.ID != account.ID {
				t.Fatalf("CurrentUser() user = %+v", got)
			}

			if tt.wantRefresh && (session == nil || tt.store.refreshCalls != 1) {
				t.Fatal("due session must refresh")
			}

			if !tt.wantRefresh && session != nil {
				t.Fatal("fresh session must not refresh")
			}
		})
	}
}

func TestService_UpdateProfile(t *testing.T) {
	t.Parallel()

	account := user.User{ID: "user-1", Email: "ada@example.com"}
	timezone := "Europe/Moscow"
	updated := account
	updated.Timezone = &timezone
	storeErr := errors.New("store down")

	cases := []struct {
		name      string
		token     string
		patch     user.ProfilePatch
		store     *stubStore
		wantError error
	}{
		{
			name:  "success_update",
			token: "session-token",
			patch: user.ProfilePatch{Timezone: &timezone},
			store: &stubStore{sessionUser: account, lastSeenAt: time.Now(), updatedUser: updated},
		},
		{
			name:      "fail_invalid_profile",
			token:     "session-token",
			patch:     user.ProfilePatch{},
			store:     &stubStore{sessionUser: account, lastSeenAt: time.Now()},
			wantError: user.ErrEmptyProfile,
		},
		{
			name:      "fail_store",
			token:     "session-token",
			patch:     user.ProfilePatch{Timezone: &timezone},
			store:     &stubStore{sessionUser: account, lastSeenAt: time.Now(), updateErr: storeErr},
			wantError: storeErr,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := auth.New(tt.store, &stubMailer{}, []byte("secret"), time.Minute, time.Hour, time.Hour)
			got, _, err := service.UpdateProfile(t.Context(), tt.token, tt.patch)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("UpdateProfile() error = %v, want %v", err, tt.wantError)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if got.Timezone == nil || *got.Timezone != timezone {
				t.Fatalf("UpdateProfile() = %+v", got)
			}
		})
	}
}

func TestService_Logout(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		token      string
		wantDelete int
	}{
		{name: "success_empty_token"},
		{name: "success_delete", token: "session-token", wantDelete: 1},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			store := &stubStore{}
			service := auth.New(store, &stubMailer{}, []byte("secret"), time.Minute, time.Hour, time.Hour)
			if err := service.Logout(t.Context(), tt.token); err != nil {
				t.Fatal(err)
			}

			if store.deleteSessionCalls != tt.wantDelete {
				t.Fatalf("delete session calls = %d, want %d", store.deleteSessionCalls, tt.wantDelete)
			}
		})
	}
}

func TestService_DeleteAccount(t *testing.T) {
	t.Parallel()

	account := user.User{ID: "user-1", Email: "ada@example.com"}

	cases := []struct {
		name       string
		token      string
		store      *stubStore
		wantError  error
		wantDelete int
	}{
		{
			name:      "fail_unauthorized",
			store:     &stubStore{},
			wantError: user.ErrUnauthorized,
		},
		{
			name:       "success_delete",
			token:      "session-token",
			store:      &stubStore{sessionUser: account, lastSeenAt: time.Now()},
			wantDelete: 1,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := auth.New(tt.store, &stubMailer{}, []byte("secret"), time.Minute, time.Hour, time.Hour)
			err := service.DeleteAccount(t.Context(), tt.token)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("DeleteAccount() error = %v, want %v", err, tt.wantError)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if tt.store.deleteAccountCalls != tt.wantDelete {
				t.Fatalf("delete account calls = %d, want %d", tt.store.deleteAccountCalls, tt.wantDelete)
			}
		})
	}
}

type stubStore struct {
	issued             bool
	issueErr           error
	issueCalls         int
	codeID             string
	maxPerHour         int
	window             time.Duration
	loginUser          user.User
	loginErr           error
	acceptLogin        bool
	maxAttempts        int
	sessionUser        user.User
	sessionErr         error
	lastSeenAt         time.Time
	refreshCalls       int
	deleteSessionCalls int
	updatedUser        user.User
	updateErr          error
	deleteAccountCalls int
}

func (store *stubStore) IssueCode(
	_ context.Context,
	_, codeID string,
	_ []byte,
	_ time.Time,
	maxPerHour int,
	window time.Duration,
) (bool, error) {
	store.issueCalls++
	store.codeID = codeID
	store.maxPerHour = maxPerHour
	store.window = window

	return store.issued, store.issueErr
}

func (store *stubStore) CompleteLogin(
	_ context.Context,
	_ string,
	_ func(string, []byte) bool,
	_ []byte,
	_ time.Time,
	maxAttempts int,
) (user.User, error) {
	store.maxAttempts = maxAttempts
	if store.loginErr != nil {
		return user.User{}, store.loginErr
	}

	if store.acceptLogin {
		return store.loginUser, nil
	}

	return user.User{}, user.ErrInvalidLogin
}

func (store *stubStore) SessionUser(context.Context, []byte) (user.User, time.Time, time.Time, error) {
	if store.sessionErr != nil {
		return user.User{}, time.Time{}, time.Time{}, store.sessionErr
	}

	if store.sessionUser.ID == "" {
		return user.User{}, time.Time{}, time.Time{}, user.ErrUnauthorized
	}

	return store.sessionUser, time.Now().Add(time.Hour), store.lastSeenAt, nil
}

func (store *stubStore) RefreshSession(context.Context, []byte, time.Time) error {
	store.refreshCalls++

	return nil
}

func (store *stubStore) DeleteSession(context.Context, []byte) error {
	store.deleteSessionCalls++

	return nil
}

func (store *stubStore) UpdateProfile(context.Context, string, user.ProfilePatch) (user.User, error) {
	if store.updateErr != nil {
		return user.User{}, store.updateErr
	}

	return store.updatedUser, nil
}

func (store *stubStore) DeleteAccount(context.Context, string, string) error {
	store.deleteAccountCalls++

	return nil
}

type stubMailer struct {
	err   error
	calls int
	code  string
}

func (mailer *stubMailer) SendLoginCode(_ context.Context, _, code string) error {
	mailer.calls++
	mailer.code = code

	return mailer.err
}
