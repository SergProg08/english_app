//go:build integration

package test_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

var loginCodePattern = regexp.MustCompile(`\b(\d{6})\b`)

func TestAuth_LocalMailLifecycle(t *testing.T) {
	client := newAPIClient(t)
	email := uniqueEmail(t, "lifecycle")

	requestCode(t, client, email)
	code := waitForCode(t, email, 0)

	session := verifyCode(t, client, email, code)
	if session.UserID == "" || !session.NeedsOnboarding {
		t.Fatalf("first login must create an onboarding user, got %+v", session)
	}

	assertSessionCookie(t, session.Cookie)

	profile := getMe(t, client)
	if profile.ID != session.UserID || profile.BalanceSeconds != 0 {
		t.Fatalf("new account must keep zero balance, got %+v", profile)
	}

	before := mailCount(t, email)
	requestCode(t, client, email)
	second := verifyCode(t, client, email, waitForCode(t, email, before))
	if second.UserID != session.UserID {
		t.Fatalf("repeat login changed user id: %s -> %s", session.UserID, second.UserID)
	}

	patchProfile(t, client)
	updated := getMe(t, client)
	if updated.NeedsOnboarding {
		t.Fatal("completed profile must clear needs_onboarding")
	}

	logout(t, client)
	replay := newAPIClient(t)
	replay.cookie = client.cookie
	if status := getMeStatus(t, replay); status != http.StatusUnauthorized {
		t.Fatalf("logout must revoke session, status %d", status)
	}
}

func TestAuth_LogoutKeepsOtherSessions(t *testing.T) {
	email := uniqueEmail(t, "sessions")
	first := login(t, email)
	second := login(t, email)

	logout(t, second.client)

	revoked := newAPIClient(t)
	revoked.cookie = second.cookie
	if status := getMeStatus(t, revoked); status != http.StatusUnauthorized {
		t.Fatalf("logged out cookie must fail, status %d", status)
	}

	kept := newAPIClient(t)
	kept.cookie = first.cookie
	if status := getMeStatus(t, kept); status != http.StatusOK {
		t.Fatalf("other session must stay valid, status %d", status)
	}
}

func TestAuth_RateLimitAndCodeRules(t *testing.T) {
	client := newAPIClient(t)
	email := uniqueEmail(t, "limits")

	requestCode(t, client, email)
	first := waitForCode(t, email, 0)
	requestCode(t, client, email)
	second := waitForCode(t, email, 1)
	if first == second {
		requestCode(t, client, email)
		second = waitForCode(t, email, 2)
	}

	if status := verifyStatus(t, client, email, first); status != http.StatusUnauthorized {
		t.Fatalf("replaced code must fail, status %d", status)
	}

	if status := verifyStatus(t, client, email, second); status != http.StatusOK {
		t.Fatalf("current code must still work after one failed replacement attempt, status %d", status)
	}

	attemptsEmail := uniqueEmail(t, "attempts")
	requestCode(t, client, attemptsEmail)
	current := waitForCode(t, attemptsEmail, 0)
	wrong := differentCode(current)

	for range 5 {
		if status := verifyStatus(t, client, attemptsEmail, wrong); status != http.StatusUnauthorized {
			t.Fatalf("wrong code must fail, status %d", status)
		}
	}

	if status := verifyStatus(t, client, attemptsEmail, current); status != http.StatusUnauthorized {
		t.Fatalf("blocked code must fail even when correct, status %d", status)
	}

	limited := uniqueEmail(t, "hourly")
	for i := range 5 {
		requestCode(t, client, limited)
		_ = waitForCode(t, limited, i)
	}

	before := mailCount(t, limited)
	requestCode(t, client, limited)
	time.Sleep(300 * time.Millisecond)
	if mailCount(t, limited) != before {
		t.Fatal("sixth magic-link request must not send another letter")
	}
}

func TestAuth_ExpiredCodeAndSession(t *testing.T) {
	conn := openLocalDB(t)
	defer closeDB(t, conn)

	email := uniqueEmail(t, "expiry")
	client := newAPIClient(t)
	requestCode(t, client, email)
	code := waitForCode(t, email, 0)

	expireLoginCode(t, conn, email)
	if status := verifyStatus(t, client, email, code); status != http.StatusUnauthorized {
		t.Fatalf("expired code must fail, status %d", status)
	}

	requestCode(t, client, email)
	fresh := waitForCode(t, email, 1)
	session := verifyCode(t, client, email, fresh)

	expireSession(t, conn, session.UserID)
	if status := getMeStatus(t, client); status != http.StatusUnauthorized {
		t.Fatalf("expired session must fail, status %d", status)
	}
}

