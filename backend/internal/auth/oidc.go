package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const googleIssuer = "https://accounts.google.com"

func (a *Auth) configureOIDC(ctx context.Context) error {
	id, secret, redirect := os.Getenv("OIDC_CLIENT_ID"), os.Getenv("OIDC_CLIENT_SECRET"), os.Getenv("OIDC_REDIRECT_URL")
	if id == "" && secret == "" && redirect == "" {
		return nil
	}
	if id == "" || secret == "" || redirect == "" {
		return errors.New("incomplete OIDC configuration")
	}
	u, err := url.Parse(redirect)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "/api/auth/callback" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && (a.secure || u.Scheme != "http" || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1"))) {
		return errors.New("invalid OIDC callback URL; use HTTPS or local HTTP for development")
	}
	// Google's documented static endpoints avoid network discovery at startup.
	// Local authentication stays usable even if Google is unreachable.
	a.config = oauth2.Config{ClientID: id, ClientSecret: secret, RedirectURL: redirect, Endpoint: oauth2.Endpoint{
		AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL: "https://oauth2.googleapis.com/token",
	}, Scopes: []string{oidc.ScopeOpenID, "email", "profile"}}
	a.verifier = oidc.NewVerifier(googleIssuer, oidc.NewRemoteKeySet(ctx, "https://www.googleapis.com/oauth2/v3/certs"), &oidc.Config{ClientID: id})
	a.allowedEmails = make(map[string]bool)
	for _, e := range strings.Split(os.Getenv("OIDC_ALLOWED_EMAILS"), ",") {
		if e = normalize(e); e != "" {
			a.allowedEmails[e] = true
		}
	}
	return nil
}
func (a *Auth) startOIDC(w http.ResponseWriter, r *http.Request) {
	if a.verifier == nil {
		failure(w, 503, "Google sign-in is not configured")
		return
	}
	var request struct {
		Link bool `json:"link"`
	}
	if !decode(w, r, &request) {
		return
	}
	if !a.throttle(w, r, "oidc") {
		return
	}
	defer a.release()
	var linkHash []byte
	if request.Link {
		if _, ok := a.requireUser(w, r); !ok {
			return
		}
		linkHash = hash(a.cookieValue(r, "cc_session"))
	}
	state, nonce, verifier := token(), token(), token()
	ctx := r.Context()
	if _, err := a.db.Exec(ctx, "DELETE FROM oidc_flows WHERE expires_at<=now()"); err != nil {
		failure(w, 503, "Google sign-in unavailable")
		return
	}
	if _, err := a.db.Exec(ctx, "INSERT INTO oidc_flows(state_hash,nonce,verifier,link_session_hash,expires_at) VALUES($1,$2,$3,$4,$5)", hash(state), nonce, verifier, linkHash, time.Now().Add(10*time.Minute)); err != nil {
		failure(w, 503, "Google sign-in unavailable")
		return
	}
	a.cookie(w, "cc_oidc", state, 600)
	jsonResponse(w, 200, map[string]string{"url": a.config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("prompt", "select_account"))})
}
func oidcFailure(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/?authError=google", 303)
}
func (a *Auth) callback(w http.ResponseWriter, r *http.Request) {
	if a.verifier == nil {
		oidcFailure(w, r)
		return
	}
	state := a.cookieValue(r, "cc_oidc")
	a.cookie(w, "cc_oidc", "", -1)
	if state == "" || subtle.ConstantTimeCompare(hash(state), hash(r.URL.Query().Get("state"))) != 1 {
		oidcFailure(w, r)
		return
	}
	ctx := r.Context()
	var nonce, verifier string
	var linkHash []byte
	// Consume this flow atomically so the callback cannot be replayed.
	err := a.db.QueryRow(ctx, "DELETE FROM oidc_flows WHERE state_hash=$1 AND expires_at>now() RETURNING nonce,verifier,link_session_hash", hash(state)).Scan(&nonce, &verifier, &linkHash)
	if err != nil {
		oidcFailure(w, r)
		return
	}
	if len(linkHash) > 0 && subtle.ConstantTimeCompare(linkHash, hash(a.cookieValue(r, "cc_session"))) != 1 {
		oidcFailure(w, r)
		return
	}
	t, err := a.config.Exchange(ctx, r.URL.Query().Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		oidcFailure(w, r)
		return
	}
	raw, ok := t.Extra("id_token").(string)
	if !ok {
		oidcFailure(w, r)
		return
	}
	id, err := a.verifier.Verify(ctx, raw)
	if err != nil || id.Nonce != nonce || id.Subject == "" {
		oidcFailure(w, r)
		return
	}
	var claims struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
	}
	if id.Claims(&claims) != nil || !claims.Verified || !a.allowedEmails[normalize(claims.Email)] {
		oidcFailure(w, r)
		return
	}
	tx, err := a.db.Begin(ctx)
	if err != nil {
		oidcFailure(w, r)
		return
	}
	defer tx.Rollback(ctx)
	if len(linkHash) > 0 {
		// Linking is explicit, bound to the same live local session, and requires
		// the verified Google address to match the account's configured email.
		var userID int64
		err = tx.QueryRow(ctx, "SELECT u.id FROM sessions s JOIN users u ON s.user_id=u.id WHERE s.token_hash=$1 AND s.expires_at>now() AND u.email=$2 FOR SHARE OF u,s", linkHash, normalize(claims.Email)).Scan(&userID)
		if err != nil {
			oidcFailure(w, r)
			return
		}
		_, err = tx.Exec(ctx, "INSERT INTO oidc_identities(issuer,subject,user_id) VALUES($1,$2,$3) ON CONFLICT (issuer,subject) DO NOTHING", googleIssuer, id.Subject, userID)
		if err != nil {
			oidcFailure(w, r)
			return
		}
		var linkedID int64
		if err = tx.QueryRow(ctx, "SELECT user_id FROM oidc_identities WHERE issuer=$1 AND subject=$2", googleIssuer, id.Subject).Scan(&linkedID); err != nil || linkedID != userID || tx.Commit(ctx) != nil {
			oidcFailure(w, r)
			return
		}
		http.Redirect(w, r, "/", 303)
		return
	}
	// Neither an email match nor an allowlist entry grants a new account.
	u, err := scanUser(tx.QueryRow(ctx, "SELECT "+userColumns+" FROM oidc_identities i JOIN users u ON i.user_id=u.id WHERE i.issuer=$1 AND i.subject=$2 AND u.email=$3 FOR SHARE OF u", googleIssuer, id.Subject, normalize(claims.Email)))
	if err != nil {
		oidcFailure(w, r)
		return
	}
	session, err := newSession(ctx, tx, u, a.cookieValue(r, "cc_session"))
	if err != nil || tx.Commit(ctx) != nil {
		oidcFailure(w, r)
		return
	}
	a.cookie(w, "cc_session", session, int(sessionTTL.Seconds()))
	http.Redirect(w, r, "/", 303)
}
