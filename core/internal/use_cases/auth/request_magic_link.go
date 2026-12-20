package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/SergProg08/english_app/core/internal/entities/user"
)

func (service *Service) RequestMagicLink(ctx context.Context, rawEmail string) error {
	email, err := user.NormalizeEmail(rawEmail)
	if err != nil {
		return err
	}

	code, err := randomLoginCode()
	if err != nil {
		return err
	}

	codeID, err := newUUID()
	if err != nil {
		return err
	}

	issued, err := service.store.IssueCode(
		ctx,
		email,
		codeID,
		service.codeHash(codeID, code),
		time.Now().UTC().Add(service.codeTTL),
		maxLettersPerHour,
		loginWindow,
	)
	if err != nil {
		return fmt.Errorf("issue login code: %w", err)
	}

	if !issued {
		return nil
	}

	if err := service.mailer.SendLoginCode(ctx, email, code); err != nil {
		return fmt.Errorf("send login code: %w", err)
	}

	return nil
}
