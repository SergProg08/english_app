package httpapi

import (
	"context"

	"github.com/SergProg08/english_app/core/internal/entities/user"
	"github.com/SergProg08/english_app/core/internal/use_cases/auth"
)

type AuthService interface {
	RequestMagicLink(ctx context.Context, email string) error
	Verify(ctx context.Context, email, code string) (auth.Session, error)
	Logout(ctx context.Context, token string) error
	CurrentUser(ctx context.Context, token string) (user.User, *auth.Session, error)
	UpdateProfile(ctx context.Context, token string, patch user.ProfilePatch) (user.User, *auth.Session, error)
	DeleteAccount(ctx context.Context, token string) error
}
