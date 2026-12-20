package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/SergProg08/english_app/core/internal/entities/user"
)

func (service *Service) CurrentUser(ctx context.Context, token string) (user.User, *Session, error) {
	account, lastSeenAt, err := service.authenticate(ctx, token)
	if err != nil {
		return user.User{}, nil, err
	}

	session, err := service.refreshIfDue(ctx, token, account, lastSeenAt)
	if err != nil {
		return user.User{}, nil, err
	}

	return account, session, nil
}

func (service *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}

	if err := service.store.DeleteSession(ctx, hashToken(token)); err != nil {
		return fmt.Errorf("logout: %w", err)
	}

	return nil
}

func (service *Service) authenticate(ctx context.Context, token string) (user.User, time.Time, error) {
	if token == "" {
		return user.User{}, time.Time{}, user.ErrUnauthorized
	}

	account, _, lastSeenAt, err := service.store.SessionUser(ctx, hashToken(token))
	if err != nil {
		return user.User{}, time.Time{}, fmt.Errorf("load session: %w", err)
	}

	return account, lastSeenAt, nil
}

func (service *Service) refreshIfDue(
	ctx context.Context,
	token string,
	account user.User,
	lastSeenAt time.Time,
) (*Session, error) {
	if time.Since(lastSeenAt) < service.sessionRefresh {
		return nil, nil
	}

	expiresAt := time.Now().UTC().Add(service.sessionTTL)
	if err := service.store.RefreshSession(ctx, hashToken(token), expiresAt); err != nil {
		return nil, fmt.Errorf("refresh session: %w", err)
	}

	return &Session{Token: token, ExpiresAt: expiresAt, User: account}, nil
}
