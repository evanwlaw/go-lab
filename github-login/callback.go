package main

import (
	"encoding/json"
	"html/template"
	"io"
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

var failurePage = template.Must(template.New("failure").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>GitHub login</title>
</head>
<body>
<p>{{.}}</p>
<p><a href="/login">Try again</a></p>
</body>
</html>
`))

// The messages a visitor can see when sign-in fails.
const (
	msgInvalid  = "This sign-in expired or is not valid."
	msgCanceled = "You canceled the sign-in."
	msgRejected = "GitHub did not accept this sign-in."
	msgDown     = "GitHub is not responding right now."
	msgBadReply = "GitHub sent a reply this app could not use."
)

// failure describes a sign-in that didn't work. The message is shown to the
// visitor and the reason is logged. Both must be fixed text: never include
// anything from the URL or GitHub's reply, which could hold a code or token.
type failure struct {
	status  int
	message string
	reason  string
}

// handleCallback finishes a sign-in when GitHub sends the browser back.
func handleCallback(cfg config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Each attempt works only once, whether or not it succeeds.
		clearLoginCookie(w, stateCookie)
		clearLoginCookie(w, verifierCookie)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		username, fail := finishSignIn(r, cfg)
		if fail != nil {
			log.Printf("sign-in failed: %s", fail.reason)
			w.WriteHeader(fail.status)
			failurePage.Execute(w, fail.message)
			return
		}
		greetingPage.Execute(w, username)
	}
}

// finishSignIn checks the callback and returns the username. The failure is nil
// if sign-in worked.
func finishSignIn(r *http.Request, cfg config) (string, *failure) {
	query := r.URL.Query()

	// This comes first so that a link from another site can't trigger any of the
	// later messages, such as a fake "you canceled". Without the empty check, a
	// missing cookie and a missing URL value would both be "" and match.
	state := cookieValue(r, stateCookie)
	if state == "" || state != query.Get("state") {
		return "", &failure{http.StatusBadRequest, msgInvalid, "state is missing or does not match"}
	}

	// GitHub sends an error instead of a code when it can't continue.
	switch query.Get("error") {
	case "":
	case "access_denied":
		return "", &failure{http.StatusBadRequest, msgCanceled, "the user canceled"}
	default:
		return "", &failure{http.StatusBadRequest, msgRejected, "GitHub returned an error to the callback"}
	}

	code := query.Get("code")
	verifier := cookieValue(r, verifierCookie)
	if code == "" || verifier == "" {
		return "", &failure{http.StatusBadRequest, msgInvalid, "code or verifier is missing"}
	}

	token, fail := fetchToken(r, cfg, code, verifier)
	if fail != nil {
		return "", fail
	}
	return fetchUsername(r, cfg, token)
}

// fetchToken exchanges the one-time code for an access token.
func fetchToken(r *http.Request, cfg config, code, verifier string) (string, *failure) {
	form := url.Values{
		"client_id":     {cfg.clientID},
		"client_secret": {cfg.clientSecret},
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {callbackURL},
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, cfg.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", &failure{http.StatusInternalServerError, msgDown, "token request could not be created"}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// Without this, GitHub replies in form format instead of JSON.
	req.Header.Set("Accept", "application/json")

	var reply struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if fail := callGitHub(cfg, req, &reply); fail != nil {
		fail.reason = "token request: " + fail.reason
		return "", fail
	}
	// GitHub reports a rejected code as a 200 with an error field.
	if reply.Error != "" {
		return "", &failure{http.StatusBadGateway, msgRejected, "token request: GitHub rejected it"}
	}
	if reply.AccessToken == "" {
		return "", &failure{http.StatusBadGateway, msgBadReply, "token request: reply had no token"}
	}
	return reply.AccessToken, nil
}

// fetchUsername asks GitHub who the token belongs to.
func fetchUsername(r *http.Request, cfg config, token string) (string, *failure) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, cfg.userURL, nil)
	if err != nil {
		return "", &failure{http.StatusInternalServerError, msgDown, "user request could not be created"}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")

	var user struct {
		Login string `json:"login"`
	}
	if fail := callGitHub(cfg, req, &user); fail != nil {
		fail.reason = "user request: " + fail.reason
		return "", fail
	}
	if user.Login == "" {
		return "", &failure{http.StatusBadGateway, msgBadReply, "user request: reply had no username"}
	}
	return user.Login, nil
}

// callGitHub sends a request and decodes the JSON reply into reply. It leaves
// out the underlying errors, because they can quote GitHub's reply.
func callGitHub(cfg config, req *http.Request, reply any) *failure {
	resp, err := cfg.client.Do(req)
	if err != nil {
		return &failure{http.StatusBadGateway, msgDown, "no reply or timed out"}
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 500 {
		return &failure{http.StatusBadGateway, msgDown, "GitHub had a server error"}
	}
	if resp.StatusCode != http.StatusOK {
		return &failure{http.StatusBadGateway, msgBadReply, "unexpected status"}
	}
	// Reading before decoding separates a lost connection from bad data.
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return &failure{http.StatusBadGateway, msgDown, "reply was cut off or timed out"}
	}
	if err := json.Unmarshal(body, reply); err != nil {
		return &failure{http.StatusBadGateway, msgBadReply, "reply was not valid JSON"}
	}
	return nil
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
