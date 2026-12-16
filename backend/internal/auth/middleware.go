package auth

import (
	"context"
	"net/http"
)

type sessionKey struct{}

// RequireSession resolves the opaque session using the existing database-backed
// authentication flow. Financial APIs must additionally check household membership.
func (a *Auth) RequireSession(next http.Handler) http.Handler {
	return noStore(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, ok := a.requireUser(w, r); ok {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, user)))
		}
	}))
}
func SessionUser(ctx context.Context) User           { u, _ := ctx.Value(sessionKey{}).(User); return u }
func ProtectMutation(next http.Handler) http.Handler { return csrf(next) }