func TestAuth_SessionRefresh(t *testing.T) {
	conn := openLocalDB(t)
	defer closeDB(t, conn)

	loggedIn := login(t, uniqueEmail(t, "refresh"))
	ageSession(t, conn, loggedIn.userID)
	beforeSeen, beforeExpires := sessionTimes(t, conn, loggedIn.userID)

	response := loggedIn.client.do(t, http.MethodGet, "/v1/me", nil)
	defer closeBody(t, response)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/me status %d", response.StatusCode)
	}

	if cookie := sessionCookie(response); cookie == nil || cookie.Value == "" {
		t.Fatal("due session refresh must rewrite the cookie")
	}

	afterSeen, afterExpires := sessionTimes(t, conn, loggedIn.userID)
	if !afterSeen.After(beforeSeen) || !afterExpires.After(beforeExpires) {
		t.Fatal("session refresh must update last_seen_at and expires_at in postgres")
	}

	if response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("profile response must set Cache-Control: no-store")
	}
}

func TestAuth_InvalidPatchDoesNotRefresh(t *testing.T) {
	conn := openLocalDB(t)
	defer closeDB(t, conn)

	loggedIn := login(t, uniqueEmail(t, "patch-refresh"))
	ageSession(t, conn, loggedIn.userID)
	before := sessionLastSeen(t, conn, loggedIn.userID)

	response := loggedIn.client.do(t, http.MethodPatch, "/v1/me", map[string]string{"timezone": "Local"})
	defer closeBody(t, response)

	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid patch status %d", response.StatusCode)
	}

	if sessionCookie(response) != nil {
		t.Fatal("invalid patch must not refresh the session cookie")
	}

	after := sessionLastSeen(t, conn, loggedIn.userID)
	if !after.Equal(before) {
		t.Fatalf("invalid patch changed last_seen_at: %s -> %s", before, after)
	}
}

func TestAuth_ConcurrentVerifyAndDelete(t *testing.T) {
	email := uniqueEmail(t, "race")
	client := newAPIClient(t)
	requestCode(t, client, email)
	code := waitForCode(t, email, 0)

	results := make(chan int, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()

			worker := newAPIClient(t)
			results <- verifyStatusNoFail(t, worker, email, code)
		}()
	}
	wg.Wait()
	close(results)

	var okCount, unauthorized int
	for status := range results {
		switch status {
		case http.StatusOK:
			okCount++
		case http.StatusUnauthorized:
			unauthorized++
		default:
			t.Fatalf("concurrent verify status %d", status)
		}
	}

	if okCount != 1 || unauthorized != 1 {
		t.Fatalf("concurrent verify = %d OK and %d unauthorized, want 1 and 1", okCount, unauthorized)
	}

	owner := login(t, email)
	otherEmail := uniqueEmail(t, "other")
	other := login(t, otherEmail)

	firstCookie := owner.cookie
	second := login(t, email)

	before := mailCount(t, email)
	requestCode(t, owner.client, email)
	unused := waitForCode(t, email, before)

	deleteMe(t, owner.client)

	replayFirst := newAPIClient(t)
	replayFirst.cookie = firstCookie
	if status := getMeStatus(t, replayFirst); status != http.StatusUnauthorized {
		t.Fatalf("first cookie must fail after delete, status %d", status)
	}

	replaySecond := newAPIClient(t)
	replaySecond.cookie = second.cookie
	if status := getMeStatus(t, replaySecond); status != http.StatusUnauthorized {
		t.Fatalf("second cookie must fail after delete, status %d", status)
	}

	if status := verifyStatus(t, newAPIClient(t), email, unused); status != http.StatusUnauthorized {
		t.Fatalf("unused code must fail after delete, status %d", status)
	}

	conn := openLocalDB(t)
	defer closeDB(t, conn)
	assertAccountGone(t, conn, owner.userID, email)

	stillThere := getMe(t, other.client)
	if stillThere.ID != other.userID {
		t.Fatal("deleting one account must not affect another")
	}
}

