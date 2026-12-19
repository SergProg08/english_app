package httpapi

import "github.com/SergProg08/english_app/core/internal/entities/user"

type magicLinkRequest struct {
	Email string `json:"email"`
}

type verifyRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type profilePatchRequest struct {
	Timezone       *string `json:"timezone"`
	NativeLanguage *string `json:"native_language"`
	LearningGoal   *string `json:"learning_goal"`
	TargetLevel    *string `json:"target_level"`
}

type verifyResponse struct {
	User verifiedUser `json:"user"`
}

type verifiedUser struct {
	ID              string `json:"id"`
	NeedsOnboarding bool   `json:"needs_onboarding"`
}

type profileResponse struct {
	ID              string  `json:"id"`
	Email           string  `json:"email"`
	Timezone        *string `json:"timezone"`
	NativeLanguage  *string `json:"native_language"`
	CurrentLevel    *string `json:"current_level"`
	LearningGoal    *string `json:"learning_goal"`
	TargetLevel     *string `json:"target_level"`
	BalanceSeconds  int     `json:"balance_seconds"`
	NeedsOnboarding bool    `json:"needs_onboarding"`
}

type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code string `json:"code"`
}

func profileBody(account user.User) profileResponse {
	return profileResponse{
		ID:              account.ID,
		Email:           account.Email,
		Timezone:        account.Timezone,
		NativeLanguage:  account.NativeLanguage,
		CurrentLevel:    account.CurrentLevel,
		LearningGoal:    account.LearningGoal,
		TargetLevel:     account.TargetLevel,
		BalanceSeconds:  account.BalanceSeconds,
		NeedsOnboarding: account.NeedsOnboarding(),
	}
}
