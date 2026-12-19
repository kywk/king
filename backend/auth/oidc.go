package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"king/backend/store"
)

type Config struct {
	CanGovern                              func(context.Context, []byte, string) bool
	GroupLogin                             func(context.Context, string, string, []byte, string, time.Time, []string) error
	Origin, Issuer, ClientID, ClientSecret string
	Key                                    []byte
	Local                                  bool
	LoginTTL, SessionTTL, IdleTTL          time.Duration
	Gateway                                func(http.ResponseWriter, *http.Request, []byte, store.TargetAccess)
	Capabilities                           func(store.Environment) []string
}

type handler struct {
	Config
	db       repository
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	seal     cipher.AEAD
}

var client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func trustedURL(raw string, local bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.Contains(raw, "#") {
		return false
	}
	return u.Scheme == "https" || local && u.Scheme == "http" && (net.ParseIP(u.Hostname()).IsLoopback() || u.Hostname() == "localhost")
}

func New(ctx context.Context, db *store.Store, c Config) (http.Handler, error) {
	origin, err := url.Parse(c.Origin)
	if err != nil || !trustedURL(c.Origin, false) || c.Origin != "https://"+origin.Host ||
		!trustedURL(c.Issuer, c.Local) || strings.Contains(c.Issuer, "?") ||
		c.ClientID == "" || c.ClientSecret == "" || len(c.Key) != 32 || db == nil ||
		c.LoginTTL <= 0 || c.SessionTTL <= 0 || c.IdleTTL <= 0 {
		return nil, errors.New("invalid King authentication configuration")
	}
	ctx = oidc.ClientContext(ctx, client)
	p, err := oidc.NewProvider(ctx, c.Issuer)
	if err != nil {
		return nil, errors.New("OIDC discovery failed")
	}
	ep := p.Endpoint()
	var metadata struct {
		JWKS string `json:"jwks_uri"`
	}
	if p.Claims(&metadata) != nil || !trustedURL(ep.AuthURL, c.Local) || !trustedURL(ep.TokenURL, c.Local) || !trustedURL(metadata.JWKS, c.Local) {
		return nil, errors.New("invalid OIDC endpoints")
	}
	block, err := aes.NewCipher(mac(c.Key, "pkce", ""))
	if err != nil {
		return nil, err
	}
	seal, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &handler{Config: c, db: db, seal: seal,
		oauth:    oauth2.Config{ClientID: c.ClientID, ClientSecret: c.ClientSecret, Endpoint: ep, RedirectURL: c.Origin + "/auth/callback", Scopes: []string{oidc.ScopeOpenID}},
		verifier: p.VerifierContext(ctx, &oidc.Config{ClientID: c.ClientID})}, nil
}

func mac(key []byte, purpose, value string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(purpose + "\x00" + value))
	return h.Sum(nil)
}

const loginCookie = "__Host-king_login"

var workspacePage = regexp.MustCompile(`^/([a-z][a-z0-9-]{0,62})/workspaces/([a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12})/`)
var uiPath = regexp.MustCompile(`^/([a-z][a-z0-9-]{0,62})/(?:upstreams(?:/[a-zA-Z0-9_-]+(?:/targets|/edit)?)?|(?:services|routes)(?:/[a-zA-Z0-9_-]+(?:/routes|/plugins|/edit)?)?|consumers(?:/[a-zA-Z0-9_-]+(?:/plugins|/edit)?)?|plugins(?:/[a-zA-Z0-9_-]+){0,3}|tls|status|king-demo/info)?$`)

