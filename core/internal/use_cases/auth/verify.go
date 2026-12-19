package auth

import (
	"context"
	"crypto/hmac"
	"fmt"
	"time"

	"github.com/SergProg08/english_app/core/internal/entities/user"
)

func (service *Service) Verify(ctx context.Context, rawEmail, rawCode string) (Session, error) {
	email, err := user.NormalizeEmail(rawEmail)
	if err != nil {
		return Session{}, user.ErrInvalidLogin
	}

	code, err := user.NormalizeLoginCode(rawCode)
	if err != nil {
		return Session{}, user.ErrInvalidLogin
	}

	token, tokenHash, err := newSessionToken()
	if err != nil {
		return Session{}, err
	}

	expiresAt := time.Now().UTC().Add(service.sessionTTL)

	account, err := service.store.CompleteLogin(
		ctx,
		email,
		func(codeID string, storedHash []byte) bool {
			return hmac.Equal(storedHash, service.codeHash(codeID, code))
		},
		tokenHash,
		expiresAt,
		maxLoginAttempts,
	)
	if err != nil {
		return Session{}, fmt.Errorf("complete login: %w", err)
	}

	return Session{Token: token, ExpiresAt: expiresAt, User: account}, nil
}
