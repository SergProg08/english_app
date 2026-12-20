package user

import (
	"context"
	"fmt"

	userentity "github.com/SergProg08/english_app/core/internal/entities/user"
)

func (store *Users) DeleteAccount(ctx context.Context, userID, email string) error {
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete account: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockEmail(ctx, tx, email); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM login_codes WHERE email = $1`, email); err != nil {
		return fmt.Errorf("delete login codes: %w", err)
	}

	tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return userentity.ErrUnauthorized
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete account: %w", err)
	}

	return nil
}
