package auth

import (
	"context"
	"fmt"
)

func (service *Service) DeleteAccount(ctx context.Context, token string) error {
	account, _, err := service.authenticate(ctx, token)
	if err != nil {
		return err
	}

	if err := service.store.DeleteAccount(ctx, account.ID, account.Email); err != nil {
		return fmt.Errorf("delete account: %w", err)
	}

	return nil
}
