package user

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	userentity "github.com/SergProg08/english_app/core/internal/entities/user"
)

type Users struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Users {
	return &Users{pool: pool}
}

func lockEmail(ctx context.Context, tx pgx.Tx, email string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, email); err != nil {
		return fmt.Errorf("lock email: %w", err)
	}

	return nil
}

func deleteStale(ctx context.Context, tx pgx.Tx, email string, window time.Duration) error {
	if _, err := tx.Exec(
		ctx,
		`DELETE FROM login_codes
		 WHERE email = $1 AND created_at < $2`,
		email,
		time.Now().UTC().Add(-window),
	); err != nil {
		return fmt.Errorf("delete stale login codes: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`DELETE FROM browser_sessions
		 WHERE expires_at < now()
		   AND user_id IN (SELECT id FROM users WHERE email = $1)`,
		email,
	); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}

	return nil
}

func scanUser(row pgx.Row) (userentity.User, error) {
	var account userentity.User

	err := row.Scan(
		&account.ID,
		&account.Email,
		&account.Timezone,
		&account.NativeLanguage,
		&account.CurrentLevel,
		&account.LearningGoal,
		&account.TargetLevel,
		&account.BalanceSeconds,
		&account.CreatedAt,
	)

	return account, err
}
