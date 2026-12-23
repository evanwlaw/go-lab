package main

import (
	"io"
	"net/http"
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

func newHandler(clientID string) http.Handler {
	mux := http.NewServeMux()
	// {$} matches only "/" itself. A plain "/" would match every unknown path.
	mux.HandleFunc("GET /{$}", handleHome)
	mux.HandleFunc("GET /login", handleLogin(clientID))
	return mux
}

func handleHome(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, homePage)
}
