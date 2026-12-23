package main

import (
	"io"
	"net/http"
	"time"
)

const homePage = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>GitHub login</title>
</head>
<body>
<form action="/login" method="get">
<button type="submit">Sign in with GitHub</button>
</form>
</body>
</html>
`

// config holds what the app needs to talk to GitHub. Tests point the URLs at a
// fake server.
type config struct {
	clientID     string
	clientSecret string
	tokenURL     string
	userURL      string
	client       *http.Client
}

// newConfig returns the settings for the real GitHub.
func newConfig(clientID, clientSecret string) config {
	return config{
		clientID:     clientID,
		clientSecret: clientSecret,
		tokenURL:     "https://github.com/login/oauth/access_token",
		userURL:      "https://api.github.com/user",
		client: &http.Client{
			Timeout: 10 * time.Second,
			// Don't follow redirects: some would send the client secret on to
			// the new address. The redirect is returned as is, and callers
			// reject it because its status isn't 200.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func newHandler(cfg config) http.Handler {
	mux := http.NewServeMux()
	// {$} matches only "/" itself. A plain "/" would match every unknown path.
	mux.HandleFunc("GET /{$}", handleHome)
	mux.HandleFunc("GET /login", handleLogin(cfg))
	mux.HandleFunc("GET /callback", handleCallback(cfg))
	return mux
}

func handleHome(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, homePage)
}
