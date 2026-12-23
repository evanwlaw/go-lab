package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
)

const (
	authorizeURL = "https://github.com/login/oauth/authorize"
	// callbackURL must match the callback registered in the GitHub OAuth app.
	callbackURL = "http://localhost:8080/callback"

	stateCookie    = "oauth_state"
	verifierCookie = "oauth_verifier"
	cookiePath     = "/callback" // the only page that needs them
)

// handleLogin starts a sign-in: it remembers two random values in cookies,
// then sends the browser to GitHub.
func handleLogin(cfg config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state := rand.Text()
		// PKCE requires at least 43 characters. rand.Text returns 26.
		verifier := rand.Text() + rand.Text()

		setLoginCookie(w, stateCookie, state)
		setLoginCookie(w, verifierCookie, verifier)

		query := url.Values{
			"client_id":             {cfg.clientID},
			"redirect_uri":          {callbackURL},
			"state":                 {state},
			"code_challenge":        {challenge(verifier)},
			"code_challenge_method": {"S256"},
		}
		http.Redirect(w, r, authorizeURL+"?"+query.Encode(), http.StatusFound)
	}
}

// challenge returns the hash of the verifier in the format PKCE calls S256.
func challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func setLoginCookie(w http.ResponseWriter, name, value string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     cookiePath,
		MaxAge:   10 * 60, // 10 minutes, in seconds
		HttpOnly: true,    // page JavaScript can't read it
		// Strict could drop the cookies when GitHub redirects back to us.
		SameSite: http.SameSiteLaxMode,
		// Secure is left out because the app runs on http://localhost only.
	})
}
