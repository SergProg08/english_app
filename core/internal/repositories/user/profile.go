package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	userentity "github.com/SergProg08/english_app/core/internal/entities/user"
)

func (store *Users) UpdateProfile(ctx context.Context, userID string, patch userentity.ProfilePatch) (userentity.User, error) {
	account, err := scanUser(store.pool.QueryRow(
		ctx,
		`UPDATE users
		 SET timezone = COALESCE($2, timezone),
		     native_language = COALESCE($3, native_language),
		     learning_goal = COALESCE($4, learning_goal),
		     target_level = COALESCE($5, target_level)
		 WHERE id = $1
		 RETURNING id::text, email, timezone, native_language, current_level,
		           learning_goal, target_level, balance_seconds, created_at`,
		userID,
		patch.Timezone,
		patch.NativeLanguage,
		patch.LearningGoal,
		patch.TargetLevel,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return userentity.User{}, userentity.ErrUnauthorized
	}

	if err != nil {
		return userentity.User{}, fmt.Errorf("update profile: %w", err)
	}

	return account, nil
}
