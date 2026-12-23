package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testCode  = "test-code"
	testToken = "test-access-token"
)

// fakeGitHub stands in for GitHub's token and user endpoints.
type fakeGitHub struct {
	calls     atomic.Int32
	challenge string           // the hash /login sent to GitHub
	username  string           // the name /user returns
	token     http.HandlerFunc // replaces the normal token reply, if set
	user      http.HandlerFunc // replaces the normal user reply, if set
}

// start runs the fake and returns a config that points at it.
func (f *fakeGitHub) start(t *testing.T) config {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		r.ParseForm()
		if f.token != nil {
			f.token(w, r)
			return
		}
		f.replyToken(w, r)
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if f.user != nil {
			f.user(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"login": f.username})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cfg := testConfig()
	cfg.tokenURL = srv.URL + "/token"
	cfg.userURL = srv.URL + "/user"
	return cfg
}

// replyToken checks the request as GitHub would. Like GitHub, it reports a bad
// request as a 200 with an error field, and sends JSON only when asked to.
func (f *fakeGitHub) replyToken(w http.ResponseWriter, r *http.Request) {
	reply := map[string]string{"access_token": testToken, "token_type": "bearer"}
	if r.URL.RawQuery != "" || // everything belongs in the body
		r.PostForm.Get("client_id") != testClientID ||
		r.PostForm.Get("client_secret") != testClientSecret ||
		r.PostForm.Get("code") != testCode ||
		r.PostForm.Get("redirect_uri") != "http://localhost:8080/callback" ||
		challenge(r.PostForm.Get("code_verifier")) != f.challenge {
		reply = map[string]string{"error": "bad_verification_code"}
	}

	if r.Header.Get("Accept") == "application/json" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(reply)
		return
	}
	form := url.Values{}
	for name, value := range reply {
		form.Set(name, value)
	}
	w.Header().Set("Content-Type", "application/x-www-form-urlencoded")
	w.Write([]byte(form.Encode()))
}

// visitCallback requests /callback as the browser would. On every call it also
// checks that both cookies are cleared and that nothing secret gets out.
func visitCallback(t *testing.T, cfg config, query url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var logs bytes.Buffer
	oldOutput := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(oldOutput)

	req := httptest.NewRequest(http.MethodGet, "/callback?"+query.Encode(), nil)
	secrets := []string{testToken, testClientSecret, testCode}
	for _, c := range cookies {
		req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		secrets = append(secrets, c.Value)
	}
	rec := httptest.NewRecorder()
	newHandler(cfg).ServeHTTP(rec, req)

	cleared := map[string]bool{}
	for _, c := range rec.Result().Cookies() {
		cleared[c.Name] = c.MaxAge < 0 && c.Path == "/callback"
	}
	for _, name := range []string{"oauth_state", "oauth_verifier"} {
		if !cleared[name] {
			t.Errorf("%s was not cleared with the path /callback", name)
		}
	}

	var headers bytes.Buffer
	rec.Header().Write(&headers)
	for place, text := range map[string]string{
		"page": rec.Body.String(), "headers": headers.String(), "log": logs.String(),
	} {
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				t.Errorf("%s contains the secret value %q", place, secret)
			}
		}
	}
	return rec
}

func wantFailure(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("status = %d, want %d", rec.Code, status)
	}
	if got := rec.Body.String(); got != "Sign-in failed\n" {
		t.Errorf("body = %q, want a plain failure message", got)
	}
}

func TestFullSignIn(t *testing.T) {
	for name, tc := range map[string]struct{ username, want string }{
		"normal username":     {"octocat", "Hi, octocat"},
		"username is escaped": {"<b>x</b>", "Hi, &lt;b&gt;x&lt;/b&gt;"},
	} {
		t.Run(name, func(t *testing.T) {
			location, cookies := startLogin(t)
			fake := &fakeGitHub{
				challenge: location.Query().Get("code_challenge"),
				username:  tc.username,
			}
			cfg := fake.start(t)

			query := url.Values{"code": {testCode}, "state": {location.Query().Get("state")}}
			rec := visitCallback(t, cfg, query, cookies["oauth_state"], cookies["oauth_verifier"])

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("page is missing %q:\n%s", tc.want, rec.Body)
			}
		})
	}
}

func TestCallbackRejectsBadRequestsBeforeCallingGitHub(t *testing.T) {
	state := &http.Cookie{Name: "oauth_state", Value: "good-state"}
	verifier := &http.Cookie{Name: "oauth_verifier", Value: "good-verifier"}

	for name, tc := range map[string]struct {
		query   url.Values
		cookies []*http.Cookie
	}{
		"state cookie missing":   {url.Values{"code": {testCode}, "state": {"good-state"}}, []*http.Cookie{verifier}},
		"state missing from URL": {url.Values{"code": {testCode}}, []*http.Cookie{state, verifier}},
		"both states missing":    {url.Values{"code": {testCode}}, []*http.Cookie{verifier}},
		"states do not match":    {url.Values{"code": {testCode}, "state": {"other"}}, []*http.Cookie{state, verifier}},
		"code missing":           {url.Values{"state": {"good-state"}}, []*http.Cookie{state, verifier}},
		"verifier missing":       {url.Values{"code": {testCode}, "state": {"good-state"}}, []*http.Cookie{state}},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeGitHub{username: "octocat"}
			rec := visitCallback(t, fake.start(t), tc.query, tc.cookies...)

			wantFailure(t, rec, http.StatusBadRequest)
			if n := fake.calls.Load(); n != 0 {
				t.Errorf("GitHub was called %d times, want 0", n)
			}
		})
	}
}

