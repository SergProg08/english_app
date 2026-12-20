package user

import "errors"

var (
	ErrInvalidEmail    = errors.New("invalid email")
	ErrInvalidCode     = errors.New("invalid login code")
	ErrEmptyProfile    = errors.New("profile patch is empty")
	ErrInvalidTimezone = errors.New("invalid timezone")
	ErrInvalidLanguage = errors.New("invalid native language")
	ErrInvalidGoal     = errors.New("invalid learning goal")
	ErrInvalidLevel    = errors.New("invalid target level")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrInvalidLogin    = errors.New("invalid login")
)
