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

	invalidMessage  = "This sign-in expired or is not valid."
	canceledMessage = "You canceled the sign-in."
	rejectedMessage = "GitHub did not accept this sign-in."
	downMessage     = "GitHub is not responding right now."
	badReplyMessage = "GitHub sent a reply this app could not use."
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
// checks that both cookies are cleared and that nothing secret, and nothing
// taken from the URL or GitHub's error reply, appears in the page, headers or log.
func visitCallback(t *testing.T, cfg config, query url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var logs bytes.Buffer
	oldOutput := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(oldOutput)

	req := httptest.NewRequest(http.MethodGet, "/callback?"+query.Encode(), nil)
	secrets := []string{testToken, testClientSecret, testCode, "bad_verification_code"}
	for _, c := range cookies {
		req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		secrets = append(secrets, c.Value)
	}
	for _, values := range query {
		secrets = append(secrets, values...)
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
	// An empty log would pass the check above without proving anything.
	_, reason, _ := strings.Cut(logs.String(), "sign-in failed: ")
	if rec.Code != http.StatusOK && strings.TrimSpace(reason) == "" {
		t.Errorf("log = %q, want the reason sign-in failed", logs.String())
	}
	return rec
}

// wantFailure checks for exactly one message, plus a link to start again.
func wantFailure(t *testing.T, rec *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("status = %d, want %d", rec.Code, status)
	}
	if got, want := rec.Header().Get("Content-Type"), "text/html; charset=utf-8"; got != want {
		t.Errorf("Content-Type = %q, want %q", got, want)
	}
	page := rec.Body.String()
	if !strings.Contains(page, `<a href="/login">Try again</a>`) {
		t.Errorf("page has no \"Try again\" link:\n%s", page)
	}
	for _, m := range []string{invalidMessage, canceledMessage, rejectedMessage, downMessage, badReplyMessage, "Hi, "} {
		if got, want := strings.Contains(page, m), m == message; got != want {
			t.Errorf("page contains %q = %v, want %v", m, got, want)
		}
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
		"states do not match":    {url.Values{"code": {testCode}, "state": {"wrong-state"}}, []*http.Cookie{state, verifier}},
		"code missing":           {url.Values{"state": {"good-state"}}, []*http.Cookie{state, verifier}},
		"verifier missing":       {url.Values{"code": {testCode}, "state": {"good-state"}}, []*http.Cookie{state}},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeGitHub{username: "octocat"}
			rec := visitCallback(t, fake.start(t), tc.query, tc.cookies...)

			wantFailure(t, rec, http.StatusBadRequest, invalidMessage)
			if n := fake.calls.Load(); n != 0 {
				t.Errorf("GitHub was called %d times, want 0", n)
			}
		})
	}
}

