package gateway

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestConsumerAuthRequiresNestedIDsAndHidesSecrets(t *testing.T) {
	id := newCreateID("consumers", t.Name())
	for kind, spec := range credentials {
		path := "/consumers/" + id + "/" + kind
		for _, invalid := range []string{"/" + kind, path + "/alias", "/services/" + id + "/" + kind} {
			if _, ok := matchRead("GET", invalid); ok {
				t.Fatalf("accepted %s", invalid)
			}
		}
		if _, ok := matchRead("GET", path+"/"+id); !ok {
			t.Fatal(kind)
		}
		for k, check := range spec.fields {
			if !privateField(k) {
				continue
			}
			for _, invalid := range []any{nil, "", "  ", "***", "[REDACTED]", "•••"} {
				if check(invalid) {
					t.Fatalf("%s accepts masked or empty %s", kind, k)
				}
			}
			before := writeObject{"id": id, k: "synthetic-before"}
			op := writeOperation{kind: kind, method: "PATCH", body: writeObject{k: "synthetic-after"}}
			diff := writePlan{before: before}.diff(op)
			if len(diff) != 1 || diff[0]["before"] != "[REDACTED]" || diff[0]["after"] != "[REDACTED]" {
				t.Fatalf("unsafe %s preview", kind)
			}
			for _, obj := range []writeObject{readEntity(kind, before), writeProject(kind, before)} {
				if obj["id"] != id || obj[k] != nil {
					t.Fatalf("unsafe %s response", kind)
				}
			}
		}
	}
}

func TestOAuthProvisionKeyRequiresInputAndNeverReturns(t *testing.T) {
	op := writeOperation{kind: "plugins", method: "POST", body: writeObject{"name": "oauth2"}}
	if op.validate(nil) {
		t.Fatal("implicit provisioning enabled")
	}
	op.body["config"] = writeObject{"provision_key": strings.Repeat("x", 32)}
	if !op.validate(nil) {
		t.Fatal("explicit provisioning rejected")
	}
	output, err := json.Marshal([]any{readEntity("plugins", op.body), writeProject("plugins", op.body), writePlan{}.diff(op)})
	if err != nil || bytes.Contains(output, []byte(strings.Repeat("x", 32))) {
		t.Fatal("unsafe provision key projection")
	}
}
