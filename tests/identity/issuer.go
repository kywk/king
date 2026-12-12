// Local test issuer only. Every valid authorization request signs in automatically.
package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	addr     = "127.0.0.1:19190"
	issuer   = "http://" + addr
	client   = "king-local"
	callback = "https://127.0.0.1:19443/auth/callback"
)

var (
	b64             = base64.RawURLEncoding.Strict()
	verifierPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

type grant struct {
	nonce, challenge, subject string
	expires                   time.Time
}

type provider struct {
	key             *rsa.PrivateKey
	secret, subject string
	mu              sync.Mutex
	codes           map[string]grant
}

func main() {
	secret := os.Getenv("KING_OIDC_CLIENT_SECRET")
	if secret == "" {
		log.Fatal("KING_OIDC_CLIENT_SECRET is required")
	}
	subject := os.Getenv("KING_TEST_SUB")
	switch subject {
	case "":
		subject = "king-admin"
	case "king-admin", "king-denied":
	default:
		log.Fatal("invalid KING_TEST_SUB")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		log.Fatal(err)
	}
	p := &provider{key: key, secret: secret, subject: subject, codes: make(map[string]grant)}
	server := http.Server{Addr: addr, Handler: p.routes(), ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	log.Printf("local test issuer %s (%s)", issuer, subject)
	log.Fatal(server.ListenAndServe())
}

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func (p *provider) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, map[string]any{
			"issuer": issuer, "authorization_endpoint": issuer + "/authorize",
			"token_endpoint": issuer + "/token", "jwks_uri": issuer + "/jwks",
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
			"code_challenge_methods_supported":      []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
			"scopes_supported":                      []string{"openid", "profile"},
		})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "local",
			"n": b64.EncodeToString(p.key.N.Bytes()),
			"e": b64.EncodeToString(big.NewInt(int64(p.key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("GET /authorize", p.authorize)
	mux.HandleFunc("POST /token", p.token)
	return mux
}

func randomValue() string {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(err)
	}
	return b64.EncodeToString(buf[:])
}

func (p *provider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	challenge := q.Get("code_challenge")
	raw, err := b64.DecodeString(challenge)
	if q.Get("client_id") != client || q.Get("redirect_uri") != callback ||
		q.Get("response_type") != "code" || !slices.Contains(strings.Fields(q.Get("scope")), "openid") ||
		q.Get("state") == "" || q.Get("nonce") == "" || q.Get("code_challenge_method") != "S256" ||
		err != nil || len(raw) != sha256.Size || len(challenge) != 43 {
		respond(w, 400, map[string]string{"error": "invalid_request"})
		return
	}
	code := randomValue()
	now := time.Now()
	p.mu.Lock()
	for id, g := range p.codes {
		if !now.Before(g.expires) {
			delete(p.codes, id)
		}
	}
	p.codes[code] = grant{q.Get("nonce"), challenge, p.subject, now.Add(time.Minute)}
	p.mu.Unlock()

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", callback+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode())
	w.WriteHeader(http.StatusFound)
}

func (p *provider) token(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if r.ParseForm() != nil || r.PostForm.Get("grant_type") != "authorization_code" {
		respond(w, 400, map[string]string{"error": "invalid_request"})
		return
	}
	form := r.PostForm
	id, secret, basic := r.BasicAuth()
	if basic {
		secret, _ = url.QueryUnescape(secret)
	} else {
		id, secret = form.Get("client_id"), form.Get("client_secret")
	}
	if id != client || subtle.ConstantTimeCompare([]byte(secret), []byte(p.secret)) != 1 {
		respond(w, 401, map[string]string{"error": "invalid_client"})
		return
	}

	code := form.Get("code")
	p.mu.Lock()
	g, ok := p.codes[code]
	delete(p.codes, code)
	p.mu.Unlock()
	now := time.Now()
	verifier := form.Get("code_verifier")
	hash := sha256.Sum256([]byte(verifier))
	if !ok || !now.Before(g.expires) || form.Get("redirect_uri") != callback ||
		!verifierPattern.MatchString(verifier) || b64.EncodeToString(hash[:]) != g.challenge {
		respond(w, 400, map[string]string{"error": "invalid_grant"})
		return
	}

	claims, _ := json.Marshal(map[string]any{
		"iss": issuer, "sub": g.subject, "name": g.subject, "aud": client, "nonce": g.nonce,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	})
	header := b64.EncodeToString([]byte(`{"alg":"RS256","kid":"local","typ":"JWT"}`))
	unsigned := header + "." + b64.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, digest[:])
	if err != nil {
		respond(w, 500, map[string]string{"error": "server_error"})
		return
	}
	respond(w, 200, map[string]any{
		"id_token":     unsigned + "." + b64.EncodeToString(signature),
		"access_token": randomValue(), "token_type": "Bearer", "expires_in": 300,
	})
}
