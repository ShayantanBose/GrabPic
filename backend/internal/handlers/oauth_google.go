package handlers

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ShayantanBose/GrabPic/internal/models"
	"github.com/ShayantanBose/GrabPic/internal/store"
	"github.com/ShayantanBose/GrabPic/internal/util"
	"github.com/aarondl/authboss/v3"
	"golang.org/x/oauth2"
)

const (
	googleOAuthProvider   = "google"
	googleUserInfoURL     = "https://www.googleapis.com/userinfo/v2/me"
	sessionOAuthStateKey  = "oauth2_google_state"
	sessionOAuthRedirKey  = "oauth2_google_redir"
	oauthFailureQueryKey  = "error"
	maxPostLoginRedirLen  = 2048
	googleExchangeTimeout = 15 * time.Second
)

type GoogleOAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	SuccessURL   string
	FailureURL   string
}

func (c *GoogleOAuthConfig) enabled() bool {
	return c != nil && c.ClientID != "" && c.ClientSecret != ""
}

func (c *GoogleOAuthConfig) oauth2Config() oauth2.Config {
	return oauth2.Config{
		ClientID:     c.ClientID,
		ClientSecret: c.ClientSecret,
		Endpoint: oauth2.Endpoint{
			AuthURL:   "https://accounts.google.com/o/oauth2/auth",
			TokenURL:  "https://oauth2.googleapis.com/token",
			AuthStyle: oauth2.AuthStyleInParams,
		},
		RedirectURL: c.RedirectURL,
		Scopes:      []string{"openid", "email", "profile"},
	}
}

func (h *Handler) GoogleOAuthStart(w http.ResponseWriter, r *http.Request) {
	if !h.google.enabled() {
		util.WriteError(w, http.StatusNotFound, "google oauth is not configured", h.logger)
		return
	}

	stateBytes := make([]byte, 32)
	if _, err := rand.Read(stateBytes); err != nil {
		h.logger.Error("google oauth: failed to generate state", "error", err)
		util.WriteError(w, http.StatusInternalServerError, "internal error", h.logger)
		return
	}
	state := base64.RawURLEncoding.EncodeToString(stateBytes)

	h.session.Put(r.Context(), sessionOAuthStateKey, state)

	if redir := r.URL.Query().Get("redir"); redir != "" {
		if h.google.allowedPostLoginRedirect(redir) {
			h.session.Put(r.Context(), sessionOAuthRedirKey, redir)
		} else {
			h.logger.Warn("google oauth: ignoring disallowed post-login redirect", "redir", redir)
		}
	}

	cfg := h.google.oauth2Config()
	authURL := cfg.AuthCodeURL(state)
	http.Redirect(w, r, authURL, http.StatusTemporaryRedirect)
}

