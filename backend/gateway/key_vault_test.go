package gateway

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"king/backend/store"
)

func TestSecretMaterialIsValidatedAndNeverProjected(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(jose.JSONWebKey{Key: key, KeyID: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := x509.MarshalPKIXPublicKey(key.Public())
	priv, _ := x509.MarshalPKCS8PrivateKey(key)
	pair := writeObject{"public_key": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})), "private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: priv}))}
	for field, material := range (writeObject{"jwk": string(raw), "pem": pair}) {
		body := writeObject{"kid": "fixture", field: material}
		op := writeOperation{method: "POST", kind: "keys", body: body}
		if !op.validate(nil) {
			t.Fatal(field)
		}
		row := readEntity("keys", body)
		if row["private_present"] != true {
			t.Fatal("missing private presence flag")
		}
		data, _ := json.Marshal([]any{row, writeProject("keys", body), writePlan{}.diff(op), writePlan{before: body}.diff(writeOperation{kind: "keys", method: "DELETE"})})
		j, _ := writeDecode(raw)
		if strings.Contains(string(data), j["d"].(string)) || strings.Contains(string(data), "-----BEGIN") || !strings.Contains(string(data), "[REDACTED]") {
			t.Fatal("unsafe projection")
		}
		patch := writeOperation{method: "PATCH", kind: "keys", body: writeObject{"set": nil}}
		if !patch.validate(body) || len(patch.body) != 1 {
			t.Fatal("unlink must preserve material")
		}
	}
	for _, body := range []writeObject{
		{"kid": "other", "jwk": string(raw)}, {"kid": "fixture", "jwk": "[REDACTED]"}, {"kid": "fixture", "pem": pair, "jwk": string(raw)},
		{"kid": "fixture", "pem": writeObject{"private_key": "****", "public_key": pair["public_key"]}},
	} {
		if (writeOperation{kind: "keys", method: "POST", body: body}).validate(nil) {
			t.Fatal("accepted invalid material")
		}
	}
}

func TestSecretImpactAndVaultProbe(t *testing.T) {
	t.Setenv("KING_DEMO_ENVIRONMENTS", "dev")
	fixture := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("synthetic")})
	member := writeObject{"id": "member", "kid": "demo", "pem": writeObject{"private_key": string(fixture)}}
	linked := writeObject{"id": member["id"], "kid": member["kid"], "pem": member["pem"], "set": writeObject{"id": "team"}}
	admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `{"version":"3.9.5","configuration":{"database":"postgres"}}`)
		case "/keys/member":
			if r.Method == "PATCH" {
				var patch writeObject
				json.NewDecoder(r.Body).Decode(&patch)
				if v, ok := patch["set"]; !ok || v != nil || len(patch) != 1 {
					t.Error("expected only set removal")
				}
				json.NewEncoder(w).Encode(member)
				return
			}
			json.NewEncoder(w).Encode(linked)
		case "/key-sets/team":
			fmt.Fprint(w, `{"id":"team","name":"group"}`)
		case "/vaults/sample":
			fmt.Fprint(w, `{"id":"sample","prefix":"fixture","name":"env","config":{"prefix":"KING_T17_"}}`)
		case "/plugins":
			fmt.Fprint(w, `{"data":[{"id":"plugin","config":{"token":"{vault://fixture/sample}"}}]}`)
		case "/keys":
			json.NewEncoder(w).Encode(writeObject{"data": []writeObject{linked}})
		case "/king-demo/vault/fixture":
			fmt.Fprint(w, `{"resolved":true,"value":"synthetic-value"}`)
		case "/king-demo/vault/missing":
			w.WriteHeader(404)
			fmt.Fprint(w, `{"message":"synthetic-value"}`)
		default:
			fmt.Fprint(w, `{"data":[]}`)
		}
	}))
	defer admin.Close()
	t.Setenv("KING_SECRET_SAMPLE", "test-only")
	target := store.TargetAccess{Environment: store.Environment{Slug: "dev"}, BaseURL: admin.URL, SecretRef: "KING_SECRET_SAMPLE"}
	c, err := newConnector(target)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := NewWritePolicy("dev", "dev:keys")
	if err != nil {
		t.Fatal(err)
	}
	db := &writeTestDB{target: target}
	send := func(method, path, body, proof string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/api/environments/dev/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if proof != "" {
			r.Header.Set("X-King-Preview", proof)
		}
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", "fixture")
		policy.Write(w, r, nil, target, db, []byte("fixture"))
		if w.Code != status || strings.Contains(w.Body.String(), "-----BEGIN") {
			t.Fatalf("unexpected status %d or material leaked", w.Code)
		}
		obj, _ := writeDecode(w.Body.Bytes())
		id, _ := obj["previewId"].(string)
		return id
	}
	send("PATCH", "admin/keys/member", `{"set":null}`, "", 428)
	proof := send("POST", "previews", `{"method":"PATCH","path":"/keys/member","body":{"set":null}}`, "", 200)
	send("PATCH", "admin/keys/member", `{"set":null}`, proof, 200)
	if db.outcome != "succeeded" {
		t.Fatal("missing successful audit")
	}
	for _, tc := range []struct{ kind, id, ref string }{{"key-sets", "team", "keys/member"}, {"vaults", "sample", "plugins/plugin"}} {
		op := writeOperation{method: "DELETE", kind: tc.kind, ref: tc.id}
		p, err := op.resolve(context.Background(), c)
		if err != nil || p.scope["blocked"] != true || fmt.Sprint(p.scope["references"]) != "["+tc.ref+"]" {
			t.Fatalf("missing %s impact: %v", tc.kind, err)
		}
	}
	duplicate := writeOperation{method: "PATCH", kind: "keys", body: writeObject{"kid": "demo", "set": writeObject{"id": "team"}}}
	if duplicate.resolveSecret(context.Background(), c, &writePlan{scope: writeObject{}}) != writeInvalid {
		t.Fatal("duplicate kid")
	}
	for prefix, status := range map[string]int{"fixture": 200, "missing": 404} {
		w := httptest.NewRecorder()
		Read(w, httptest.NewRequest("GET", "/api/environments/dev/admin/king-demo/vault/"+prefix, nil), target)
		if w.Code != status || strings.Contains(w.Body.String(), "synthetic-value") {
			t.Fatal("unsafe probe response")
		}
	}
}
