package handlers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2"
	"github.com/alexedwards/scs/v2/memstore"
	"golang.org/x/oauth2"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestSession() *scs.SessionManager {
	sm := scs.New()
	sm.Store = memstore.New()
	return sm
}

func testGoogleConfig() *GoogleOAuthConfig {
	return &GoogleOAuthConfig{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		RedirectURL:  "http://api.test/auth/oauth2/callback/google",
		SuccessURL:   "http://app.test/home",
		FailureURL:   "http://app.test/login",
	}
}

func seedSession(t *testing.T, sm *scs.SessionManager, values map[string]string) *http.Cookie {
	t.Helper()
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, v := range values {
			sm.Put(r.Context(), k, v)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	rec := httptest.NewRecorder()
	sm.LoadAndSave(inner).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == sm.Cookie.Name {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("session cookie not set")
	}
	return cookie
}

func TestGoogleOAuthStartRedirectsToGoogle(t *testing.T) {
	h := &Handler{logger: testLogger(), session: newTestSession(), google: testGoogleConfig()}
	handler := h.session.LoadAndSave(http.HandlerFunc(h.GoogleOAuthStart))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/oauth2/google", nil))

	if rec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("location is not a valid URL: %q (%v)", loc, err)
	}
	if u.Scheme != "https" || u.Host != "accounts.google.com" {
		t.Fatalf("unexpected location: %s", loc)
	}
	q := u.Query()
	for _, tc := range []struct{ key, want string }{
		{"client_id", testGoogleConfig().ClientID},
		{"redirect_uri", testGoogleConfig().RedirectURL},
		{"response_type", "code"},
	} {
		if got := q.Get(tc.key); got != tc.want {
			t.Errorf("query %q = %q, want %q (location %s)", tc.key, got, tc.want, loc)
		}
	}
	if q.Get("state") == "" {
		t.Errorf("state missing from location: %s", loc)
	}
	if q.Get("scope") == "" {
		t.Errorf("scope missing from location: %s", loc)
	}
}

func TestGoogleOAuthStartDisabled(t *testing.T) {
	h := &Handler{logger: testLogger(), session: newTestSession()}
	handler := h.session.LoadAndSave(http.HandlerFunc(h.GoogleOAuthStart))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/auth/oauth2/google", nil)
	req.Header.Set("Accept", "application/json")
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when unconfigured, got %d", rec.Code)
	}
}

func TestGoogleOAuthCallbackRejectsMissingState(t *testing.T) {
	h := &Handler{logger: testLogger(), session: newTestSession(), google: testGoogleConfig()}
	handler := h.session.LoadAndSave(http.HandlerFunc(h.GoogleOAuthCallback))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/auth/oauth2/callback/google?state=x&code=y", nil)
	req.Header.Set("Accept", "application/json")
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "error") {
		t.Errorf("expected JSON error body, got %s", rec.Body.String())
	}
}

func TestGoogleOAuthCallbackStateIsSingleUse(t *testing.T) {
	h := &Handler{logger: testLogger(), session: newTestSession(), google: testGoogleConfig()}
	handler := h.session.LoadAndSave(http.HandlerFunc(h.GoogleOAuthCallback))

	cookie := seedSession(t, h.session, map[string]string{sessionOAuthStateKey: "valid-state"})

	callback := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/auth/oauth2/callback/google?state=valid-state&code=abc", nil)
		req.Header.Set("Accept", "application/json")
		req.AddCookie(cookie)
		handler.ServeHTTP(rec, req)
		return rec
	}

	old := exchangeCode
	exchangeCode = func(c *oauth2.Config, ctx context.Context, code string, opts ...oauth2.AuthCodeOption) (*oauth2.Token, error) {
		return nil, errors.New("exchange exploded")
	}
	defer func() { exchangeCode = old }()

	if rec := callback(); rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 on exchange failure, got %d", rec.Code)
	}

	if rec := callback(); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on state replay, got %d", rec.Code)
	}
}

func TestGoogleOAuthCallbackFailureRedirectsBrowser(t *testing.T) {
	h := &Handler{logger: testLogger(), session: newTestSession(), google: testGoogleConfig()}
	handler := h.session.LoadAndSave(http.HandlerFunc(h.GoogleOAuthCallback))

	cookie := seedSession(t, h.session, map[string]string{sessionOAuthStateKey: "valid-state"})

	old := exchangeCode
	exchangeCode = func(c *oauth2.Config, ctx context.Context, code string, opts ...oauth2.AuthCodeOption) (*oauth2.Token, error) {
		return nil, errors.New("exchange exploded")
	}
	defer func() { exchangeCode = old }()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/auth/oauth2/callback/google?state=valid-state&code=abc", nil)
	req.AddCookie(cookie) // no JSON Accept header → browser mode
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307, got %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, testGoogleConfig().FailureURL+"?error=") {
		t.Fatalf("unexpected failure location: %s", loc)
	}
	if !strings.Contains(loc, "token_exchange_failed") {
		t.Errorf("failure code missing from location: %s", loc)
	}
}

func TestGoogleOAuthConfigAllowedPostLoginRedirect(t *testing.T) {
	cfg := testGoogleConfig()

	cases := []struct {
		redir string
		want  bool
	}{
		{"/", true},
		{"/dashboard?tab=1", true},
		{"http://app.test/home", true}, // exact SuccessURL allowed
		{"http://app.test/home/evil", false},
		{"//evil.com", false},
		{"/\\evil.com", false},
		{"https://evil.com", false},
		{"", false},
		{strings.Repeat("a", maxPostLoginRedirLen+1), false},
	}
	for _, tc := range cases {
		if got := cfg.allowedPostLoginRedirect(tc.redir); got != tc.want {
			t.Errorf("allowedPostLoginRedirect(%q) = %v, want %v", tc.redir, got, tc.want)
		}
	}
}

func TestGoogleOAuthConfigSuccessTarget(t *testing.T) {
	cfg := testGoogleConfig()

	if got := cfg.successTarget(""); got != cfg.SuccessURL {
		t.Errorf("empty redir target = %q, want %q", got, cfg.SuccessURL)
	}
	if got := cfg.successTarget("/dashboard"); got != "http://app.test/dashboard" {
		t.Errorf("relative redir target = %q", got)
	}
	if got := cfg.successTarget("https://evil.com"); got != cfg.SuccessURL {
		t.Errorf("absolute foreign redir target = %q, want fallback", got)
	}
}