func TestAuth_ConcurrentMagicLinkLimit(t *testing.T) {
	email := uniqueEmail(t, "mail-race")
	results := make(chan int, 6)
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()

			results <- requestCodeStatus(t, newAPIClient(t), email)
		}()
	}
	wg.Wait()
	close(results)

	for status := range results {
		if status != http.StatusAccepted {
			t.Fatalf("concurrent magic-link status %d", status)
		}
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && mailCount(t, email) < 5 {
		time.Sleep(100 * time.Millisecond)
	}

	if count := mailCount(t, email); count != 5 {
		t.Fatalf("concurrent magic-link sent %d letters, want 5", count)
	}
}

func TestAuth_OriginAndJSONGuards(t *testing.T) {
	client := newAPIClient(t)
	email := uniqueEmail(t, "origin")

	foreign := client.doWithHeaders(t, http.MethodPost, "/v1/auth/magic-link", map[string]string{"email": email}, map[string]string{
		"Origin": "http://evil.example",
	})
	defer closeBody(t, foreign)
	if foreign.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin status %d", foreign.StatusCode)
	}

	nullOrigin := client.doWithHeaders(t, http.MethodPost, "/v1/auth/magic-link", map[string]string{"email": email}, map[string]string{
		"Origin": "null",
	})
	defer closeBody(t, nullOrigin)
	if nullOrigin.StatusCode != http.StatusForbidden {
		t.Fatalf("null origin status %d", nullOrigin.StatusCode)
	}

	extra := client.doRaw(t, http.MethodPost, "/v1/auth/magic-link", []byte(`{"email":"`+email+`"}{"email":"`+email+`"}`))
	defer closeBody(t, extra)
	if extra.StatusCode != http.StatusBadRequest {
		t.Fatalf("second JSON value status %d", extra.StatusCode)
	}
}

func TestAuth_AdvisoryLockTimeout(t *testing.T) {
	conn := openLocalDB(t)
	defer closeDB(t, conn)

	email := uniqueEmail(t, "lock")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	tx, err := conn.Begin(ctx)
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

	started := time.Now()
	status := requestCodeStatus(t, newAPIClient(t), email)
	elapsed := time.Since(started)
	if status != http.StatusInternalServerError {
		t.Fatalf("locked magic-link status %d, want 500", status)
	}

	if elapsed > 8*time.Second {
		t.Fatalf("locked magic-link waited %s, want request timeout", elapsed)
	}

	var codes int
	check := openLocalDB(t)
	defer closeDB(t, check)
	if err := check.QueryRow(ctx, `SELECT count(*) FROM login_codes WHERE email = $1`, email).Scan(&codes); err != nil {
		t.Fatal(err)
	}
	if codes != 0 {
		t.Fatal("timed out magic-link must not persist a login code")
	}
	if mailCount(t, email) != 0 {
		t.Fatal("timed out magic-link must not send mail")
	}

	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	requestCode(t, newAPIClient(t), email)
	_ = waitForCode(t, email, 0)
}

