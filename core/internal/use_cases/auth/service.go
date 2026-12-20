package auth

import (
	"time"

	"github.com/SergProg08/english_app/core/internal/entities/user"
)

const (
	maxLettersPerHour = 5
	loginWindow       = time.Hour
	maxLoginAttempts  = 5
	sessionTokenBytes = 32
)

type Service struct {
	store          Store
	mailer         Mailer
	secret         []byte
	codeTTL        time.Duration
	sessionTTL     time.Duration
	sessionRefresh time.Duration
}

type Session struct {
	Token     string
	ExpiresAt time.Time
	User      user.User
}

func New(
	store Store,
	mailer Mailer,
	secret []byte,
	codeTTL, sessionTTL, sessionRefresh time.Duration,
) *Service {
	return &Service{
		store: store, mailer: mailer, secret: secret,
		codeTTL: codeTTL, sessionTTL: sessionTTL, sessionRefresh: sessionRefresh,
	}
}