var parentQuery = regexp.MustCompile(`^(serviceId|routeId|consumerId)=[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var pluginForm = regexp.MustCompile(`^plugins/(select|[a-zA-Z0-9_-]+/(create|[a-zA-Z0-9_-]+/edit))$`)
var routeForm = regexp.MustCompile(`^routes/(create|[a-zA-Z0-9_-]+/edit)$`)

// Return the environment for authorization, without interpreting query data as a path.
func returnEnvironment(target string) (string, bool) {
	if target == "/" {
		return "", true
	}
	path, query, scoped := strings.Cut(target, "?")
	path = workspacePage.ReplaceAllString(path, "/$1/")
	match := uiPath.FindStringSubmatch(path)
	if match == nil {
		return "", false
	}
	page := strings.TrimPrefix(path, "/"+match[1]+"/")
	if page != "consumers/create" && strings.HasPrefix(strings.ToLower(page), "consumers/create/") {
		return "", false
	}
	if scoped {
		parent := parentQuery.FindStringSubmatch(query)
		if parent == nil || !(pluginForm.MatchString(page) || routeForm.MatchString(page) && parent[1] == "serviceId") {
			return "", false
		}
		if parent[1] == "consumerId" && page != "plugins/select" && !strings.HasPrefix(page, "plugins/rate-limiting/") {
			return "", false
		}
	}
	return match[1], true
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	path := q.Get("returnTo")
	if path == "" {
		path = "/"
	}
	if _, ok := returnEnvironment(path); err != nil || len(q["returnTo"]) > 1 || !ok {
		fail(w, 400, "INVALID_REQUEST")
		return
	}
	state, nonce, binding, pkce := oauth2.GenerateVerifier(), oauth2.GenerateVerifier(), oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	l := store.Login{
		StateHash:         mac(h.Key, "state", state),
		BrowserBinding:    mac(h.Key, "binding", binding),
		NonceHash:         mac(h.Key, "nonce", nonce),
		ProtectedVerifier: h.seal.Seal(nil, nil, []byte(pkce), []byte(state)),
		ReturnPath:        path,
		ExpiresAt:         time.Now().Add(h.LoginTTL),
	}
	if err := h.db.SaveLogin(r.Context(), l); err != nil {
		storeError(w, err)
		return
	}
	setCookie(w, loginCookie, binding, l.ExpiresAt)
	w.Header().Set("Location", h.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(pkce)))
	w.WriteHeader(302)
}

func (h *handler) callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q, err := url.ParseQuery(r.URL.RawQuery)
	state := q.Get("state")
	binding := cookieValue(r, loginCookie)
	if err != nil || len(q["state"]) != 1 || state == "" || binding == "" {
		loginFailed(w)
		return
	}
	l, err := h.db.TakeLogin(ctx, mac(h.Key, "state", state), mac(h.Key, "binding", binding))
	if err != nil {
		storeError(w, err)
		return
	}
	setCookie(w, loginCookie, "", time.Time{})
	if len(q["code"]) != 1 || q.Get("code") == "" || q.Has("error") || q.Has("iss") && (len(q["iss"]) != 1 || q.Get("iss") != h.Issuer) {
		loginFailed(w)
		return
	}
	pkce, err := h.seal.Open(nil, nil, l.ProtectedVerifier, []byte(state))
	if err != nil {
		loginFailed(w)
		return
	}
	token, err := h.oauth.Exchange(oidc.ClientContext(ctx, client), q.Get("code"), oauth2.VerifierOption(string(pkce)))
	if err != nil {
		loginFailed(w)
		return
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := h.verifier.Verify(ctx, raw)
	if err != nil || id.Issuer != h.Issuer || id.Subject == "" ||
		id.IssuedAt.IsZero() || id.IssuedAt.After(time.Now().Add(time.Minute)) ||
		!hmac.Equal(l.NonceHash, mac(h.Key, "nonce", id.Nonce)) {
		loginFailed(w)
		return
	}
	var claims struct {
		AZP string `json:"azp"`
	}
	if id.Claims(&claims) != nil || (len(id.Audience) > 1 || claims.AZP != "") && claims.AZP != h.ClientID {
		loginFailed(w)
		return
	}
	session := oauth2.GenerateVerifier()
	hash := mac(h.Key, "session", session)
	expires := time.Now().Add(h.SessionTTL)
	if err := h.createSession(ctx, id, hash, expires); err != nil {
		log.Printf("login denied requestId=%s", w.Header().Get("X-Request-Id"))
		storeError(w, err)
		return
	}
	path := "/"
	if slug, ok := returnEnvironment(l.ReturnPath); ok && slug != "" {
		if target, err := h.db.Target(ctx, hash, slug); err == nil {
			workspace := workspacePage.FindStringSubmatch(l.ReturnPath)
			if workspace == nil || target.Granted(workspace[2]) {
				path = l.ReturnPath
			} else {
				path = "/" + slug + "/"
			}
		}
	}
	h.issueSession(w, session, expires)
	w.Header().Set("Location", path)
	w.WriteHeader(302)
}

func loginFailed(w http.ResponseWriter) {
	log.Printf("invalid login requestId=%s", w.Header().Get("X-Request-Id"))
	fail(w, 400, "INVALID_REQUEST")
}
