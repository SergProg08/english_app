package auth

import (
	"context"
	"time"

	"github.com/SergProg08/english_app/core/internal/entities/user"
)

type Store interface {
	IssueCode(
		ctx context.Context,
		email, codeID string,
		codeHash []byte,
		expiresAt time.Time,
		maxPerHour int,
		window time.Duration,
	) (bool, error)
	CompleteLogin(
		ctx context.Context,
		email string,
		checker func(codeID string, storedHash []byte) bool,
		sessionHash []byte,
		sessionExpires time.Time,
		maxAttempts int,
	) (user.User, error)
	SessionUser(ctx context.Context, tokenHash []byte) (user.User, time.Time, time.Time, error)
	RefreshSession(ctx context.Context, tokenHash []byte, expiresAt time.Time) error
	DeleteSession(ctx context.Context, tokenHash []byte) error
	UpdateProfile(ctx context.Context, userID string, patch user.ProfilePatch) (user.User, error)
	DeleteAccount(ctx context.Context, userID, email string) error
}

type Mailer interface {
	SendLoginCode(ctx context.Context, email, code string) error
}
