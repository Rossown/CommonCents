package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
)

const sessionTTL = 24 * time.Hour
const setupLock int64 = 634212070

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{2,31}$`)

type Auth struct {
	db            *pgxpool.Pool
	config        oauth2.Config
	verifier      *oidc.IDTokenVerifier
	allowedEmails map[string]bool
	secure        bool
	setupToken    string
	dummyHash     string
	limits        limiter
	workers       chan struct{}
}
type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	GoogleLinked bool   `json:"googleLinked"`
}
type credentials struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Token    string `json:"token"`
	Role     string `json:"role"`
}

func New(ctx context.Context, db *pgxpool.Pool) (*Auth, error) {
	a := &Auth{db: db, secure: os.Getenv("COOKIE_SECURE") != "false", workers: make(chan struct{}, 2)}
	var exists bool
	if err := db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users)").Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		a.setupToken = os.Getenv("SETUP_TOKEN")
		if a.setupToken == "" {
			a.setupToken = token()
			log.Printf("First-run setup token (keep private; valid until first admin or restart): %s", a.setupToken)
		} else if len(a.setupToken) < 32 {
			return nil, errors.New("SETUP_TOKEN must be at least 32 characters (use a random value)")
		}
	}
	var err error
	a.dummyHash, err = hashPassword(token())
	if err != nil {
		return nil, err
	}
	if err = a.configureOIDC(ctx); err != nil {
		return nil, err
	}
	return a, nil
}
func token() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func hash(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }
func (a *Auth) cookieName(name string) string {
	if a.secure {
		return "__Host-" + name
	}
	return name
}
func (a *Auth) cookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(name), Value: value, Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func (a *Auth) cookieValue(r *http.Request, name string) string {
	c, err := r.Cookie(a.cookieName(name))
	if err != nil || len(c.Value) != 43 {
		return ""
	}
	return c.Value
}
func jsonResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, status int, message string) {
	jsonResponse(w, status, map[string]string{"error": message})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		failure(w, 415, "Expected application/json")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		failure(w, 400, "Invalid request")
		return false
	}
	return true
}
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// Custom header is not CORS-safelisted. No cross-origin requests are allowed.
// Fetch Metadata also rejects cross-site browser mutations, including login.
func csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		site := r.Header.Get("Sec-Fetch-Site")
		if r.Header.Get("X-CommonCents-CSRF") != "1" || (site != "" && site != "same-origin" && site != "none") {
			failure(w, 403, "Forbidden")
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (a *Auth) Register(r chi.Router) {
	r.Route("/api/auth", func(r chi.Router) {
		r.Use(noStore)
		r.Get("/status", a.status)
		r.Get("/me", a.me)
		r.Get("/callback", a.callback)
		r.Get("/users", a.listUsers)
		r.Group(func(r chi.Router) {
			r.Use(csrf)
			r.Post("/setup", a.setup)
			r.Post("/login", a.login)
			r.Post("/logout", a.logout)
			r.Post("/users", a.createUser)
			r.Post("/password", a.changePassword)
			r.Post("/oidc/start", a.startOIDC)
		})
	})
}
func (a *Auth) status(w http.ResponseWriter, r *http.Request) {
	var exists bool
	if a.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM users)").Scan(&exists) != nil {
		failure(w, 503, "Database unavailable")
		return
	}
	jsonResponse(w, 200, map[string]bool{"setupRequired": !exists, "googleEnabled": a.verifier != nil})
}
func normalize(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func validCredentials(c *credentials) error {
	c.Username = normalize(c.Username)
	c.Email = normalize(c.Email)
	if !usernamePattern.MatchString(c.Username) {
		return errors.New("username must be 3–32 letters, digits, dots, underscores or hyphens")
	}
	addr, err := mail.ParseAddress(c.Email)
	if err != nil || addr.Address != c.Email || len(c.Email) > 254 || !strings.Contains(c.Email, "@") {
		return errors.New("invalid email address")
	}
	return validatePassword(c.Password)
}
func (a *Auth) throttle(w http.ResponseWriter, r *http.Request, identifier string) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	if !a.limits.allow(time.Now(), peer, identifier) {
		w.Header().Set("Retry-After", "60")
		failure(w, 429, "Too many attempts. Try again in a minute.")
		return false
	}
	select {
	case a.workers <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "1")
		failure(w, 429, "Authentication busy. Try again.")
		return false
	}
}
func (a *Auth) release() { <-a.workers }
func (a *Auth) setup(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !decode(w, r, &c) || !a.throttle(w, r, "setup") {
		return
	}
	defer a.release()
	if a.setupToken == "" || subtle.ConstantTimeCompare(hash(c.Token), hash(a.setupToken)) != 1 {
		failure(w, 403, "Invalid setup token")
		return
	}
	if err := validCredentials(&c); err != nil {
		failure(w, 400, err.Error())
		return
	}
	p, err := hashPassword(c.Password)
	if err != nil {
		failure(w, 500, "Unable to create account")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		failure(w, 503, "Database unavailable")
		return
	}
	defer tx.Rollback(ctx)
	// Serialize first-run requests across all application instances.
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", setupLock); err != nil {
		failure(w, 503, "Database unavailable")
		return
	}
	var exists bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users)").Scan(&exists); err != nil {
		failure(w, 503, "Database unavailable")
		return
	}
	if exists {
		failure(w, 409, "Setup already completed")
		return
	}
	u, err := insertUser(ctx, tx, c, p, "admin")
	if err != nil {
		failure(w, 503, "Unable to create account")
		return
	}
	session, err := newSession(ctx, tx, u, a.cookieValue(r, "cc_session"))
	if err != nil || tx.Commit(ctx) != nil {
		failure(w, 503, "Unable to create session")
		return
	}
	a.cookie(w, "cc_session", session, int(sessionTTL.Seconds()))
	jsonResponse(w, 201, u)
}

type dbQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func insertUser(ctx context.Context, db dbQuery, c credentials, p, role string) (User, error) {
	u := User{Username: c.Username, Email: c.Email, Role: role}
	err := db.QueryRow(ctx, "INSERT INTO users(username,email,password_hash,role) VALUES($1,$2,$3,$4) RETURNING id", u.Username, u.Email, p, role).Scan(&u.ID)
	return u, err
}
func newSession(ctx context.Context, tx pgx.Tx, u User, old string) (string, error) {
	if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1 OR expires_at<=now()", hash(old)); err != nil {
		return "", err
	}
	v := token()
	_, err := tx.Exec(ctx, "INSERT INTO sessions(token_hash,subject,email,expires_at,user_id) VALUES($1,$2,$3,$4,$5)", hash(v), u.Username, u.Email, time.Now().Add(sessionTTL), u.ID)
	return v, err
}

const userColumns = "u.id,u.username,u.email,u.role,EXISTS(SELECT 1 FROM oidc_identities i WHERE i.user_id=u.id AND i.issuer='https://accounts.google.com')"

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.GoogleLinked)
	return u, err
}
func (a *Auth) current(r *http.Request) (User, error) {
	v := a.cookieValue(r, "cc_session")
	if v == "" {
		return User{}, pgx.ErrNoRows
	}
	return scanUser(a.db.QueryRow(r.Context(), "SELECT "+userColumns+" FROM sessions s JOIN users u ON s.user_id=u.id WHERE s.token_hash=$1 AND s.expires_at>now()", hash(v)))
}
func (a *Auth) requireUser(w http.ResponseWriter, r *http.Request) (User, bool) {
	u, err := a.current(r)
	if errors.Is(err, pgx.ErrNoRows) {
		failure(w, 401, "Sign in required")
		return u, false
	}
	if err != nil {
		failure(w, 503, "Database unavailable")
		return u, false
	}
	return u, true
}
func (a *Auth) me(w http.ResponseWriter, r *http.Request) {
	if u, ok := a.requireUser(w, r); ok {
		jsonResponse(w, 200, u)
	}
}
func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if !decode(w, r, &c) {
		return
	}
	identifier := normalize(c.Identifier)
	if len(identifier) > 254 || len(c.Password) > 1024 {
		failure(w, 400, "Invalid credentials")
		return
	}
	if !a.throttle(w, r, identifier) {
		return
	}
	defer a.release()
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		failure(w, 503, "Database unavailable")
		return
	}
	defer tx.Rollback(ctx)
	var u User
	var p string
	err = tx.QueryRow(ctx, "SELECT "+userColumns+",u.password_hash FROM users u WHERE u.username=$1 OR u.email=$1 FOR SHARE OF u", identifier).Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.GoogleLinked, &p)
	missing := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !missing {
		failure(w, 503, "Database unavailable")
		return
	}
	if missing {
		p = a.dummyHash
	}
	if valid := verifyPassword(c.Password, p); !valid || missing {
		failure(w, 401, "Invalid username/email or password")
		return
	}
	v, err := newSession(ctx, tx, u, a.cookieValue(r, "cc_session"))
	if err != nil || tx.Commit(ctx) != nil {
		failure(w, 503, "Session unavailable")
		return
	}
	a.cookie(w, "cc_session", v, int(sessionTTL.Seconds()))
	jsonResponse(w, 200, u)
}
func (a *Auth) logout(w http.ResponseWriter, r *http.Request) {
	if v := a.cookieValue(r, "cc_session"); v != "" {
		if _, err := a.db.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash=$1", hash(v)); err != nil {
			failure(w, 503, "Logout failed")
			return
		}
	}
	a.cookie(w, "cc_session", "", -1)
	w.WriteHeader(204)
}
func (a *Auth) admin(w http.ResponseWriter, r *http.Request) (User, bool) {
	u, ok := a.requireUser(w, r)
	if !ok {
		return u, false
	}
	if u.Role != "admin" {
		failure(w, 403, "Administrator access required")
		return u, false
	}
	return u, true
}
func (a *Auth) listUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.admin(w, r); !ok {
		return
	}
	rows, err := a.db.Query(r.Context(), "SELECT "+userColumns+" FROM users u ORDER BY u.id")
	if err != nil {
		failure(w, 503, "Database unavailable")
		return
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			failure(w, 503, "Database unavailable")
			return
		}
		users = append(users, u)
	}
	if rows.Err() != nil {
		failure(w, 503, "Database unavailable")
		return
	}
	jsonResponse(w, 200, users)
}
func (a *Auth) createUser(w http.ResponseWriter, r *http.Request) {
	admin, ok := a.admin(w, r)
	if !ok {
		return
	}
	var c credentials
	if !decode(w, r, &c) || !a.throttle(w, r, "create:"+admin.Username) {
		return
	}
	defer a.release()
	if err := validCredentials(&c); err != nil {
		failure(w, 400, err.Error())
		return
	}
	if c.Role == "" {
		c.Role = "member"
	}
	if c.Role != "member" && c.Role != "admin" {
		failure(w, 400, "Invalid role")
		return
	}
	p, err := hashPassword(c.Password)
	if err != nil {
		failure(w, 500, "Unable to create account")
		return
	}
	u, err := insertUser(r.Context(), a.db, c, p, c.Role)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		failure(w, 409, "Username or email already exists")
		return
	}
	if err != nil {
		failure(w, 503, "Unable to create account")
		return
	}
	jsonResponse(w, 201, u)
}
func (a *Auth) changePassword(w http.ResponseWriter, r *http.Request) {
	u, ok := a.requireUser(w, r)
	if !ok {
		return
	}
	var c struct {
		CurrentPassword string `json:"currentPassword"`
		Password        string `json:"password"`
	}
	if !decode(w, r, &c) || !a.throttle(w, r, "password:"+u.Username) {
		return
	}
	defer a.release()
	if err := validatePassword(c.Password); err != nil {
		failure(w, 400, err.Error())
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		failure(w, 503, "Database unavailable")
		return
	}
	defer tx.Rollback(ctx)
	var p string
	if err = tx.QueryRow(ctx, "SELECT password_hash FROM users WHERE id=$1 FOR UPDATE", u.ID).Scan(&p); err != nil {
		failure(w, 503, "Database unavailable")
		return
	}
	if !verifyPassword(c.CurrentPassword, p) {
		failure(w, 401, "Current password incorrect")
		return
	}
	p, err = hashPassword(c.Password)
	if err != nil {
		failure(w, 500, "Unable to change password")
		return
	}
	if err = replacePassword(ctx, tx, u.ID, p); err != nil {
		failure(w, 503, "Unable to change password")
		return
	}
	v, err := newSession(ctx, tx, u, "")
	if err != nil || tx.Commit(ctx) != nil {
		failure(w, 503, "Unable to change password")
		return
	}
	a.cookie(w, "cc_session", v, int(sessionTTL.Seconds()))
	w.WriteHeader(204)
}
func replacePassword(ctx context.Context, tx pgx.Tx, id int64, p string) error {
	if _, err := tx.Exec(ctx, "UPDATE users SET password_hash=$1 WHERE id=$2", p, id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1", id)
	return err
}

// ResetPassword is an offline operator action. It preserves identity/role and
// revokes every session, including sessions originally created by Google login.
func ResetPassword(ctx context.Context, db *pgxpool.Pool, identifier, password string) error {
	p, err := hashPassword(password)
	if err != nil {
		return err
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var id int64
	if err = tx.QueryRow(ctx, "SELECT id FROM users WHERE username=$1 OR email=$1 FOR UPDATE", normalize(identifier)).Scan(&id); err != nil {
		return err
	}
	if err = replacePassword(ctx, tx, id, p); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
