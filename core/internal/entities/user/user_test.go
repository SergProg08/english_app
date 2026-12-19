package user_test

import (
	"errors"
	"testing"

	"github.com/SergProg08/english_app/core/internal/entities/user"
)

func TestNormalizeEmail(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		input     string
		want      string
		wantError error
	}{
		{name: "success_lowercases", input: " Ada@Example.COM ", want: "ada@example.com"},
		{name: "fail_empty", input: " ", wantError: user.ErrInvalidEmail},
		{name: "fail_display_name", input: "Ada <ada@example.com>", wantError: user.ErrInvalidEmail},
		{name: "fail_missing_at", input: "ada.example.com", wantError: user.ErrInvalidEmail},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := user.NormalizeEmail(tt.input)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("NormalizeEmail() error = %v, want %v", err, tt.wantError)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if got != tt.want {
				t.Fatalf("NormalizeEmail() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNormalizeLoginCode(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		input     string
		want      string
		wantError error
	}{
		{name: "success_leading_zero", input: " 012345 ", want: "012345"},
		{name: "fail_short", input: "12345", wantError: user.ErrInvalidCode},
		{name: "fail_unicode_digit", input: "１２３４５６", wantError: user.ErrInvalidCode},
		{name: "fail_letters", input: "12ab56", wantError: user.ErrInvalidCode},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := user.NormalizeLoginCode(tt.input)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("NormalizeLoginCode() error = %v, want %v", err, tt.wantError)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if got != tt.want {
				t.Fatalf("NormalizeLoginCode() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestProfilePatch_Validate(t *testing.T) {
	t.Parallel()

	timezone := "Europe/Moscow"
	language := "ru"
	goal := user.GoalIT
	level := "B1"
	local := "Local"
	badGoal := "school"

	cases := []struct {
		name      string
		patch     user.ProfilePatch
		wantError error
	}{
		{
			name: "success_full_patch",
			patch: user.ProfilePatch{
				Timezone: &timezone, NativeLanguage: &language, LearningGoal: &goal, TargetLevel: &level,
			},
		},
		{name: "fail_empty", patch: user.ProfilePatch{}, wantError: user.ErrEmptyProfile},
		{name: "fail_local_timezone", patch: user.ProfilePatch{Timezone: &local}, wantError: user.ErrInvalidTimezone},
		{name: "fail_unknown_goal", patch: user.ProfilePatch{LearningGoal: &badGoal}, wantError: user.ErrInvalidGoal},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.patch.Validate()
			if tt.wantError == nil && err != nil {
				t.Fatal(err)
			}

			if tt.wantError != nil && !errors.Is(err, tt.wantError) {
				t.Fatalf("Validate() error = %v, want %v", err, tt.wantError)
			}
		})
	}
}

func TestUser_NeedsOnboarding(t *testing.T) {
	t.Parallel()

	timezone := "Europe/Moscow"
	language := "ru"
	goal := user.GoalGeneral
	level := "A2"
	complete := user.User{
		Timezone: &timezone, NativeLanguage: &language, LearningGoal: &goal, TargetLevel: &level,
	}
	if complete.NeedsOnboarding() {
		t.Fatal("filled profile must not need onboarding")
	}

	if !(user.User{Timezone: &timezone}).NeedsOnboarding() {
		t.Fatal("partial profile must need onboarding")
	}
}
