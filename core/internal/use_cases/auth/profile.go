package auth

import (
	"context"
	"fmt"

	"github.com/SergProg08/english_app/core/internal/entities/user"
)

func (service *Service) UpdateProfile(
	ctx context.Context,
	token string,
	patch user.ProfilePatch,
) (user.User, *Session, error) {
	account, lastSeenAt, err := service.authenticate(ctx, token)
	if err != nil {
		return user.User{}, nil, err
	}

	normalized := patch.Normalized()
	if err := normalized.Validate(); err != nil {
		return user.User{}, nil, err
	}

	updated, err := service.store.UpdateProfile(ctx, account.ID, normalized)
	if err != nil {
		return user.User{}, nil, fmt.Errorf("update profile: %w", err)
	}

	session, err := service.refreshIfDue(ctx, token, updated, lastSeenAt)
	if err != nil {
		return user.User{}, nil, err
	}

	return updated, session, nil
}