func TestMigrations_UsersUpDown(t *testing.T) {
	requireLocalDatabaseURL(t)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	adminURL := os.Getenv("DATABASE_URL")
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close(ctx) }()

	dbName := fmt.Sprintf("auth_migrate_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dropCancel()
		_, _ = admin.Exec(dropCtx, "DROP DATABASE IF EXISTS "+pgx.Identifier{dbName}.Sanitize()+" WITH (FORCE)")
	}()

	target := replaceDBName(t, adminURL, dbName)
	runGoose(t, target, "up")

	conn, err := pgx.Connect(ctx, target)
	if err != nil {
		t.Fatal(err)
	}

	var users int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_name = 'users'`).Scan(&users); err != nil {
		_ = conn.Close(ctx)
		t.Fatal(err)
	}

	_ = conn.Close(ctx)

	if users != 1 {
		t.Fatal("up migration must create users")
	}

	runGoose(t, target, "down")
	runGoose(t, target, "up")
}

type apiClient struct {
	base   string
	http   *http.Client
	cookie string
}

type loginResult struct {
	client *apiClient
	cookie string
	userID string
}

type verifyResponse struct {
	UserID          string
	NeedsOnboarding bool
	Cookie          *http.Cookie
}

type profileResponse struct {
	ID              string `json:"id"`
	BalanceSeconds  int    `json:"balance_seconds"`
	NeedsOnboarding bool   `json:"needs_onboarding"`
}

func newAPIClient(t *testing.T) *apiClient {
	t.Helper()

	base := os.Getenv("CORE_URL")
	if base == "" {
		base = "http://core:8080"
	}

	return &apiClient{base: base, http: &http.Client{Timeout: 10 * time.Second}}
}

func uniqueEmail(t *testing.T, prefix string) string {
	t.Helper()

	databaseURL := requireLocalDatabaseURL(t)
	email := fmt.Sprintf("%s-%d@example.com", prefix, time.Now().UnixNano())
	t.Cleanup(func() { cleanupEmail(t, databaseURL, email) })

	return email
}

func cleanupEmail(t *testing.T, databaseURL, email string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Errorf("cleanup connect: %v", err)

		return
	}
	defer func() { _ = conn.Close(ctx) }()

	if _, err := conn.Exec(ctx, `DELETE FROM login_codes WHERE email = $1`, email); err != nil {
		t.Errorf("cleanup login codes: %v", err)
	}

	if _, err := conn.Exec(ctx, `DELETE FROM users WHERE email = $1`, email); err != nil {
		t.Errorf("cleanup user: %v", err)
	}
}

func login(t *testing.T, email string) loginResult {
	t.Helper()

	client := newAPIClient(t)
	before := mailCount(t, email)
	requestCode(t, client, email)
	session := verifyCode(t, client, email, waitForCode(t, email, before))

	return loginResult{client: client, cookie: client.cookie, userID: session.UserID}
}

func requestCode(t *testing.T, client *apiClient, email string) {
	t.Helper()

	if status := requestCodeStatus(t, client, email); status != http.StatusAccepted {
		t.Fatalf("magic-link status %d", status)
	}
}

func requestCodeStatus(t *testing.T, client *apiClient, email string) int {
	t.Helper()

	response, err := client.doErr(t, http.MethodPost, "/v1/auth/magic-link", map[string]string{"email": email}, nil)
	if err != nil {
		return 0
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, response.Body)

	return response.StatusCode
}

func verifyCode(t *testing.T, client *apiClient, email, code string) verifyResponse {
	t.Helper()

	response := client.do(t, http.MethodPost, "/v1/auth/verify", map[string]string{"email": email, "code": code})
	defer closeBody(t, response)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("verify status %d", response.StatusCode)
	}

	cookie := sessionCookie(response)
	client.captureCookie(response)

	var payload struct {
		User struct {
			ID              string `json:"id"`
			NeedsOnboarding bool   `json:"needs_onboarding"`
		} `json:"user"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}

	return verifyResponse{UserID: payload.User.ID, NeedsOnboarding: payload.User.NeedsOnboarding, Cookie: cookie}
}

func verifyStatus(t *testing.T, client *apiClient, email, code string) int {
	t.Helper()

	status := verifyStatusNoFail(t, client, email, code)
	if status == 0 {
		t.Fatal("verify request failed")
	}

	return status
}

func verifyStatusNoFail(t *testing.T, client *apiClient, email, code string) int {
	t.Helper()

	response, err := client.doErr(t, http.MethodPost, "/v1/auth/verify", map[string]string{"email": email, "code": code}, nil)
	if err != nil {
		return 0
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, response.Body)
	client.captureCookie(response)

	return response.StatusCode
}

func getMe(t *testing.T, client *apiClient) profileResponse {
	t.Helper()

	response := client.do(t, http.MethodGet, "/v1/me", nil)
	defer closeBody(t, response)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/me status %d", response.StatusCode)
	}

	var profile profileResponse
	if err := json.NewDecoder(response.Body).Decode(&profile); err != nil {
		t.Fatal(err)
	}

	return profile
}

func getMeStatus(t *testing.T, client *apiClient) int {
	t.Helper()

	response := client.do(t, http.MethodGet, "/v1/me", nil)
	defer closeBody(t, response)

	return response.StatusCode
}

