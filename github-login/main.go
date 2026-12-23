// Command github-login is a tiny web app that signs a user in with GitHub.
package main

import (
	"log"
	"net/http"
	"time"
)

// addr names localhost explicitly so other machines can't reach the app.
const addr = "localhost:8080"

func main() {
	srv := &http.Server{
		Addr:              addr,
		Handler:           newHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("listening on http://%s", addr)
	log.Fatal(srv.ListenAndServe())
}