func TestCallbackHandlesGitHubFailures(t *testing.T) {
	reply := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			w.Write([]byte(body))
		}
	}
	// tooSlow waits for the app to give up. If the app has no timeout, it gets a
	// valid reply after 2 seconds, so sign-in succeeds and the test fails.
	tooSlow := func(validReply string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
				w.Write([]byte(validReply))
			}
		}
	}

	for name, tc := range map[string]struct {
		token, user http.HandlerFunc
		wantCalls   int32
	}{
		// The token is here so that only the error field can cause the failure.
		"token: 200 with error field": {token: reply(200, `{"error":"bad_verification_code","access_token":"`+testToken+`"}`), wantCalls: 1},
		"token: empty":                {token: reply(200, `{"access_token":""}`), wantCalls: 1},
		"token: not JSON":             {token: reply(200, "access_token="+testToken), wantCalls: 1},
		"token: server error":         {token: reply(500, `{"access_token":"`+testToken+`"}`), wantCalls: 1},
		"token: too slow":             {token: tooSlow(`{"access_token":"` + testToken + `"}`), wantCalls: 1},
		"user: server error":          {user: reply(500, `{"login":"octocat"}`), wantCalls: 2},
		"user: empty username":        {user: reply(200, `{"login":""}`), wantCalls: 2},
		"user: not JSON":              {user: reply(200, "oops "+testToken), wantCalls: 2},
		"user: too slow":              {user: tooSlow(`{"login":"octocat"}`), wantCalls: 2},
	} {
		t.Run(name, func(t *testing.T) {
			location, cookies := startLogin(t)
			fake := &fakeGitHub{
				challenge: location.Query().Get("code_challenge"),
				username:  "octocat",
				token:     tc.token,
				user:      tc.user,
			}
			cfg := fake.start(t)
			if strings.HasSuffix(name, "too slow") {
				cfg.client.Timeout = 100 * time.Millisecond
			}

			query := url.Values{"code": {testCode}, "state": {location.Query().Get("state")}}
			rec := visitCallback(t, cfg, query, cookies["oauth_state"], cookies["oauth_verifier"])

			wantFailure(t, rec, http.StatusBadGateway)
			if n := fake.calls.Load(); n != tc.wantCalls {
				t.Errorf("GitHub was called %d times, want %d", n, tc.wantCalls)
			}
		})
	}
}

func TestCallbackDoesNotFollowRedirects(t *testing.T) {
	for name, tc := range map[string]struct {
		endpoint string
		status   int
	}{
		// Go re-sends the request body, with the client secret, for 307 and 308.
		"token: 307": {"token", http.StatusTemporaryRedirect},
		"token: 308": {"token", http.StatusPermanentRedirect},
		"user: 302":  {"user", http.StatusFound},
	} {
		t.Run(name, func(t *testing.T) {
			// The other server gives valid replies, so following the redirect
			// would make sign-in succeed.
			var otherCalls atomic.Int32
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				otherCalls.Add(1)
				w.Write([]byte(`{"access_token":"` + testToken + `","login":"octocat"}`))
			}))
			t.Cleanup(other.Close)
			redirect := func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, other.URL, tc.status)
			}

			location, cookies := startLogin(t)
			fake := &fakeGitHub{challenge: location.Query().Get("code_challenge"), username: "octocat"}
			if tc.endpoint == "token" {
				fake.token = redirect
			} else {
				fake.user = redirect
			}

			query := url.Values{"code": {testCode}, "state": {location.Query().Get("state")}}
			rec := visitCallback(t, fake.start(t), query, cookies["oauth_state"], cookies["oauth_verifier"])

			wantFailure(t, rec, http.StatusBadGateway)
			if n := otherCalls.Load(); n != 0 {
				t.Errorf("the redirect target was called %d times, want 0", n)
			}
		})
	}
}

func TestRealConfig(t *testing.T) {
	cfg := newConfig("id", "secret")

	if cfg.client.Timeout != 10*time.Second {
		t.Errorf("timeout = %v, want 10s", cfg.client.Timeout)
	}
	if want := "https://github.com/login/oauth/access_token"; cfg.tokenURL != want {
		t.Errorf("tokenURL = %q, want %q", cfg.tokenURL, want)
	}
	if want := "https://api.github.com/user"; cfg.userURL != want {
		t.Errorf("userURL = %q, want %q", cfg.userURL, want)
	}
}
