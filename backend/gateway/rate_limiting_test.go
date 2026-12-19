package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestRateLimitingReopensAndPatchesOnlyLimit(t *testing.T) {
	for _, policy := range []string{"local", "cluster"} {
		t.Run(policy, func(t *testing.T) {
			old, _ := writeDecode([]byte(fmt.Sprintf(`{"id":"p1","name":"rate-limiting","config":{"minute":60,"policy":%q,"limit_by":"header","header_name":"X-Client","path":"/private","error_code":456,"error_message":"custom","sync_rate":-1,"redis":{"host":null,"port":6379,"timeout":2000,"database":0,"ssl":false,"ssl_verify":false,"username":null,"password":null,"server_name":null},"redis_port":6379}}`, policy)))
			want := writeProject("plugins", old)["config"].(writeObject)
			if got := readEntity("plugins", old)["config"]; !reflect.DeepEqual(got, want) {
				t.Errorf("reopened config = %v, want %v", got, want)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/schemas/plugins/rate-limiting" {
					fmt.Fprint(w, `{"fields":[{"config":{"type":"record"}}]}`)
					return
				}
				json.NewEncoder(w).Encode(old)
			}))
			defer server.Close()
			body, _ := writeDecode([]byte(`{"config":{"minute":61}}`))
			op := writeOperation{kind: "plugins", method: "PATCH", ref: "p1", body: body}
			plan, err := op.resolve(t.Context(), connector{base: server.URL, origin: server.URL, header: "Authorization", secret: "test-only"})
			want["minute"] = json.Number("61")
			if err != nil || !reflect.DeepEqual(body["config"], want) || len(plan.diff(op)) != 1 {
				t.Fatalf("patch = %v, err = %v", body, err)
			}
		})
	}
}

func TestRateLimitingBlocksCustomOrUnknownRedis(t *testing.T) {
	for _, raw := range []string{`{"redis":{"password":"test"}}`, `{"redis":{"port":6380}}`, `{"redis":{"ssl":true}}`, `{"redis":{"future":null}}`, `{"redis":{"timeout":"2000"}}`, `{"redis":[]}`, `{"redis_host":"custom"}`, `{"policy":"redis"}`} {
		old, _ := writeDecode([]byte(raw))
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"id":"p1","name":"rate-limiting","config":%s}`, raw)
		}))
		body, _ := writeDecode([]byte(`{"config":{"minute":61,"policy":"local"}}`))
		op := writeOperation{kind: "plugins", method: "PATCH", ref: "p1", body: body}
		_, err := op.resolve(t.Context(), connector{base: server.URL, origin: server.URL, header: "Authorization", secret: "test-only"})
		server.Close()
		if err != writeInvalid {
			t.Errorf("accepted existing %s", raw)
		}
		op.body["config"] = old
		if op.validate(writeObject{"name": "rate-limiting"}) {
			t.Errorf("accepted submitted %s", raw)
		}
	}
}
