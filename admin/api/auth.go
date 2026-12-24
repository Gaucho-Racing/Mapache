package api

import (
	"context"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

const (
	googleIssuer      = "https://accounts.google.com"
	sessionCookie     = "mapache_admin_session"
	flowCookie        = "mapache_admin_signin"
	sessionTTL        = 12 * time.Hour
	flowTTL           = 10 * time.Minute
	adminKey          = "admin"
	adminNameKey      = "adminName"
	sessionKeyPurpose = "mapache-admin-session"
)

var crossOrigin = http.NewCrossOriginProtection()

type google struct {
	oauth    *oauth2.Config
	verifier *oidc.IDTokenVerifier
}

var (
	googleMu     sync.Mutex
	googleClient *google
	sessionKey   []byte
)

// googleProvider discovers Google's endpoints on first use and retries on
// later calls, so a Google outage never keeps admin from starting.
func googleProvider(ctx context.Context) (*google, error) {
	googleMu.Lock()
	defer googleMu.Unlock()
	if googleClient != nil {
		return googleClient, nil
	}
	provider, err := oidc.NewProvider(ctx, googleIssuer)
	if err != nil {
		return nil, fmt.Errorf("discover google: %w", err)
	}
	googleClient = &google{
		oauth: &oauth2.Config{
			ClientID:     config.GoogleClientID,
			ClientSecret: config.GoogleClientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  config.URL + "/auth/callback",
			Scopes:       []string{oidc.ScopeOpenID, "email", oidc.ScopeProfile},
		},
		verifier: provider.Verifier(&oidc.Config{ClientID: config.GoogleClientID}),
	}
	return googleClient, nil
}

// initSessionKey derives the cookie signing key from the Google client
// secret, so rotating that secret also signs everyone out.
func initSessionKey() {
	if !config.SignInEnabled() {
		return
	}
	key, err := hkdf.Key(sha256.New, []byte(config.GoogleClientSecret), nil, sessionKeyPurpose, 32)
	if err != nil {
		panic(err)
	}
	sessionKey = key
}

func sign(v any) (string, error) {
	payload, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, sessionKey)
	mac.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func verify(raw string, v any) error {
	body, sig, ok := strings.Cut(raw, ".")
	if !ok {
		return errors.New("malformed cookie")
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return errors.New("malformed cookie")
	}
	mac := hmac.New(sha256.New, sessionKey)
	mac.Write([]byte(body))
	if !hmac.Equal(got, mac.Sum(nil)) {
		return errors.New("bad cookie signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return errors.New("malformed cookie")
	}
	return json.Unmarshal(payload, v)
}

type sessionClaims struct {
	Email     string `json:"email"`
	Name      string `json:"name,omitempty"`
	ExpiresAt int64  `json:"exp"`
}

type flowClaims struct {
	State     string `json:"state"`
	Nonce     string `json:"nonce"`
	Verifier  string `json:"verifier"`
	Next      string `json:"next"`
	ExpiresAt int64  `json:"exp"`
}

func setCookie(c *gin.Context, name, value string, maxAge time.Duration) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     link("/"),
		MaxAge:   int(maxAge.Seconds()),
		HttpOnly: true,
		Secure:   strings.HasPrefix(config.URL, "https://"),
		SameSite: http.SameSiteLaxMode,
	})
}

func clearCookie(c *gin.Context, name string) {
	setCookie(c, name, "", -time.Second)
}

func randomString() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func currentAdmin(c *gin.Context) string {
	return c.GetString(adminKey)
}

// RequireAdmin guards every page except sign-in, ping and static files. It
// rejects cross-origin writes first, then checks the session and that its
// email is still an admin, so removing someone takes effect immediately.
func RequireAdmin(c *gin.Context) {
	if err := crossOrigin.Check(c.Request); err != nil {
		render(c, http.StatusForbidden, "error", gin.H{"Title": "Request blocked", "Message": "Cross-origin requests can't change anything in admin."})
		c.Abort()
		return
	}
	if !config.SignInEnabled() {
		c.Set(adminKey, config.DevAdminEmail)
		c.Next()
		return
	}
	var s sessionClaims
	raw, err := c.Cookie(sessionCookie)
	if err != nil || verify(raw, &s) != nil || time.Now().Unix() >= s.ExpiresAt {
		denySignedOut(c)
		return
	}
	ok, err := service.IsAdmin(c.Request.Context(), s.Email)
	if err != nil {
		renderError(c, err)
		c.Abort()
		return
	}
	if !ok {
		clearCookie(c, sessionCookie)
		denySignedOut(c)
		return
	}
	c.Set(adminKey, s.Email)
	c.Set(adminNameKey, s.Name)
	c.Next()
}

func denySignedOut(c *gin.Context) {
	if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
		c.Redirect(http.StatusSeeOther, link("/auth/sign-in?next="+url.QueryEscape(c.Request.URL.RequestURI())))
	} else {
		render(c, http.StatusUnauthorized, "error", gin.H{"Title": "Signed out", "Message": "Your admin session has ended. Sign in again and retry."})
	}
	c.Abort()
}

