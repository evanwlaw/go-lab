package main

import (
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strings"
)

// html/template escapes the username, so it can't add HTML to the page.
var greetingPage = template.Must(template.New("greeting").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>GitHub login</title>
</head>
<body>
<p>Hi, {{.}}</p>
</body>
</html>
`))

// handleCallback finishes a sign-in when GitHub sends the browser back.
func handleCallback(cfg config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state := cookieValue(r, stateCookie)
		verifier := cookieValue(r, verifierCookie)
		code := r.URL.Query().Get("code")

		// Each attempt works only once, whether or not it succeeds.
		clearLoginCookie(w, stateCookie)
		clearLoginCookie(w, verifierCookie)

		// Without the empty check, a missing cookie and a missing URL value
		// would both be "" and count as a match.
		if state == "" || state != r.URL.Query().Get("state") {
			fail(w, http.StatusBadRequest, "state is missing or does not match")
			return
		}
		if code == "" || verifier == "" {
			fail(w, http.StatusBadRequest, "code or verifier is missing")
			return
		}

		token, err := fetchToken(r, cfg, code, verifier)
		if err != nil {
			fail(w, http.StatusBadGateway, err.Error())
			return
		}
		username, err := fetchUsername(r, cfg, token)
		if err != nil {
			fail(w, http.StatusBadGateway, err.Error())
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		greetingPage.Execute(w, username)
	}
}

// fetchToken exchanges the one-time code for an access token.
//
// The errors here and in fetchUsername get logged, so they are fixed text that
// never includes GitHub's reply, which could contain the token.
func fetchToken(r *http.Request, cfg config, code, verifier string) (string, error) {
	form := url.Values{
		"client_id":     {cfg.clientID},
		"client_secret": {cfg.clientSecret},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {callbackURL},
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, cfg.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", errors.New("token request could not be created")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// Without this, GitHub replies in form format instead of JSON.
	req.Header.Set("Accept", "application/json")

	resp, err := cfg.client.Do(req)
	if err != nil {
		return "", errors.New("token request failed or timed out")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", errors.New("token request got an unexpected status")
	}
	var reply struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return "", errors.New("token reply could not be read")
	}
	// GitHub reports a rejected code as a 200 with an error field.
	if reply.Error != "" {
		return "", errors.New("GitHub rejected the token request")
	}
	if reply.AccessToken == "" {
		return "", errors.New("token reply had no token")
	}
	return reply.AccessToken, nil
}

// fetchUsername asks GitHub who the token belongs to.
func fetchUsername(r *http.Request, cfg config, token string) (string, error) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, cfg.userURL, nil)
	if err != nil {
		return "", errors.New("user request could not be created")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := cfg.client.Do(req)
	if err != nil {
		return "", errors.New("user request failed or timed out")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", errors.New("user request got an unexpected status")
	}
	var user struct {
		Login string `json:"login"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		return "", errors.New("user reply could not be read")
	}
	if user.Login == "" {
		return "", errors.New("user reply had no username")
	}
	return user.Login, nil
}

// fail logs the reason and shows the visitor a plain message.
// The reason must never contain a secret, token or code.
func fail(w http.ResponseWriter, status int, reason string) {
	log.Printf("sign-in failed: %s", reason)
	http.Error(w, "Sign-in failed", status)
}

// cookieValue returns "" if the cookie is missing.
func cookieValue(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

// clearLoginCookie tells the browser to delete a cookie set by setLoginCookie.
func clearLoginCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Path:     cookiePath, // a different path would leave the original in place
		MaxAge:   -1,         // delete now
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
