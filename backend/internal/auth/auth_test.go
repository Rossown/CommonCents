package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPasswordHash(t *testing.T) {
	password := "a long password with spaces"
	first, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if first == second || !strings.HasPrefix(first, "$argon2id$v=19$") || !verifyPassword(password, first) {
		t.Fatal("invalid password hash")
	}
	for _, wrong := range []string{"wrong", password + " ", strings.Repeat("a", 1025)} {
		if verifyPassword(wrong, first) {
			t.Fatal("accepted wrong password")
		}
	}
	for _, invalid := range []string{"", "$argon2id$v=19$m=999999999,t=2,p=1$abc$def", first + "$"} {
		if verifyPassword(password, invalid) {
			t.Fatal("accepted malformed hash")
		}
	}
	if _, err := hashPassword("short"); err == nil {
		t.Fatal("accepted short password")
	}
}

func TestCSRF(t *testing.T) {
	handler := csrf(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		header, site string
		status       int
	}{
		{"", "", 403}, {"1", "cross-site", 403}, {"1", "same-site", 403}, {"1", "same-origin", 204}, {"1", "", 204},
	} {
		r := httptest.NewRequest("POST", "/api/auth/login", nil)
		r.Header.Set("X-CommonCents-CSRF", tc.header)
		r.Header.Set("Sec-Fetch-Site", tc.site)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("header=%q site=%q status=%d want %d", tc.header, tc.site, w.Code, tc.status)
		}
	}
}

func TestLimiter(t *testing.T) {
	var l limiter
	now := time.Now()
	for i := 0; i < 10; i++ {
		if !l.allow(now, "peer", "nate") {
			t.Fatal("premature throttle")
		}
	}
	if l.allow(now, "other-peer", "nate") {
		t.Fatal("identifier limit bypassed")
	}
	if !l.allow(now.Add(time.Minute), "peer", "nate") {
		t.Fatal("failed to expire limit")
	}
}
func TestSecureCookie(t *testing.T) {
	a := Auth{secure: true}
	w := httptest.NewRecorder()
	a.cookie(w, "cc_session", token(), 86400)
	c := w.Result().Cookies()[0]
	if c.Name != "__Host-cc_session" || !c.Secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" || c.SameSite != http.SameSiteLaxMode {
		t.Fatal("unsafe session cookie")
	}
}
func TestCredentials(t *testing.T) {
	c := credentials{Username: " Nate ", Email: " Nate@Example.com ", Password: "a long password"}
	if err := validCredentials(&c); err != nil || c.Username != "nate" || c.Email != "nate@example.com" {
		t.Fatalf("normalization failed: %v", err)
	}
	c.Username = "person@example.com"
	if validCredentials(&c) == nil {
		t.Fatal("username must not overlap email namespace")
	}
}