func TestCallbackShowsErrorsFromGitHub(t *testing.T) {
	const description = "text-from-the-url"
	state := &http.Cookie{Name: "oauth_state", Value: "good-state"}
	verifier := &http.Cookie{Name: "oauth_verifier", Value: "good-verifier"}
	both := []*http.Cookie{state, verifier}

	for name, tc := range map[string]struct {
		errorCode string
		state     string
		cookies   []*http.Cookie
		want      string
	}{
		"canceled":                       {"access_denied", "good-state", both, canceledMessage},
		"another error":                  {"redirect_uri_mismatch", "good-state", both, rejectedMessage},
		"cancel link with wrong state":   {"access_denied", "wrong-state", both, invalidMessage},
		"cancel link with no state":      {"access_denied", "", both, invalidMessage},
		"cancel link with no cookies":    {"access_denied", "good-state", nil, invalidMessage},
		"cancel link with neither":       {"access_denied", "", nil, invalidMessage},
		"another error with wrong state": {"redirect_uri_mismatch", "wrong-state", both, invalidMessage},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeGitHub{username: "octocat"}
			// The code is here to prove that an error stops the sign-in anyway.
			query := url.Values{"error": {tc.errorCode}, "error_description": {description}, "code": {testCode}}
			if tc.state != "" {
				query.Set("state", tc.state)
			}
			rec := visitCallback(t, fake.start(t), query, tc.cookies...)

			wantFailure(t, rec, http.StatusBadRequest, tc.want)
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

	// cutOff promises more data than it sends, like a dropped connection.
	cutOff := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			w.Write([]byte(body))
		}
	}

	badRedirect := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "http://%zz/"+testToken)
		w.WriteHeader(http.StatusFound)
	}

	for name, tc := range map[string]struct {
		token, user http.HandlerFunc
		wantCalls   int32
		want        string
	}{
		// The token is here so that only the error field can cause the failure.
		"token: 200 with error field": {token: reply(200, `{"error":"bad_verification_code","access_token":"`+testToken+`"}`), wantCalls: 1, want: rejectedMessage},
		"token: empty":                {token: reply(200, `{"access_token":""}`), wantCalls: 1, want: badReplyMessage},
		"token: not JSON":             {token: reply(200, "access_token="+testToken), wantCalls: 1, want: badReplyMessage},
		// The token is usable, so only the wrong type of error can cause the failure.
		"token: wrong JSON type": {token: reply(200, `{"access_token":"`+testToken+`","error":123}`), wantCalls: 1, want: badReplyMessage},
		// Go's error for this quotes the address, so logging it would leak the token.
		"token: unreadable redirect": {token: badRedirect, wantCalls: 1, want: downMessage},
		"token: unexpected status":   {token: reply(404, `{"access_token":"`+testToken+`"}`), wantCalls: 1, want: badReplyMessage},
		"token: server error":        {token: reply(500, `{"access_token":"`+testToken+`"}`), wantCalls: 1, want: downMessage},
		"token: cut off":             {token: cutOff(`{"access_token":"` + testToken + `"}`), wantCalls: 1, want: downMessage},
		"token: too slow":            {token: tooSlow(`{"access_token":"` + testToken + `"}`), wantCalls: 1, want: downMessage},
		"user: empty username":       {user: reply(200, `{"login":""}`), wantCalls: 2, want: badReplyMessage},
		"user: not JSON":             {user: reply(200, "oops "+testToken), wantCalls: 2, want: badReplyMessage},
		"user: unexpected status":    {user: reply(401, `{"login":"octocat"}`), wantCalls: 2, want: badReplyMessage},
		"user: server error":         {user: reply(503, `{"login":"octocat"}`), wantCalls: 2, want: downMessage},
		"user: cut off":              {user: cutOff(`{"login":"octocat"}`), wantCalls: 2, want: downMessage},
		"user: too slow":             {user: tooSlow(`{"login":"octocat"}`), wantCalls: 2, want: downMessage},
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

			wantFailure(t, rec, http.StatusBadGateway, tc.want)
			if n := fake.calls.Load(); n != tc.wantCalls {
				t.Errorf("GitHub was called %d times, want %d", n, tc.wantCalls)
			}
		})
	}
}

// TestRejectedCode uses the fake's own checks, unlike the canned replies above.
func TestRejectedCode(t *testing.T) {
	location, cookies := startLogin(t)
	fake := &fakeGitHub{challenge: location.Query().Get("code_challenge"), username: "octocat"}

	query := url.Values{"code": {"wrong-code"}, "state": {location.Query().Get("state")}}
	rec := visitCallback(t, fake.start(t), query, cookies["oauth_state"], cookies["oauth_verifier"])

	wantFailure(t, rec, http.StatusBadGateway, rejectedMessage)
}

func TestGitHubUnreachable(t *testing.T) {
	// A closed server refuses every connection.
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	for _, endpoint := range []string{"token", "user"} {
		t.Run(endpoint, func(t *testing.T) {
			location, cookies := startLogin(t)
			fake := &fakeGitHub{challenge: location.Query().Get("code_challenge"), username: "octocat"}
			cfg := fake.start(t)
			if endpoint == "token" {
				cfg.tokenURL = closed.URL
			} else {
				cfg.userURL = closed.URL
			}

			query := url.Values{"code": {testCode}, "state": {location.Query().Get("state")}}
			rec := visitCallback(t, cfg, query, cookies["oauth_state"], cookies["oauth_verifier"])

			wantFailure(t, rec, http.StatusBadGateway, downMessage)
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

			wantFailure(t, rec, http.StatusBadGateway, badReplyMessage)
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
