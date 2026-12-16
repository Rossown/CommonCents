package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-chi/chi/v5"
	jose "github.com/go-jose/go-jose/v4"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
)

func TestLocalAuthIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	base, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	schema := "auth_test_" + strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(token()[:16], "-", "a"), "_", "b"))
	if _, err = base.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer base.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migration := func(name string) {
		b, err := os.ReadFile("../../migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(ctx, strings.Split(string(b), "-- +goose Down")[0]); err != nil {
			t.Fatal(err)
		}
	}
	migration("00001_sessions.sql")
	legacy := token()
	if _, err = db.Exec(ctx, "INSERT INTO sessions VALUES($1,'google-sub','old@example.com',now()+interval '1 day')", hash(legacy)); err != nil {
		t.Fatal(err)
	}
	migration("00002_local_auth.sql")
	t.Setenv("COOKIE_SECURE", "false")
	t.Setenv("SETUP_TOKEN", strings.Repeat("s", 32))
	for _, k := range []string{"OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_REDIRECT_URL", "OIDC_ALLOWED_EMAILS"} {
		t.Setenv(k, "")
	}
	a, err := New(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	a.Register(r)
	call := func(method, path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/auth/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CommonCents-CSRF", "1")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	call("GET", "me", "", &http.Cookie{Name: "cc_session", Value: legacy}, 401)
	var count int
	if err = db.QueryRow(ctx, "SELECT count(*) FROM sessions WHERE user_id IS NULL").Scan(&count); err != nil || count != 1 {
		t.Fatal("legacy row not preserved")
	}
	status := call("GET", "status", "", nil, 200)
	if !strings.Contains(status.Body.String(), `"setupRequired":true`) {
		t.Fatal(status.Body.String())
	}
	call("POST", "setup", `{"username":"nate","email":"nate@example.com","password":"a secure password","token":"wrong"}`, nil, 403)
	setupBody := `{"username":"nate","email":"nate@example.com","password":"a secure password","token":"` + strings.Repeat("s", 32) + `"}`
	admin := call("POST", "setup", setupBody, nil, 201).Result().Cookies()[0]
	call("POST", "setup", setupBody, nil, 409)
	// Direct API calls enforce authorization, independent of UI.
	call("POST", "users", `{}`, nil, 401)
	memberBody := `{"username":"kayla","email":"kayla@example.com","password":"another secure password","role":"member"}`
	call("POST", "users", memberBody, admin, 201)
	call("POST", "users", memberBody, admin, 409)
	call("GET", "users", "", admin, 200)
	call("POST", "login", `{"identifier":"kayla@example.com","password":"wrong"}`, nil, 401)
	member := call("POST", "login", `{"identifier":"KAYLA@example.com","password":"another secure password"}`, nil, 200).Result().Cookies()[0]
	var u User
	if err = json.Unmarshal(call("GET", "me", "", member, 200).Body.Bytes(), &u); err != nil || u.Username != "kayla" || u.Role != "member" {
		t.Fatal("incorrect session identity")
	}
	call("GET", "users", "", member, 403)
	call("POST", "users", memberBody, member, 403)
	call("POST", "oidc/start", `{"link":true}`, member, 503)
	changed := call("POST", "password", `{"currentPassword":"another secure password","password":"changed secure password"}`, member, 204).Result().Cookies()[0]
	call("GET", "me", "", member, 401)
	call("GET", "me", "", changed, 200)
	if err = ResetPassword(ctx, db, "kayla", "offline reset password"); err != nil {
		t.Fatal(err)
	}
	call("GET", "me", "", changed, 401)
	call("POST", "login", `{"identifier":"kayla","password":"changed secure password"}`, nil, 401)
	reset := call("POST", "login", `{"identifier":"kayla","password":"offline reset password"}`, nil, 200).Result().Cookies()[0]
	call("POST", "logout", `{}`, reset, 204)
	call("GET", "me", "", reset, 401)
	if _, err = db.Exec(ctx, "UPDATE sessions SET expires_at=now() WHERE token_hash=$1", hash(admin.Value)); err != nil {
		t.Fatal(err)
	}
	call("GET", "me", "", admin, 401)

	// Exercise the actual OIDC handler and cryptographic verification with a
	// local mock OAuth endpoint. No Google account or network dependency.
	a.limits = limiter{}
	freshAdmin := call("POST", "login", `{"identifier":"nate","password":"a secure password"}`, nil, 200).Result().Cookies()[0]
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.verifier = oidc.NewVerifier(googleIssuer, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}, &oidc.Config{ClientID: "test-client"})
	a.allowedEmails = map[string]bool{"nate@example.com": true}
	// Send each nonce and expected PKCE challenge through the mock authorization
	// code. The token endpoint computes the challenge from the received verifier.
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		parts := strings.Split(r.Form.Get("code"), ".")
		if len(parts) != 2 || oauth2.S256ChallengeFromVerifier(r.Form.Get("code_verifier")) != parts[1] {
			http.Error(w, "invalid PKCE", 400)
			return
		}
		claims, _ := json.Marshal(map[string]any{
			"iss": googleIssuer, "sub": "mock-google-sub", "aud": "test-client",
			"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
			"nonce": parts[0], "email": "nate@example.com", "email_verified": true,
		})
		signed, err := signer.Sign(claims)
		if err != nil {
			http.Error(w, "signing failed", 500)
			return
		}
		raw, err := signed.CompactSerialize()
		if err != nil {
			http.Error(w, "serialization failed", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "mock", "token_type": "Bearer", "id_token": raw})
	}))
	defer provider.Close()
	a.config = oauth2.Config{ClientID: "test-client", ClientSecret: "test-secret", RedirectURL: "http://localhost/api/auth/callback", Endpoint: oauth2.Endpoint{AuthURL: provider.URL + "/authorize", TokenURL: provider.URL, AuthStyle: oauth2.AuthStyleInHeader}}
	call("POST", "oidc/start", `{"link":true}`, nil, 401)
	flow := func(link bool, session *http.Cookie) (*http.Request, *http.Cookie) {
		t.Helper()
		body, _ := json.Marshal(map[string]bool{"link": link})
		start := call("POST", "oidc/start", string(body), session, 200)
		var v map[string]string
		if err := json.Unmarshal(start.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		parsed, err := url.Parse(v["url"])
		if err != nil {
			t.Fatal(err)
		}
		q := parsed.Query()
		params := url.Values{"state": {q.Get("state")}, "code": {q.Get("nonce") + "." + q.Get("code_challenge")}}
		req := httptest.NewRequest("GET", "/api/auth/callback?"+params.Encode(), nil)
		cookie := start.Result().Cookies()[0]
		req.AddCookie(cookie)
		if session != nil {
			req.AddCookie(session)
		}
		return req, cookie
	}
	callback := func(req *http.Request, want string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != 303 || w.Header().Get("Location") != want {
			t.Fatalf("OIDC callback status=%d location=%q want %q: %s", w.Code, w.Header().Get("Location"), want, w.Body.String())
		}
		return w
	}
	req, _ := flow(false, nil)
	callback(req, "/?authError=google") // Email matching alone cannot sign in.
	req, _ = flow(true, freshAdmin)
	callback(req, "/")
	callback(req, "/?authError=google") // One-time state cannot be replayed.
	if err = json.Unmarshal(call("GET", "me", "", freshAdmin, 200).Body.Bytes(), &u); err != nil || !u.GoogleLinked {
		t.Fatal("Google identity not linked")
	}
	req, _ = flow(false, nil)
	w := callback(req, "/")
	var googleSession *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "cc_session" {
			googleSession = c
		}
	}
	if googleSession == nil {
		t.Fatal("no Google session")
	}
	if err = json.Unmarshal(call("GET", "me", "", googleSession, 200).Body.Bytes(), &u); err != nil || u.Username != "nate" || u.Role != "admin" {
		t.Fatal("Google did not resolve to existing identity")
	}
}
