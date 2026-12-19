package gateway

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPluginAbsentChecksLaterScopesAndRejectsCycles(t *testing.T) {
	for _, tc := range []struct {
		last string
		want error
	}{
		{`{"data":[{"name":"cors","route":{"id":"r1"}}]}`, writeConflict},
		{`{"data":[{"name":"cors","service":{"id":"r1"}}]}`, nil},
		{`{"data":[],"offset":"a+b="}`, writeUpstream},
		{`{"data":[{"name":"cors","route":{}}]}`, writeUpstream},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/plugins" {
				t.Error(r.URL)
			}
			if r.URL.Query().Get("offset") == "a+b=" {
				fmt.Fprint(w, tc.last)
				return
			}
			fmt.Fprint(w, `{"data":[{"name":"cors"}],"offset":"a+b=","next":"https://invalid.example"}`)
		}))
		op := writeOperation{body: writeObject{"route": writeObject{"id": "r1"}}}
		err := op.pluginAbsent(context.Background(), connector{header: "Authorization", base: s.URL, origin: s.URL, secret: "fixture"}, "/plugins", "cors")
		s.Close()
		if err != tc.want {
			t.Errorf("%s: got %v want %v", tc.last, err, tc.want)
		}
	}
}

func TestPluginReleaseRequiresVerifiedMetadataAndSafeConfig(t *testing.T) {
	for _, spec := range credentials {
		if releasedVersion(writeObject{spec.plugin: writeObject{"version": "3.9.6"}}, spec.plugin) || releasedConsumer(spec.plugin) {
			t.Fatal(spec.plugin)
		}
	}
	for name, r := range pluginReleases {
		if !releasedVersion(writeObject{name: writeObject{"version": OSSPluginVersion}}, name) ||
			releasedVersion(writeObject{name: true}, name) || releasedVersion(writeObject{name: writeObject{"version": "3.9.6"}}, name) ||
			releasedSchema(name, writeObject{"fields": []any{writeObject{"config": writeObject{}}}}) {
			t.Fatal(name)
		}
		if !releasedSettings(name, nil) || releasedSettings(name, writeObject{"config": writeObject{"unknown": "value"}}) || len(r.fields) == 0 {
			t.Fatal(name)
		}
	}
	if releasedConsumer("bot-detection") || !releasedConsumer("correlation-id") || !releasedConsumer("request-size-limiting") {
		t.Fatal("consumer scope")
	}
	for _, raw := range []string{
		`{"name":"bot-detection","config":{"deny":["(.*)+"]}}`,
		`{"name":"correlation-id","config":{"header_name":"Authorization"}}`,
		`{"name":"request-size-limiting","config":{"allowed_payload_size":0}}`,
		`{"name":"pre-function","config":{}}`,
		`{"name":"http-log","config":{}}`,
	} {
		body, ok := writeDecode([]byte(raw))
		op := writeOperation{kind: "plugins", method: "POST", body: body}
		if !ok || op.validate(nil) {
			t.Error(raw)
		}
	}
}