// safeNext keeps post-sign-in redirects on admin's own pages.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/auth/") {
		return "/"
	}
	return next
}

func SignIn(c *gin.Context) {
	if !config.SignInEnabled() {
		c.Redirect(http.StatusSeeOther, link("/"))
		return
	}
	render(c, http.StatusOK, "sign_in", gin.H{"Title": "Sign in", "Bare": true, "Next": safeNext(c.Query("next"))})
}

func StartGoogleSignIn(c *gin.Context) {
	if !config.SignInEnabled() {
		c.Redirect(http.StatusSeeOther, link("/"))
		return
	}
	g, err := googleProvider(c.Request.Context())
	if err != nil {
		renderError(c, err)
		return
	}
	flow := flowClaims{
		State:     randomString(),
		Nonce:     randomString(),
		Verifier:  oauth2.GenerateVerifier(),
		Next:      safeNext(c.Query("next")),
		ExpiresAt: time.Now().Add(flowTTL).Unix(),
	}
	value, err := sign(flow)
	if err != nil {
		renderError(c, err)
		return
	}
	setCookie(c, flowCookie, value, flowTTL)
	c.Redirect(http.StatusFound, g.oauth.AuthCodeURL(flow.State,
		oidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier),
		oauth2.SetAuthURLParam("prompt", "select_account")))
}

type googleClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
	Picture       string `json:"picture"`
}

func GoogleCallback(c *gin.Context) {
	if !config.SignInEnabled() {
		c.Redirect(http.StatusSeeOther, link("/"))
		return
	}
	ctx := c.Request.Context()
	fail := func(status int, message string) {
		render(c, status, "sign_in", gin.H{"Title": "Sign in", "Bare": true, "Next": "/", "Error": message})
	}

	var flow flowClaims
	raw, err := c.Cookie(flowCookie)
	clearCookie(c, flowCookie)
	if err != nil || verify(raw, &flow) != nil || time.Now().Unix() >= flow.ExpiresAt {
		fail(http.StatusBadRequest, "Your sign-in attempt expired. Try again.")
		return
	}
	if c.Query("state") == "" || !hmac.Equal([]byte(c.Query("state")), []byte(flow.State)) {
		fail(http.StatusBadRequest, "Your sign-in attempt didn't match. Try again.")
		return
	}
	if e := c.Query("error"); e != "" {
		fail(http.StatusUnauthorized, "Google didn't sign you in ("+e+").")
		return
	}

	g, err := googleProvider(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	token, err := g.oauth.Exchange(ctx, c.Query("code"), oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		slog.Warn("google code exchange failed", "error", err)
		fail(http.StatusUnauthorized, "Google didn't accept the sign-in. Try again.")
		return
	}
	rawID, _ := token.Extra("id_token").(string)
	idToken, err := g.verifier.Verify(ctx, rawID)
	if err != nil || !hmac.Equal([]byte(idToken.Nonce), []byte(flow.Nonce)) {
		slog.Warn("google id token rejected", "error", err)
		fail(http.StatusUnauthorized, "Google's response couldn't be verified. Try again.")
		return
	}
	var claims googleClaims
	if err := idToken.Claims(&claims); err != nil || claims.Email == "" || !claims.EmailVerified {
		fail(http.StatusForbidden, "Your Google account has no verified email address.")
		return
	}
	email := strings.ToLower(claims.Email)
	ok, err := service.IsAdmin(ctx, email)
	if err != nil {
		renderError(c, err)
		return
	}
	if !ok {
		slog.Warn("admin sign-in refused", "email", email)
		fail(http.StatusForbidden, email+" isn't an admin. Ask an existing admin to add you.")
		return
	}

	service.RecordProfile(ctx, email, claims.GivenName, claims.FamilyName, claims.Picture)
	name := strings.TrimSpace(claims.GivenName + " " + claims.FamilyName)
	value, err := sign(sessionClaims{Email: email, Name: name, ExpiresAt: time.Now().Add(sessionTTL).Unix()})
	if err != nil {
		renderError(c, err)
		return
	}
	setCookie(c, sessionCookie, value, sessionTTL)
	c.Set(adminKey, email)
	audit(c, model.AdminActionSignIn, "")
	c.Redirect(http.StatusSeeOther, link(flow.Next))
}

func SignOut(c *gin.Context) {
	clearCookie(c, sessionCookie)
	if !config.SignInEnabled() {
		c.Redirect(http.StatusSeeOther, link("/"))
		return
	}
	c.Redirect(http.StatusSeeOther, link("/auth/sign-in"))
}

func audit(c *gin.Context, action model.AdminAction, target string) {
	service.Audit(c.Request.Context(), currentAdmin(c), action, target, c.ClientIP(), c.Request.UserAgent())
}