func patchProfile(t *testing.T, client *apiClient) {
	t.Helper()

	response := client.do(t, http.MethodPatch, "/v1/me", map[string]string{
		"timezone":        "Europe/Moscow",
		"native_language": "ru",
		"learning_goal":   "it",
		"target_level":    "B1",
	})
	defer closeBody(t, response)

	if response.StatusCode != http.StatusOK {
		t.Fatalf("PATCH /v1/me status %d", response.StatusCode)
	}
}

func logout(t *testing.T, client *apiClient) {
	t.Helper()

	response := client.do(t, http.MethodPost, "/v1/auth/logout", map[string]string{})
	defer closeBody(t, response)

	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status %d", response.StatusCode)
	}
}

func deleteMe(t *testing.T, client *apiClient) {
	t.Helper()

	response := client.do(t, http.MethodDelete, "/v1/me", nil)
	defer closeBody(t, response)

	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /v1/me status %d", response.StatusCode)
	}
}

func (client *apiClient) do(t *testing.T, method, path string, body any) *http.Response {
	t.Helper()

	response, err := client.doErr(t, method, path, body, nil)
	if err != nil {
		t.Fatal(err)
	}

	return response
}

func (client *apiClient) doWithHeaders(t *testing.T, method, path string, body any, headers map[string]string) *http.Response {
	t.Helper()

	response, err := client.doErr(t, method, path, body, headers)
	if err != nil {
		t.Fatal(err)
	}

	return response
}

func (client *apiClient) doRaw(t *testing.T, method, path string, payload []byte) *http.Response {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method, client.base+path, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}

	request.Header.Set("Content-Type", "application/json")
	response, err := client.http.Do(request)
	if err != nil {
		t.Fatal(err)
	}

	return response
}

func (client *apiClient) doErr(t *testing.T, method, path string, body any, headers map[string]string) (*http.Response, error) {
	t.Helper()

	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}

		reader = bytes.NewReader(payload)
	}

	request, err := http.NewRequestWithContext(t.Context(), method, client.base+path, reader)
	if err != nil {
		return nil, err
	}

	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	if client.cookie != "" {
		request.Header.Set("Cookie", "session="+client.cookie)
	}

	for key, value := range headers {
		request.Header.Set(key, value)
	}

	return client.http.Do(request)
}

func (client *apiClient) captureCookie(response *http.Response) {
	if cookie := sessionCookie(response); cookie != nil && cookie.Value != "" {
		client.cookie = cookie.Value
	}
}

func sessionCookie(response *http.Response) *http.Cookie {
	for _, cookie := range response.Cookies() {
		if cookie.Name == "session" {
			return cookie
		}
	}

	return nil
}

func assertSessionCookie(t *testing.T, cookie *http.Cookie) {
	t.Helper()

	if cookie == nil {
		t.Fatal("verify must set session cookie")
	}

	if !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode || cookie.Secure {
		t.Fatalf(
			"unexpected session cookie attributes: httpOnly=%t path=%q sameSite=%v secure=%t",
			cookie.HttpOnly,
			cookie.Path,
			cookie.SameSite,
			cookie.Secure,
		)
	}
}

func waitForCode(t *testing.T, email string, previousCount int) string {
	t.Helper()

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if mailCount(t, email) > previousCount {
			if code := latestCode(t, email); code != "" {
				return code
			}
		}

		time.Sleep(200 * time.Millisecond)
	}

	t.Fatalf("login code for %s did not arrive", email)

	return ""
}

func latestCode(t *testing.T, email string) string {
	t.Helper()

	message := latestMessage(t, email)
	if message == "" {
		return ""
	}

	match := loginCodePattern.FindStringSubmatch(message)
	if len(match) < 2 {
		return ""
	}

	return match[1]
}

func differentCode(code string) string {
	if code == "000000" {
		return "000001"
	}

	return "000000"
}

func mailCount(t *testing.T, email string) int {
	t.Helper()

	return len(listMessages(t, email))
}

