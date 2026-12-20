-- Users, login codes and browser sessions for local-mail sign-in.
-- +goose Up
CREATE TABLE users (
    id uuid PRIMARY KEY,
    email text NOT NULL,
    timezone text,
    native_language text,
    current_level text,
    learning_goal text,
    target_level text,
    xp_points integer NOT NULL DEFAULT 0,
    streak_days integer NOT NULL DEFAULT 0,
    last_active_on date,
    balance_seconds integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_email_unique UNIQUE (email),
    CONSTRAINT users_email_canonical CHECK (email = lower(email) AND email <> '' AND position('@' IN email) > 1),
    CONSTRAINT users_balance_non_negative CHECK (balance_seconds >= 0),
    CONSTRAINT users_xp_non_negative CHECK (xp_points >= 0),
    CONSTRAINT users_streak_non_negative CHECK (streak_days >= 0),
    CONSTRAINT users_current_level_cefr CHECK (
        current_level IS NULL OR current_level IN ('A1', 'A2', 'B1', 'B2', 'C1', 'C2')
    ),
    CONSTRAINT users_target_level_cefr CHECK (
        target_level IS NULL OR target_level IN ('A1', 'A2', 'B1', 'B2', 'C1', 'C2')
    ),
    CONSTRAINT users_learning_goal_known CHECK (
        learning_goal IS NULL OR learning_goal IN ('it', 'relocation', 'travel', 'general')
    )
);

CREATE TABLE login_codes (
    id uuid PRIMARY KEY,
    email text NOT NULL,
    code_hash bytea NOT NULL,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    attempt_count integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT login_codes_email_canonical CHECK (email = lower(email) AND email <> '' AND position('@' IN email) > 1),
    CONSTRAINT login_codes_attempts_non_negative CHECK (attempt_count >= 0),
    CONSTRAINT login_codes_expiry_after_create CHECK (expires_at > created_at)
);

CREATE INDEX login_codes_email_created_at_idx ON login_codes (email, created_at DESC);

CREATE TABLE browser_sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash bytea NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT browser_sessions_token_hash_unique UNIQUE (token_hash),
    CONSTRAINT browser_sessions_expiry_after_create CHECK (expires_at > created_at)
);

CREATE INDEX browser_sessions_user_id_idx ON browser_sessions (user_id);

-- +goose Down
DROP TABLE IF EXISTS browser_sessions;
DROP TABLE IF EXISTS login_codes;
DROP TABLE IF EXISTS users;
