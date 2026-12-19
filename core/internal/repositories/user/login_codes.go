package user

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	userentity "github.com/SergProg08/english_app/core/internal/entities/user"
)

func (store *Users) IssueCode(
	ctx context.Context,
	email, codeID string,
	codeHash []byte,
	expiresAt time.Time,
	maxPerHour int,
	window time.Duration,
) (bool, error) {
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin issue code: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockEmail(ctx, tx, email); err != nil {
		return false, err
	}

	if err := deleteStale(ctx, tx, email, window); err != nil {
		return false, err
	}

	var recent int
	if err := tx.QueryRow(
		ctx,
		`SELECT count(*) FROM login_codes WHERE email = $1 AND created_at > $2`,
		email,
		time.Now().UTC().Add(-window),
	).Scan(&recent); err != nil {
		return false, fmt.Errorf("count recent login codes: %w", err)
	}

	if recent >= maxPerHour {
		if err := tx.Commit(ctx); err != nil {
			return false, fmt.Errorf("commit rate-limited issue: %w", err)
		}

		return false, nil
	}

	if _, err := tx.Exec(
		ctx,
		`UPDATE login_codes SET consumed_at = now() WHERE email = $1 AND consumed_at IS NULL`,
		email,
	); err != nil {
		return false, fmt.Errorf("invalidate previous login codes: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO login_codes (id, email, code_hash, expires_at) VALUES ($1, $2, $3, $4)`,
		codeID,
		email,
		codeHash,
		expiresAt,
	); err != nil {
		return false, fmt.Errorf("insert login code: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit issue code: %w", err)
	}

	return true, nil
}

func (store *Users) CompleteLogin(
	ctx context.Context,
	email string,
	checker func(codeID string, storedHash []byte) bool,
	sessionHash []byte,
	sessionExpires time.Time,
	maxAttempts int,
) (userentity.User, error) {
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return userentity.User{}, fmt.Errorf("begin complete login: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockEmail(ctx, tx, email); err != nil {
		return userentity.User{}, err
	}

	var (
		codeID    string
		stored    []byte
		attempts  int
		expiresAt time.Time
	)

	err = tx.QueryRow(
		ctx,
		`SELECT id::text, code_hash, attempt_count, expires_at
		 FROM login_codes
		 WHERE email = $1 AND consumed_at IS NULL
		 ORDER BY created_at DESC
		 LIMIT 1
		 FOR UPDATE`,
		email,
	).Scan(&codeID, &stored, &attempts, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return userentity.User{}, userentity.ErrInvalidLogin
	}

	if err != nil {
		return userentity.User{}, fmt.Errorf("load login code: %w", err)
	}

	expired := !expiresAt.After(time.Now().UTC())
	blocked := attempts >= maxAttempts
	matched := checker(codeID, stored)

	if expired || blocked || !matched {
		if !expired && !blocked && !matched {
			if _, err := tx.Exec(
				ctx,
				`UPDATE login_codes SET attempt_count = attempt_count + 1 WHERE id = $1`,
				codeID,
			); err != nil {
				return userentity.User{}, fmt.Errorf("increment login attempts: %w", err)
			}
		}

		if err := tx.Commit(ctx); err != nil {
			return userentity.User{}, fmt.Errorf("commit failed login: %w", err)
		}

		return userentity.User{}, userentity.ErrInvalidLogin
	}

	if _, err := tx.Exec(ctx, `UPDATE login_codes SET consumed_at = now() WHERE id = $1`, codeID); err != nil {
		return userentity.User{}, fmt.Errorf("consume login code: %w", err)
	}

	account, err := upsertUser(ctx, tx, email)
	if err != nil {
		return userentity.User{}, err
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO browser_sessions (id, user_id, token_hash, expires_at)
		 VALUES (gen_random_uuid(), $1, $2, $3)`,
		account.ID,
		sessionHash,
		sessionExpires,
	); err != nil {
		return userentity.User{}, fmt.Errorf("insert browser session: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return userentity.User{}, fmt.Errorf("commit complete login: %w", err)
	}

	return account, nil
}

func upsertUser(ctx context.Context, tx pgx.Tx, email string) (userentity.User, error) {
	account, err := scanUser(tx.QueryRow(
		ctx,
		`INSERT INTO users (id, email) VALUES (gen_random_uuid(), $1)
		 ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
		 RETURNING id::text, email, timezone, native_language, current_level,
		           learning_goal, target_level, balance_seconds, created_at`,
		email,
	))
	if err != nil {
		return userentity.User{}, fmt.Errorf("upsert user: %w", err)
	}

	return account, nil
}
