package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	testClientID     = "test-client-id"
	testClientSecret = "test-client-secret"
)

// testConfig has made-up credentials and no GitHub URLs, so a test can't reach
// the real GitHub by accident.
func testConfig() config {
	return config{
		clientID:     testClientID,
		clientSecret: testClientSecret,
		client:       &http.Client{Timeout: 5 * time.Second},
	}
}

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	newHandler(testConfig()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHomeShowsSignInButton(t *testing.T) {
	rec := get(t, "/")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got, want := rec.Header().Get("Content-Type"), "text/html; charset=utf-8"; got != want {
		t.Errorf("Content-Type = %q, want %q", got, want)
	}
	for _, want := range []string{
		`<form action="/login" method="get">`,
		`<button type="submit">Sign in with GitHub</button>`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("body is missing %q", want)
		}
	}
}

func TestUnknownPathReturns404(t *testing.T) {
	if rec := get(t, "/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}
