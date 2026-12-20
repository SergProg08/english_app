package user

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	userentity "github.com/SergProg08/english_app/core/internal/entities/user"
)

func (store *Users) SessionUser(ctx context.Context, tokenHash []byte) (userentity.User, time.Time, time.Time, error) {
	var (
		account    userentity.User
		expiresAt  time.Time
		lastSeenAt time.Time
	)

	err := store.pool.QueryRow(
		ctx,
		`SELECT u.id::text, u.email, u.timezone, u.native_language, u.current_level,
		        u.learning_goal, u.target_level, u.balance_seconds, u.created_at,
		        s.expires_at, s.last_seen_at
		 FROM browser_sessions s
		 JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = $1 AND s.expires_at > now()`,
		tokenHash,
	).Scan(
		&account.ID,
		&account.Email,
		&account.Timezone,
		&account.NativeLanguage,
		&account.CurrentLevel,
		&account.LearningGoal,
		&account.TargetLevel,
		&account.BalanceSeconds,
		&account.CreatedAt,
		&expiresAt,
		&lastSeenAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return userentity.User{}, time.Time{}, time.Time{}, userentity.ErrUnauthorized
	}

	if err != nil {
		return userentity.User{}, time.Time{}, time.Time{}, fmt.Errorf("load session user: %w", err)
	}

	return account, expiresAt, lastSeenAt, nil
}

func (store *Users) RefreshSession(ctx context.Context, tokenHash []byte, expiresAt time.Time) error {
	tag, err := store.pool.Exec(
		ctx,
		`UPDATE browser_sessions
		 SET expires_at = $2, last_seen_at = now()
		 WHERE token_hash = $1 AND expires_at > now()`,
		tokenHash,
		expiresAt,
	)
	if err != nil {
		return fmt.Errorf("refresh browser session: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return userentity.ErrUnauthorized
	}

	return nil
}

func (store *Users) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := store.pool.Exec(ctx, `DELETE FROM browser_sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("delete browser session: %w", err)
	}

	return nil
}