func latestMessage(t *testing.T, email string) string {
	t.Helper()

	ids := listMessages(t, email)
	if len(ids) == 0 {
		return ""
	}

	base := mailpitURL()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/api/v1/message/"+ids[0], nil)
	if err != nil {
		t.Fatal(err)
	}

	response, err := mailHTTPClient().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer closeBody(t, response)

	var payload struct {
		Text string `json:"Text"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}

	return payload.Text
}

func listMessages(t *testing.T, email string) []string {
	t.Helper()

	query := url.QueryEscape("to:" + email)
	request, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		mailpitURL()+"/api/v1/search?query="+query,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	response, err := mailHTTPClient().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer closeBody(t, response)

	var payload struct {
		Messages []struct {
			ID string `json:"ID"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}

	ids := make([]string, 0, len(payload.Messages))
	for _, message := range payload.Messages {
		ids = append(ids, message.ID)
	}

	return ids
}

func mailHTTPClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second}
}

func mailpitURL() string {
	if value := os.Getenv("MAILPIT_URL"); value != "" {
		return value
	}

	return "http://mailpit:8025"
}

func openLocalDB(t *testing.T) *pgx.Conn {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, requireLocalDatabaseURL(t))
	if err != nil {
		t.Fatal(err)
	}

	return conn
}

func closeDB(t *testing.T, conn *pgx.Conn) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := conn.Close(ctx); err != nil {
		t.Fatal(err)
	}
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

func expireLoginCode(t *testing.T, conn *pgx.Conn, email string) {
	t.Helper()

	_, err := conn.Exec(t.Context(), `
		UPDATE login_codes
		SET created_at = now() - interval '11 minutes',
		    expires_at = now() - interval '1 minute'
		WHERE email = $1`, email)
	if err != nil {
		t.Fatal(err)
	}
}

func expireSession(t *testing.T, conn *pgx.Conn, userID string) {
	t.Helper()

	_, err := conn.Exec(t.Context(), `
		UPDATE browser_sessions
		SET created_at = now() - interval '31 days',
		    expires_at = now() - interval '1 minute'
		WHERE user_id = $1`, userID)
	if err != nil {
		t.Fatal(err)
	}
}

func ageSession(t *testing.T, conn *pgx.Conn, userID string) {
	t.Helper()

	_, err := conn.Exec(t.Context(), `
		UPDATE browser_sessions
		SET last_seen_at = now() - interval '25 hours'
		WHERE user_id = $1`, userID)
	if err != nil {
		t.Fatal(err)
	}
}

func sessionLastSeen(t *testing.T, conn *pgx.Conn, userID string) time.Time {
	t.Helper()

	lastSeen, _ := sessionTimes(t, conn, userID)

	return lastSeen
}

func sessionTimes(t *testing.T, conn *pgx.Conn, userID string) (time.Time, time.Time) {
	t.Helper()

	var lastSeen, expiresAt time.Time
	if err := conn.QueryRow(
		t.Context(),
		`SELECT last_seen_at, expires_at FROM browser_sessions WHERE user_id = $1`,
		userID,
	).Scan(&lastSeen, &expiresAt); err != nil {
		t.Fatal(err)
	}

	return lastSeen, expiresAt
}

func assertAccountGone(t *testing.T, conn *pgx.Conn, userID, email string) {
	t.Helper()

	var users, codes, sessions int
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM users WHERE id = $1`, userID).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM login_codes WHERE email = $1`, email).Scan(&codes); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(t.Context(), `SELECT count(*) FROM browser_sessions WHERE user_id = $1`, userID).Scan(&sessions); err != nil {
		t.Fatal(err)
	}

	if users != 0 || codes != 0 || sessions != 0 {
		t.Fatalf("deleted account leftovers: users=%d codes=%d sessions=%d", users, codes, sessions)
	}
}

func replaceDBName(t *testing.T, raw, name string) string {
	t.Helper()

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}

	parsed.Path = "/" + name

	return parsed.String()
}

func runGoose(t *testing.T, databaseURL, command string) {
	t.Helper()

	if command != "up" && command != "down" {
		t.Fatalf("unsupported goose command %q", command)
	}

	cmd := exec.CommandContext(t.Context(), "goose", "-dir", "../../migrations", "postgres", databaseURL, command) //nolint:gosec // Arguments are test-controlled constants and a generated local database URL.
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("goose %s: %v\n%s", command, err, output)
	}
}

func closeBody(t *testing.T, response *http.Response) {
	t.Helper()

	_, _ = io.Copy(io.Discard, response.Body)
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
}
