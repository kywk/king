package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCodeRequiresPKCEAndSignsNonceOnce(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := provider{key: key, secret: randomValue(), subject: "king-admin", codes: make(map[string]grant)}
	handler := p.routes()
	verifier := randomValue()
	hash := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id": {client}, "redirect_uri": {callback}, "response_type": {"code"},
		"scope": {"openid profile"}, "state": {"a+b"}, "nonce": {randomValue()},
		"code_challenge_method": {"S256"}, "code_challenge": {b64.EncodeToString(hash[:])},
	}
	authorize := func() string {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/authorize?"+q.Encode(), nil))
		u, err := url.Parse(w.Header().Get("Location"))
		if err != nil || w.Code != 302 || u.Query().Get("state") != q.Get("state") || u.Query().Get("code") == "" {
			t.Fatal("missing authorization callback or incorrect state")
		}
		return u.Query().Get("code")
	}
	exchange := func(code, v string, status int) string {
		t.Helper()
		form := url.Values{"grant_type": {"authorization_code"}, "redirect_uri": {callback}, "code": {code}, "code_verifier": {v}}
		r := httptest.NewRequest("POST", "/token", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.SetBasicAuth(client, p.secret)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		var body map[string]any
		if w.Code != status || json.Unmarshal(w.Body.Bytes(), &body) != nil || (status == 400 && body["error"] != "invalid_grant") {
			t.Fatalf("unexpected token response (HTTP %d, expected %d)", w.Code, status)
		}
		token, _ := body["id_token"].(string)
		return token
	}
	exchange(authorize(), randomValue(), 400)
	code := authorize()
	parts := strings.Split(exchange(code, verifier, 200), ".")
	exchange(code, verifier, 400)
	if len(parts) != 3 {
		t.Fatal("missing signed ID token")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	sig, err := b64.DecodeString(parts[2])
	if err != nil || rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], sig) != nil {
		t.Fatal("invalid signature")
	}
	payload, err := b64.DecodeString(parts[1])
	var claims map[string]any
	if err != nil || json.Unmarshal(payload, &claims) != nil || claims["nonce"] != q.Get("nonce") || claims["sub"] != p.subject {
		t.Fatal("incorrect identity or nonce")
	}
}
