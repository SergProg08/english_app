package user

import (
	"net/mail"
	"strings"
	"time"
)

const (
	GoalIT          = "it"
	GoalRelocation  = "relocation"
	GoalTravel      = "travel"
	GoalGeneral     = "general"
	maxEmailLength  = 254
	LoginCodeLength = 6
)

var (
	knownGoals = map[string]struct{}{
		GoalIT: {}, GoalRelocation: {}, GoalTravel: {}, GoalGeneral: {},
	}
	knownLevels = map[string]struct{}{
		"A1": {}, "A2": {}, "B1": {}, "B2": {}, "C1": {}, "C2": {},
	}
)

// User is the account record used by sign-in and profile updates.
type User struct {
	ID             string
	Email          string
	Timezone       *string
	NativeLanguage *string
	CurrentLevel   *string
	LearningGoal   *string
	TargetLevel    *string
	BalanceSeconds int
	CreatedAt      time.Time
}

// ProfilePatch carries optional profile fields from PATCH /v1/me.
type ProfilePatch struct {
	Timezone       *string
	NativeLanguage *string
	LearningGoal   *string
	TargetLevel    *string
}

func (u User) NeedsOnboarding() bool {
	return blank(u.Timezone) || blank(u.NativeLanguage) || blank(u.LearningGoal) || blank(u.TargetLevel)
}

func NormalizeEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxEmailLength {
		return "", ErrInvalidEmail
	}

	parsed, err := mail.ParseAddress(trimmed)
	if err != nil || parsed.Address != trimmed {
		return "", ErrInvalidEmail
	}

	normalized := strings.ToLower(parsed.Address)
	if !strings.Contains(normalized, "@") {
		return "", ErrInvalidEmail
	}

	return normalized, nil
}

func NormalizeLoginCode(raw string) (string, error) {
	code := strings.TrimSpace(raw)
	if len(code) != LoginCodeLength {
		return "", ErrInvalidCode
	}

	for _, r := range code {
		if r < '0' || r > '9' {
			return "", ErrInvalidCode
		}
	}

	return code, nil
}

func (p ProfilePatch) Validate() error {
	if p.Timezone == nil && p.NativeLanguage == nil && p.LearningGoal == nil && p.TargetLevel == nil {
		return ErrEmptyProfile
	}

	if p.Timezone != nil {
		timezone := strings.TrimSpace(*p.Timezone)
		if timezone == "" || strings.EqualFold(timezone, "Local") {
			return ErrInvalidTimezone
		}

		if _, err := time.LoadLocation(timezone); err != nil {
			return ErrInvalidTimezone
		}
	}

	if p.NativeLanguage != nil {
		language := strings.TrimSpace(*p.NativeLanguage)
		if language == "" || len(language) > 16 {
			return ErrInvalidLanguage
		}
	}

	if p.LearningGoal != nil {
		if _, ok := knownGoals[strings.TrimSpace(*p.LearningGoal)]; !ok {
			return ErrInvalidGoal
		}
	}

	if p.TargetLevel != nil {
		if _, ok := knownLevels[strings.TrimSpace(*p.TargetLevel)]; !ok {
			return ErrInvalidLevel
		}
	}

	return nil
}

func (p ProfilePatch) Normalized() ProfilePatch {
	return ProfilePatch{
		Timezone:       trimPtr(p.Timezone),
		NativeLanguage: trimPtr(p.NativeLanguage),
		LearningGoal:   trimPtr(p.LearningGoal),
		TargetLevel:    trimPtr(p.TargetLevel),
	}
}

func blank(value *string) bool {
	return value == nil || strings.TrimSpace(*value) == ""
}

func trimPtr(value *string) *string {
	if value == nil {
		return nil
	}

	trimmed := strings.TrimSpace(*value)

	return &trimmed
}
