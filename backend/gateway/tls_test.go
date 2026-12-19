package gateway

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"king/backend/store"
)

func TestTLSPreviewRotationAndReferences(t *testing.T) {
	var ca *x509.Certificate
	var signer *ecdsa.PrivateKey
	issue := func(host string) writeObject {
		t.Helper()
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		cert := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), BasicConstraintsValid: true, IsCA: host == ""}
		if cert.IsCA {
			ca, signer = cert, key
		} else {
			cert.DNSNames = []string{host}
		}
		der, err := x509.CreateCertificate(rand.Reader, cert, ca, &key.PublicKey, signer)
		if err != nil {
			t.Fatal(err)
		}
		body := writeObject{"cert": string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
		if !cert.IsCA {
			raw, err := x509.MarshalECPrivateKey(key)
			if err != nil {
				t.Fatal(err)
			}
			body["key"] = string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: raw}))
		}
		return body
	}
	var mu sync.Mutex
	entities := map[string]writeObject{}
	admin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		path := r.URL.Path
		if path == "/schemas/upstreams" {
			fmt.Fprint(w, `{"fields":[{"name":{}}]}`)
			return
		}
		if path == "/" {
			fmt.Fprint(w, `{"version":"3.9.5","configuration":{"database":"postgres"}}`)
			return
		}
		if r.Method == "GET" && strings.Count(path, "/") == 1 {
			rows := []writeObject{}
			for k, v := range entities {
				if strings.HasPrefix(k, path+"/") {
					rows = append(rows, v)
				}
			}
			json.NewEncoder(w).Encode(writeObject{"data": rows})
			return
		}
		if r.Method == "POST" {
			var obj writeObject
			json.NewDecoder(r.Body).Decode(&obj)
			if obj["id"] == nil {
				obj["id"] = obj["name"]
			}
			path += "/" + obj["id"].(string)
			entities[path] = obj
		}
		row := entities[path]
		if row == nil {
			w.WriteHeader(404)
			fmt.Fprint(w, "{}")
			return
		}
		if r.Method == "PATCH" {
			var patch writeObject
			json.NewDecoder(r.Body).Decode(&patch)
			for k, v := range patch {
				row[k] = v
			}
		}
		if r.Method == "DELETE" {
			delete(entities, path)
			w.WriteHeader(204)
			return
		}
		json.NewEncoder(w).Encode(row)
	}))
	defer admin.Close()
	t.Setenv("KING_SECRET_TLS_TEST", "test-only")
	target := store.TargetAccess{Environment: store.Environment{Slug: "dev"}, BaseURL: admin.URL, SecretRef: "KING_SECRET_TLS_TEST"}
	db := &writeTestDB{target: target}
	policy, err := NewWritePolicy("dev", "")
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, path string, body writeObject, proof writeObject, status int) writeObject {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			json.NewEncoder(&buf).Encode(body)
		}
		r := httptest.NewRequest(method, "/api/environments/dev"+path, &buf)
		r.Header.Set("Content-Type", "application/json")
		if proof != nil {
			r.Header.Set("X-King-Preview", proof["previewId"].(string))
			if method == "DELETE" {
				r.Header.Set("X-King-Delete-Target", proof["deleteTarget"].(string))
			}
		}
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", "test")
		if method == "GET" {
			Read(w, r, target)
		} else {
			policy.Write(w, r, nil, target, db, []byte("test"))
		}
		if w.Code != status || strings.Contains(w.Body.String(), "-----BEGIN") {
			t.Fatalf("%s %s: expected %d, got %d or PEM leaked", method, path, status, w.Code)
		}
		out, _ := writeDecode(w.Body.Bytes())
		return out
	}
	change := func(method, path string, body writeObject, status int) writeObject {
		t.Helper()
		req := writeObject{"method": method, "path": path}
		if body != nil {
			req["body"] = body
		}
		if status == 400 {
			return send("POST", "/previews", req, nil, status)
		}
		proof := send("POST", "/previews", req, nil, 200)
		if status == 409 {
			impact := proof["tlsImpact"].(writeObject)
			if impact["blocked"] != true {
				t.Fatal("delete preview should block")
			}
			want := []string{"services/", " svc"}
			if strings.HasPrefix(path, "/certificates/") {
				want = append(want, "snis/", "upstreams/", " pool")
			}
			for _, ref := range want {
				if !strings.Contains(fmt.Sprint(impact["references"]), ref) {
					t.Fatalf("missing %s", ref)
				}
			}
		}
		return send(method, "/admin"+path, body, proof, status)
	}
	root := issue("")
	send("POST", "/previews", writeObject{"method": "POST", "path": "/ca_certificates", "body": root}, nil, 403)
	policy, err = NewWritePolicy("dev", "dev:certificates,dev:ca_certificates,dev:snis,dev:services,dev:upstreams")
	if err != nil {
		t.Fatal(err)
	}
	caID := change("POST", "/ca_certificates", root, 200)["id"].(string)
	first, second := issue("a.test"), issue("b.test")
	send("POST", "/admin/certificates", first, nil, 428)
	create := func(host string, body writeObject) string {
		id := change("POST", "/certificates", body, 200)["id"].(string)
		change("POST", "/snis", writeObject{"name": host, "certificate": writeObject{"id": id}}, 200)
		return "/certificates/" + id
	}
	path := create("a.test", first)
	create("b.test", second)
	send("GET", "/admin/certificates", nil, nil, 200)
	for resource, source := range map[string]writeObject{path: first, "/ca_certificates/" + caID: root} {
		detail := send("GET", "/admin"+resource, nil, nil, 200)
		info, _ := detail["certificate_info"].(writeObject)
		if info["sha256"] != tlsMetadata(source["cert"])["sha256"] {
			t.Fatalf("wrong certificate fingerprint for %s", resource)
		}
	}
	proxy := httptest.NewUnstartedServer(http.NotFoundHandler())
	proxy.TLS = &tls.Config{GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		mu.Lock()
		defer mu.Unlock()
		for _, row := range entities {
			if row["name"] == hello.ServerName {
				obj := entities["/certificates/"+writeRef(row, "certificate")]
				pair, err := tls.X509KeyPair([]byte(obj["cert"].(string)), []byte(obj["key"].(string)))
				return &pair, err
			}
		}
		return nil, fmt.Errorf("unknown SNI")
	}}
	proxy.StartTLS()
	defer proxy.Close()
	handshake := func(host string, expected writeObject) {
		t.Helper()
		roots := x509.NewCertPool()
		mu.Lock()
		if row := entities["/ca_certificates/"+caID]; row != nil {
			roots.AddCert(tlsLeaf(row["cert"]))
		}
		mu.Unlock()
		conn, err := tls.Dial("tcp", proxy.Listener.Addr().String(), &tls.Config{RootCAs: roots, ServerName: host})
		if err != nil {
			var untrusted x509.UnknownAuthorityError
			if expected != nil || !errors.As(err, &untrusted) {
				t.Fatal(err)
			}
			return
		}
		defer conn.Close()
		if expected == nil || !conn.ConnectionState().PeerCertificates[0].Equal(tlsLeaf(expected["cert"])) {
			t.Fatal("unexpected peer certificate")
		}
	}
	handshake("a.test", first)
	handshake("b.test", second)
	change("PATCH", path, writeObject{"cert": first["cert"], "key": second["key"]}, 400)
	change("PATCH", path, second, 400)
	change("PATCH", path, writeObject{"tags": []any{"keep"}}, 200)
	handshake("a.test", first)
	rotated := issue("a.test")
	change("PATCH", path, rotated, 200)
	client := writeObject{"id": strings.TrimPrefix(path, "/certificates/")}
	service := send("POST", "/admin/services", writeObject{"name": "svc", "protocol": "https", "host": "pool", "client_certificate": client, "ca_certificates": []string{caID}}, nil, 200)
	pool := send("POST", "/admin/upstreams", writeObject{"name": "pool", "client_certificate": client, "healthchecks": writeObject{}}, nil, 200)
	for kind, row := range map[string]writeObject{"services": service, "upstreams": pool} {
		url := "/admin/" + kind + "/" + row["id"].(string)
		send("PATCH", url, writeObject{"client_certificate": writeObject{"id": client["id"], "key": "hidden"}}, nil, 400)
		send("PATCH", url, writeObject{"client_certificate": writeObject{"id": "00000000-0000-4000-8000-000000000001"}}, nil, 404)
		send("PATCH", url, writeObject{"tags": []string{"keep"}}, nil, 200)
		got := send("GET", url, nil, nil, 200)
		if writeRef(got, "client_certificate") != client["id"] || got["king_read_only"] == true {
			t.Fatalf("lost %s certificate reference", kind)
		}
	}
	change("DELETE", path, nil, 409)
	change("DELETE", "/ca_certificates/"+caID, nil, 409)
	// Discard the blocked preview in the single-slot test store.
	db.saved = nil
	send("DELETE", "/admin/services/"+service["id"].(string), nil, nil, 204)
	handshake("a.test", rotated)
	handshake("b.test", second)
	change("DELETE", "/ca_certificates/"+caID, nil, 204)
	handshake("a.test", nil)
}
