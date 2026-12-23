// Command github-login is a tiny web app that signs a user in with GitHub.
package main

import (
	"log"
	"net/http"
	"os"
	"time"
)

// addr names localhost explicitly so other machines can't reach the app.
const addr = "localhost:8080"

func main() {
	cfg := newConfig(requireEnv("GITHUB_CLIENT_ID"), requireEnv("GITHUB_CLIENT_SECRET"))

	srv := &http.Server{
		Addr:              addr,
		Handler:           newHandler(cfg),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("listening on http://%s", addr)
	log.Fatal(srv.ListenAndServe())
}

// requireEnv returns an environment variable, or stops the app if it is not set.
func requireEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s is not set", name)
	}
	return value
}