func (h *Handler) GoogleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if !h.google.enabled() {
		util.WriteError(w, http.StatusNotFound, "google oauth is not configured", h.logger)
		return
	}

	if errParam := r.URL.Query().Get("error"); errParam != "" {
		h.logger.Info("google oauth callback rejected by provider", "reason", r.URL.Query().Get("error_reason"), "error", errParam)
		h.respondOAuthFailure(w, r, errParam, "google sign-in was cancelled or denied", http.StatusBadRequest)
		return
	}

	stateVal := h.session.Get(r.Context(), sessionOAuthStateKey)
	wantState, isStr := stateVal.(string)
	gotState := r.URL.Query().Get("state")
	if !isStr || wantState == "" || gotState == "" ||
		subtle.ConstantTimeCompare([]byte(wantState), []byte(gotState)) != 1 {
		h.logger.Warn("google oauth callback: state mismatch or missing session", "has_state", gotState != "")
		h.respondOAuthFailure(w, r, "invalid_state", "invalid or expired sign-in attempt, please try again", http.StatusBadRequest)
		return
	}
	// Single-use state: consume it before any further work.
	h.session.Remove(r.Context(), sessionOAuthStateKey)
	redir, _ := h.session.Get(r.Context(), sessionOAuthRedirKey).(string)
	h.session.Remove(r.Context(), sessionOAuthRedirKey)

	code := r.URL.Query().Get("code")
	if code == "" {
		h.respondOAuthFailure(w, r, "missing_code", "google did not return an authorization code", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), googleExchangeTimeout)
	defer cancel()

	cfg := h.google.oauth2Config()
	token, err := exchangeCode(&cfg, ctx, code)
	if err != nil {
		h.logger.Error("google oauth: token exchange failed", "error", err)
		h.respondOAuthFailure(w, r, "token_exchange_failed", "could not complete google sign-in", http.StatusBadGateway)
		return
	}

	profile, err := fetchGoogleProfile(ctx, token)
	if err != nil {
		h.logger.Error("google oauth: failed to fetch profile", "error", err)
		h.respondOAuthFailure(w, r, "userinfo_failed", "could not fetch google profile", http.StatusBadGateway)
		return
	}
	if profile.ID == "" || profile.Email == "" {
		h.logger.Warn("google oauth: profile missing id/email", "profile", fmt.Sprintf("%+v", profile))
		h.respondOAuthFailure(w, r, "missing_profile_fields", "google did not return the required profile fields", http.StatusBadRequest)
		return
	}
	if !profile.EmailVerified {
		h.respondOAuthFailure(w, r, "unverified_email", "google has not verified this email address", http.StatusBadRequest)
		return
	}

	user := &models.User{
		Email:    profile.Email,
		Username: store.OAuthUsernameBase(profile.Name, profile.Email),
		OAuthProvider:    googleOAuthProvider,
		OAuthUID:         profile.ID,
		OAuthAccessToken: token.AccessToken,
	}
	if !token.Expiry.IsZero() {
		expiry := token.Expiry
		user.OAuthExpiry = &expiry
	}

	created, err := h.userStorer.CreateOAuthUser(r.Context(), user)
	if err != nil {
		if errors.Is(err, store.ErrEmailExists) {
			h.logger.Info("google oauth: email belongs to another account", "email", profile.Email)
			h.respondOAuthFailure(w, r, "email_in_use", "email already registered with a different login method", http.StatusConflict)
			return
		}
		h.logger.Error("google oauth: failed to create/update user", "email", profile.Email, "error", err)
		h.respondOAuthFailure(w, r, "login_failed", "could not complete google sign-in", http.StatusInternalServerError)
		return
	}

	h.session.Put(r.Context(), authboss.SessionKey, authboss.MakeOAuth2PID(googleOAuthProvider, profile.ID))

	if err := h.userStorer.RecordLoginAndNotifyIfNewDevice(r.Context(), user.ID, user.Email, util.DeviceFingerprint(r), util.ClientIP(r)); err != nil {
		h.logger.Error("google oauth: failed to record login", "user_id", user.ID, "email", user.Email, "error", err)
	}

	h.logger.Info("google oauth login succeeded", "user_id", user.ID, "email", user.Email, "registered", created)

	target := h.google.successTarget(redir)
	http.Redirect(w, r, target, http.StatusTemporaryRedirect)
}

var exchangeCode = (*oauth2.Config).Exchange

type googleProfile struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	EmailVerified bool   `json:"verified_email"`
}

func fetchGoogleProfile(ctx context.Context, token *oauth2.Token) (*googleProfile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, googleUserInfoURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("userinfo endpoint returned status %d", resp.StatusCode)
	}

	var profile googleProfile
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
		return nil, err
	}
	return &profile, nil
}

func (h *Handler) respondOAuthFailure(w http.ResponseWriter, r *http.Request, code, message string, status int) {
	h.logger.Info("google oauth callback rejected", "code", code)
	if wantsJSON(r) {
		util.WriteError(w, status, message, h.logger)
		return
	}
	failureURL := h.google.FailureURL
	if strings.Contains(failureURL, "?") {
		failureURL += "&"
	} else {
		failureURL += "?"
	}
	http.Redirect(w, r, failureURL+oauthFailureQueryKey+"="+url.QueryEscape(code), http.StatusTemporaryRedirect)
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

func (c *GoogleOAuthConfig) allowedPostLoginRedirect(redir string) bool {
	if redir == "" || len(redir) > maxPostLoginRedirLen {
		return false
	}
	if redir == c.SuccessURL {
		return true
	}
	return strings.HasPrefix(redir, "/") &&
		!strings.HasPrefix(redir, "//") &&
		!strings.Contains(redir, "\\")
}

func (c *GoogleOAuthConfig) successTarget(redir string) string {
	if c.allowedPostLoginRedirect(redir) && redir != c.SuccessURL {
		if base, err := url.Parse(c.SuccessURL); err == nil && base.Scheme != "" && base.Host != "" {
			return base.Scheme + "://" + base.Host + redir
		}
	}
	return c.SuccessURL
}
