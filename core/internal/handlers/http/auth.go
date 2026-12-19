package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SergProg08/english_app/core/internal/entities/user"
)

const sessionCookie = "session"

type AuthHandler struct {
	service      AuthService
	logger       *slog.Logger
	cookieSecure bool
	timeout      time.Duration
}

func NewAuthHandler(service AuthService, logger *slog.Logger, cookieSecure bool, timeout time.Duration) *AuthHandler {
	return &AuthHandler{service: service, logger: logger, cookieSecure: cookieSecure, timeout: timeout}
}

func (handler *AuthHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/auth/magic-link", handler.withTimeout(handler.magicLink))
	mux.HandleFunc("POST /v1/auth/verify", handler.withTimeout(handler.verify))
	mux.HandleFunc("POST /v1/auth/logout", handler.withTimeout(handler.logout))
	mux.HandleFunc("GET /v1/me", handler.withTimeout(handler.me))
	mux.HandleFunc("PATCH /v1/me", handler.withTimeout(handler.patchMe))
	mux.HandleFunc("DELETE /v1/me", handler.withTimeout(handler.deleteMe))
}

func (handler *AuthHandler) withTimeout(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), handler.timeout)
		defer cancel()

		next(w, r.WithContext(ctx))
	}
}

func (handler *AuthHandler) magicLink(w http.ResponseWriter, r *http.Request) {
	if !handler.allowOrigin(w, r) {
		return
	}

	var request magicLinkRequest
	if !handler.decode(w, r, &request) {
		return
	}

	if err := handler.service.RequestMagicLink(r.Context(), request.Email); err != nil {
		if errors.Is(err, user.ErrInvalidEmail) {
			handler.writeError(w, http.StatusBadRequest, "invalid_email")

			return
		}

		handler.logger.ErrorContext(r.Context(), "request magic link", "error", err)
		handler.writeError(w, http.StatusInternalServerError, "internal")

		return
	}

	handler.writeNoStore(w)
	w.WriteHeader(http.StatusAccepted)
}

func (handler *AuthHandler) verify(w http.ResponseWriter, r *http.Request) {
	if !handler.allowOrigin(w, r) {
		return
	}

	var request verifyRequest
	if !handler.decode(w, r, &request) {
		return
	}

	session, err := handler.service.Verify(r.Context(), request.Email, request.Code)
	if err != nil {
		if errors.Is(err, user.ErrInvalidLogin) {
			handler.writeError(w, http.StatusUnauthorized, "invalid_login")

			return
		}

		handler.logger.ErrorContext(r.Context(), "verify login", "error", err)
		handler.writeError(w, http.StatusInternalServerError, "internal")

		return
	}

	handler.setSessionCookie(w, session.Token, session.ExpiresAt)
	handler.writeJSON(w, r, http.StatusOK, verifyResponse{
		User: verifiedUser{ID: session.User.ID, NeedsOnboarding: session.User.NeedsOnboarding()},
	})
}

func (handler *AuthHandler) logout(w http.ResponseWriter, r *http.Request) {
	if !handler.allowOrigin(w, r) {
		return
	}

	if err := handler.service.Logout(r.Context(), readSessionCookie(r)); err != nil {
		handler.logger.ErrorContext(r.Context(), "logout", "error", err)
		handler.writeError(w, http.StatusInternalServerError, "internal")

		return
	}

	handler.clearSessionCookie(w)
	handler.writeNoStore(w)
	w.WriteHeader(http.StatusNoContent)
}

func (handler *AuthHandler) me(w http.ResponseWriter, r *http.Request) {
	account, session, err := handler.service.CurrentUser(r.Context(), readSessionCookie(r))
	if err != nil {
		handler.writeAuthError(w, r, err, "load current user")

		return
	}

	if session != nil {
		handler.setSessionCookie(w, session.Token, session.ExpiresAt)
	}

	handler.writeJSON(w, r, http.StatusOK, profileBody(account))
}

func (handler *AuthHandler) patchMe(w http.ResponseWriter, r *http.Request) {
	if !handler.allowOrigin(w, r) {
		return
	}

	var request profilePatchRequest
	if !handler.decode(w, r, &request) {
		return
	}

	account, session, err := handler.service.UpdateProfile(r.Context(), readSessionCookie(r), user.ProfilePatch{
		Timezone:       request.Timezone,
		NativeLanguage: request.NativeLanguage,
		LearningGoal:   request.LearningGoal,
		TargetLevel:    request.TargetLevel,
	})
	if err != nil {
		handler.writeAuthError(w, r, err, "update profile")

		return
	}

	if session != nil {
		handler.setSessionCookie(w, session.Token, session.ExpiresAt)
	}

	handler.writeJSON(w, r, http.StatusOK, profileBody(account))
}

func (handler *AuthHandler) deleteMe(w http.ResponseWriter, r *http.Request) {
	if !handler.allowOrigin(w, r) {
		return
	}

	if err := handler.service.DeleteAccount(r.Context(), readSessionCookie(r)); err != nil {
		handler.writeAuthError(w, r, err, "delete account")

		return
	}

	handler.clearSessionCookie(w)
	handler.writeNoStore(w)
	w.WriteHeader(http.StatusNoContent)
}

func (handler *AuthHandler) writeAuthError(w http.ResponseWriter, r *http.Request, err error, action string) {
	switch {
	case errors.Is(err, user.ErrUnauthorized):
		handler.writeError(w, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, user.ErrEmptyProfile),
		errors.Is(err, user.ErrInvalidTimezone),
		errors.Is(err, user.ErrInvalidLanguage),
		errors.Is(err, user.ErrInvalidGoal),
		errors.Is(err, user.ErrInvalidLevel):
		handler.writeError(w, http.StatusBadRequest, "invalid_profile")
	default:
		handler.logger.ErrorContext(r.Context(), action, "error", err)
		handler.writeError(w, http.StatusInternalServerError, "internal")
	}
}

func (handler *AuthHandler) allowOrigin(w http.ResponseWriter, r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}

	if origin == "null" || !originMatches(origin, r) {
		handler.writeError(w, http.StatusForbidden, "forbidden_origin")

		return false
	}

	return true
}

func originMatches(origin string, r *http.Request) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false
	}

	return parsed.Scheme == requestScheme(r) && strings.EqualFold(parsed.Host, r.Host)
}

func requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}

	return "http"
}

func (handler *AuthHandler) decode(w http.ResponseWriter, r *http.Request, dest any) bool {
	defer func() { _ = r.Body.Close() }()

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dest); err != nil {
		handler.writeError(w, http.StatusBadRequest, "invalid_json")

		return false
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		handler.writeError(w, http.StatusBadRequest, "invalid_json")

		return false
	}

	return true
}

func (handler *AuthHandler) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Local HTTP cannot set Secure; production TLS is not in this stage.
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true,
		Secure:   handler.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (handler *AuthHandler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Local HTTP cannot set Secure; production TLS is not in this stage.
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   handler.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (handler *AuthHandler) writeJSON(w http.ResponseWriter, r *http.Request, status int, body any) {
	handler.writeNoStore(w)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		handler.logger.WarnContext(r.Context(), "write json response", "error", err)
	}
}

func readSessionCookie(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}

	return cookie.Value
}
