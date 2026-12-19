package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SergProg08/english_app/core/internal/entities/user"
	httpapi "github.com/SergProg08/english_app/core/internal/handlers/http"
	"github.com/SergProg08/english_app/core/internal/use_cases/auth"
)

func TestAuthHandler_MagicLinkGuards(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		body    string
		headers map[string]string
		status  int
		code    string
	}{
		{
			name:   "fail_unknown_field",
			body:   `{"email":"ada@example.com","extra":true}`,
			status: http.StatusBadRequest,
			code:   "invalid_json",
		},
		{
			name:   "fail_second_json",
			body:   `{"email":"ada@example.com"}{"email":"ada@example.com"}`,
			status: http.StatusBadRequest,
			code:   "invalid_json",
		},
		{
			name:   "fail_oversized_body",
			body:   `{"email":"` + strings.Repeat("a", 1<<20) + `@example.com"}`,
			status: http.StatusBadRequest,
			code:   "invalid_json",
		},
		{
			name:    "fail_foreign_origin",
			body:    `{"email":"ada@example.com"}`,
			headers: map[string]string{"Origin": "http://evil.example"},
			status:  http.StatusForbidden,
			code:    "forbidden_origin",
		},
		{
			name:    "success_matching_origin",
			body:    `{"email":"ada@example.com"}`,
			headers: map[string]string{"Origin": "http://example.com"},
			status:  http.StatusAccepted,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handler := newTestMux(&stubAuth{})
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com/v1/auth/magic-link", strings.NewReader(tt.body))
			request.Header.Set("Content-Type", "application/json")
			request.Host = "example.com"
			for key, value := range tt.headers {
				request.Header.Set(key, value)
			}

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tt.status {
				t.Fatalf("status = %d, want %d", response.Code, tt.status)
			}

			if tt.code != "" {
				assertErrorCode(t, response.Body.Bytes(), tt.code)
			}
		})
	}
}

func TestAuthHandler_ErrorMapping(t *testing.T) {
	t.Parallel()

	internal := errors.New("database exploded")

	cases := []struct {
		name    string
		service *stubAuth
		path    string
		method  string
		body    string
		status  int
		code    string
	}{
		{
			name:    "fail_invalid_email",
			service: &stubAuth{magicErr: user.ErrInvalidEmail},
			path:    "/v1/auth/magic-link",
			method:  http.MethodPost,
			body:    `{"email":"bad"}`,
			status:  http.StatusBadRequest,
			code:    "invalid_email",
		},
		{
			name:    "fail_invalid_login",
			service: &stubAuth{verifyErr: user.ErrInvalidLogin},
			path:    "/v1/auth/verify",
			method:  http.MethodPost,
			body:    `{"email":"ada@example.com","code":"012345"}`,
			status:  http.StatusUnauthorized,
			code:    "invalid_login",
		},
		{
			name:    "fail_internal_hides_details",
			service: &stubAuth{magicErr: internal},
			path:    "/v1/auth/magic-link",
			method:  http.MethodPost,
			body:    `{"email":"ada@example.com"}`,
			status:  http.StatusInternalServerError,
			code:    "internal",
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handler := newTestMux(tt.service)
			request := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, strings.NewReader(tt.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tt.status {
				t.Fatalf("status = %d, want %d", response.Code, tt.status)
			}

			body := response.Body.Bytes()
			assertErrorCode(t, body, tt.code)
			if strings.Contains(string(body), "database exploded") {
				t.Fatal("internal error leaked to client")
			}
		})
	}
}

func TestAuthHandler_VerifyDTOAndCookie(t *testing.T) {
	t.Parallel()

	expires := time.Now().UTC().Add(time.Hour)
	handler := newTestMux(&stubAuth{
		session: auth.Session{
			Token:     "session-token",
			ExpiresAt: expires,
			User:      user.User{ID: "user-1"},
		},
	})

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/auth/verify", strings.NewReader(`{"email":"ada@example.com","code":"012345"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}

	var payload struct {
		User struct {
			ID              string `json:"id"`
			NeedsOnboarding bool   `json:"needs_onboarding"`
		} `json:"user"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}

	if payload.User.ID != "user-1" || !payload.User.NeedsOnboarding {
		t.Fatalf("verify dto = %+v", payload)
	}

	cookie := responseCookie(response.Result())
	if cookie == nil || cookie.Value != "session-token" || !cookie.HttpOnly || cookie.Path != "/" {
		t.Fatal("verify must set an HttpOnly session cookie")
	}
}

func TestAuthHandler_ProfileDTOAndLogoutCookie(t *testing.T) {
	t.Parallel()

	timezone := "Europe/Moscow"
	handler := newTestMux(&stubAuth{
		account: user.User{ID: "user-1", Email: "ada@example.com", Timezone: &timezone, BalanceSeconds: 0},
	})

	me := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/me", nil)
	me.AddCookie(&http.Cookie{Name: "session", Value: "session-token", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	profile := httptest.NewRecorder()
	handler.ServeHTTP(profile, me)

	if profile.Code != http.StatusOK {
		t.Fatalf("GET /v1/me status = %d", profile.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(profile.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	if body["email"] != "ada@example.com" || body["native_language"] != nil {
		t.Fatalf("profile dto = %#v", body)
	}

	logout := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/auth/logout", bytes.NewReader([]byte(`{}`)))
	logout.Header.Set("Content-Type", "application/json")
	logout.AddCookie(&http.Cookie{Name: "session", Value: "session-token", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	cleared := httptest.NewRecorder()
	handler.ServeHTTP(cleared, logout)

	if cleared.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", cleared.Code)
	}

	cookie := responseCookie(cleared.Result())
	if cookie == nil || cookie.MaxAge >= 0 {
		t.Fatal("logout must clear the session cookie")
	}
}

func newTestMux(service httpapi.AuthService) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := httpapi.NewAuthHandler(service, logger, false, time.Second)

	return httpapi.NewMux(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), handler)
}

func assertErrorCode(t *testing.T, body []byte, want string) {
	t.Helper()

	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}

	if payload.Error.Code != want {
		t.Fatalf("error code = %q, want %q", payload.Error.Code, want)
	}
}

func responseCookie(response *http.Response) *http.Cookie {
	for _, cookie := range response.Cookies() {
		if cookie.Name == "session" {
			return cookie
		}
	}

	return nil
}

type stubAuth struct {
	magicErr  error
	verifyErr error
	session   auth.Session
	account   user.User
}

func (stub *stubAuth) RequestMagicLink(context.Context, string) error {
	return stub.magicErr
}

func (stub *stubAuth) Verify(context.Context, string, string) (auth.Session, error) {
	if stub.verifyErr != nil {
		return auth.Session{}, stub.verifyErr
	}

	return stub.session, nil
}

func (stub *stubAuth) Logout(context.Context, string) error {
	return nil
}

func (stub *stubAuth) CurrentUser(context.Context, string) (user.User, *auth.Session, error) {
	return stub.account, nil, nil
}

func (stub *stubAuth) UpdateProfile(context.Context, string, user.ProfilePatch) (user.User, *auth.Session, error) {
	return stub.account, nil, nil
}

func (stub *stubAuth) DeleteAccount(context.Context, string) error {
	return nil
}
