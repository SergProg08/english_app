//go:build integration

package user_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	userentity "github.com/SergProg08/english_app/core/internal/entities/user"
	userrepo "github.com/SergProg08/english_app/core/internal/repositories/user"
)

func TestUsers_CompleteLoginRollsBackWhenSessionInsertFails(t *testing.T) {
	pool := openLocalPool(t)
	store := userrepo.New(pool)
	email := uniqueRepoEmail(t, pool, "rollback")
	codeID := mustUUID(t)
	codeHash := []byte("login-code-hash-rollback")
	sessionHash := uniqueHash(t)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	issued, err := store.IssueCode(ctx, email, codeID, codeHash, time.Now().UTC().Add(10*time.Minute), 5, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !issued {
		t.Fatal("login code must be issued")
	}

	existingUser := insertUser(t, pool, uniqueRepoEmail(t, pool, "holder"))
	insertSession(t, pool, existingUser, sessionHash)

	_, err = store.CompleteLogin(
		ctx,
		email,
		func(gotID string, stored []byte) bool {
			return gotID == codeID && bytes.Equal(stored, codeHash)
		},
		sessionHash,
		time.Now().UTC().Add(time.Hour),
		5,
	)
	if err == nil {
		t.Fatal("duplicate session hash must fail")
	}

	if errors.Is(err, userentity.ErrInvalidLogin) {
		t.Fatal("session insert failure must not look like invalid login")
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "browser_sessions_token_hash_unique" {
		t.Fatalf("CompleteLogin() error = %v, want unique token hash violation", err)
	}

	var consumed *time.Time
	if err := pool.QueryRow(ctx, `SELECT consumed_at FROM login_codes WHERE id = $1`, codeID).Scan(&consumed); err != nil {
		t.Fatal(err)
	}
	if consumed != nil {
		t.Fatal("failed session insert must roll back code consumption")
	}

	var users int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE email = $1`, email).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if users != 0 {
		t.Fatal("failed session insert must roll back user upsert")
	}
}

func TestUsers_CompleteLoginRejectsCodeExpiredWhileWaitingForLock(t *testing.T) {
	pool := openLocalPool(t)
	store := userrepo.New(pool)
	email := uniqueRepoEmail(t, pool, "lock-expiry")
	codeID := mustUUID(t)
	codeHash := []byte("login-code-hash-lock-expiry")

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	issued, err := store.IssueCode(ctx, email, codeID, codeHash, time.Now().UTC().Add(2*time.Second), 5, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !issued {
		t.Fatal("login code must be issued")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		rollbackCtx, rollbackCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer rollbackCancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, email); err != nil {
		t.Fatal(err)
	}

	sessionHash := uniqueHash(t)
	done := make(chan error, 1)
	go func() {
		_, loginErr := store.CompleteLogin(
			ctx,
			email,
			func(gotID string, stored []byte) bool {
				return gotID == codeID && bytes.Equal(stored, codeHash)
			},
			sessionHash,
			time.Now().UTC().Add(time.Hour),
			5,
		)
		done <- loginErr
	}()

	time.Sleep(2500 * time.Millisecond)

	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	select {
	case loginErr := <-done:
		if !errors.Is(loginErr, userentity.ErrInvalidLogin) {
			t.Fatalf("CompleteLogin() error = %v, want invalid login", loginErr)
		}
	case <-ctx.Done():
		t.Fatal("CompleteLogin did not finish after lock release")
	}

	var consumed *time.Time
	if err := pool.QueryRow(ctx, `SELECT consumed_at FROM login_codes WHERE id = $1`, codeID).Scan(&consumed); err != nil {
		t.Fatal(err)
	}
	if consumed != nil {
		t.Fatal("code expired during lock wait must stay unconsumed")
	}
}

func openLocalPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	raw := requireLocalDatabaseURL(t)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	return pool
}

func requireLocalDatabaseURL(t *testing.T) string {
	t.Helper()

	raw := os.Getenv("DATABASE_URL")
	if raw == "" {
		t.Fatal("DATABASE_URL is required")
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	host := parsed.Hostname()
	if host != "postgres" && host != "localhost" && host != "127.0.0.1" {
		t.Fatalf("refusing non-local database host %q", host)
	}

	return raw
}

func uniqueRepoEmail(t *testing.T, pool *pgxpool.Pool, prefix string) string {
	t.Helper()

	email := fmt.Sprintf("%s-%d@example.com", prefix, time.Now().UnixNano())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if _, err := pool.Exec(ctx, `DELETE FROM login_codes WHERE email = $1`, email); err != nil {
			t.Errorf("cleanup login codes: %v", err)
		}

		if _, err := pool.Exec(ctx, `DELETE FROM users WHERE email = $1`, email); err != nil {
			t.Errorf("cleanup user: %v", err)
		}
	})

	return email
}

func insertUser(t *testing.T, pool *pgxpool.Pool, email string) string {
	t.Helper()

	var id string
	if err := pool.QueryRow(t.Context(), `INSERT INTO users (id, email) VALUES (gen_random_uuid(), $1) RETURNING id::text`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}

	return id
}

func insertSession(t *testing.T, pool *pgxpool.Pool, userID string, tokenHash []byte) {
	t.Helper()

	_, err := pool.Exec(
		t.Context(),
		`INSERT INTO browser_sessions (id, user_id, token_hash, expires_at)
		 VALUES (gen_random_uuid(), $1, $2, now() + interval '1 hour')`,
		userID,
		tokenHash,
	)
	if err != nil {
		t.Fatal(err)
	}
}

func uniqueHash(t *testing.T) []byte {
	t.Helper()

	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}

	return raw
}

func mustUUID(t *testing.T) string {
	t.Helper()

	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}

	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80

	encoded := hex.EncodeToString(raw[:])

	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:]
}
