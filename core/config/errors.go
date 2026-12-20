package config

import "errors"

var (
	ErrUnsupportedMode    = errors.New("only local mode is implemented")
	ErrInvalidTimeout     = errors.New("timeouts must be positive")
	ErrMissingConnections = errors.New("DATABASE_URL and REDIS_URL are required")
	ErrInvalidDatabaseURL = errors.New("invalid DATABASE_URL")
	ErrInvalidRedisURL    = errors.New("invalid REDIS_URL")
	ErrInvalidPort        = errors.New("listener port must be between 1 and 65535")
	ErrInvalidMail        = errors.New("smtp address and sender are required")
	ErrInvalidAuthTTL     = errors.New("auth ttl values must be positive")
)
