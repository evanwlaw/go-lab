package main

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// startLogin requests /login and returns the redirect URL and the cookies by name.
func startLogin(t *testing.T) (*url.URL, map[string]*http.Cookie) {
	t.Helper()
	rec := get(t, "/login")
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	cookies := map[string]*http.Cookie{}
	for _, c := range rec.Result().Cookies() {
		cookies[c.Name] = c
	}
	for _, name := range []string{"oauth_state", "oauth_verifier"} {
		if cookies[name] == nil {
			t.Fatalf("cookie %q was not set", name)
		}
	}
	return location, cookies
}

func TestLoginRedirectsToGitHub(t *testing.T) {
	location, cookies := startLogin(t)

	if got, want := location.Scheme+"://"+location.Host+location.Path, "https://github.com/login/oauth/authorize"; got != want {
		t.Errorf("redirect goes to %q, want %q", got, want)
	}
	for name, want := range map[string]string{
		"client_id":             testClientID,
		"redirect_uri":          "http://localhost:8080/callback",
		"state":                 cookies["oauth_state"].Value,
		"code_challenge_method": "S256",
	} {
		if got := location.Query().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if location.Query().Has("scope") {
		t.Error("redirect asks for a scope, want none")
	}
}

func TestLoginUsesPKCE(t *testing.T) {
	location, cookies := startLogin(t)
	verifier := cookies["oauth_verifier"].Value

	if n := len(verifier); n < 43 || n > 128 {
		t.Errorf("verifier has %d characters, PKCE requires 43 to 128", n)
	}
	sum := sha256.Sum256([]byte(verifier))
	want := base64.RawURLEncoding.EncodeToString(sum[:])
	if got := location.Query().Get("code_challenge"); got != want {
		t.Errorf("code_challenge = %q, want the verifier's hash %q", got, want)
	}
	if strings.Contains(location.String(), verifier) {
		t.Error("redirect URL contains the verifier, want only its hash")
	}
}

func TestLoginCookieSettings(t *testing.T) {
	_, cookies := startLogin(t)

	for _, name := range []string{"oauth_state", "oauth_verifier"} {
		c := cookies[name]
		if !c.HttpOnly {
			t.Errorf("%s: HttpOnly is off, want on", name)
		}
		if c.SameSite != http.SameSiteLaxMode {
			t.Errorf("%s: SameSite is not Lax: %s", name, c.Raw)
		}
		if c.MaxAge != 600 {
			t.Errorf("%s: MaxAge = %d, want 600", name, c.MaxAge)
		}
		if c.Path != "/callback" {
			t.Errorf("%s: Path = %q, want /callback", name, c.Path)
		}
	}
}

func TestLoginValuesAreNewEachTime(t *testing.T) {
	_, first := startLogin(t)
	_, second := startLogin(t)

	for _, name := range []string{"oauth_state", "oauth_verifier"} {
		if first[name].Value == second[name].Value {
			t.Errorf("%s was the same for two sign-ins", name)
		}
	}
}
