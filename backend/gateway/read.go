package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"

	"king/backend/store"
)

var (
	readSlug   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	readName   = regexp.MustCompile(`^[a-zA-Z0-9_~-][a-zA-Z0-9_.~-]{0,254}$`)
	readSize   = regexp.MustCompile(`^([1-9][0-9]{0,2}|1000)$`)
	readOffset = regexp.MustCompile(`^[a-zA-Z0-9_+/=-]+$`)
	readTags   = regexp.MustCompile(`^[a-zA-Z0-9_.:-]+([,/][a-zA-Z0-9_.:-]+)*$`)
)

type readOperation struct {
	path, resource, plugin string
	list, validate         bool
}

func matchRead(method, path string) (readOperation, bool) {
	op := readOperation{path: path}
	if vaultProbe.MatchString(path) || path == "/" || path == "/status" || path == "/king-demo/info" {
		return op, method == "GET"
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for _, p := range parts {
		if !readName.MatchString(p) {
			return op, false
		}
	}
	if len(parts) == 3 && parts[0] == "schemas" {
		if parts[2] == "validate" && method == "POST" {
			op.validate = true
			op.resource = parts[1]
			return op, trafficKind(parts[1]) || parts[1] == "services" || parts[1] == "routes" || parts[1] == "consumers" || parts[1] == "plugins"
		}
		op.plugin = parts[2]
		return op, method == "GET" && parts[1] == "plugins"
	}
	if method != "GET" {
		return op, false
	}
	if parts[0] == groupKind {
		return groupRead(op, parts)
	}
	if parts[0] == "upstreams" {
		return trafficRead(op, parts)
	}
	op.resource = parts[0]
	if len(parts) == 3 || len(parts) == 4 {
		if credentialPath(parts) {
			op.resource = parts[2]
			op.list = len(parts) == 3
			return op, true
		}
		parent := parts[0]
		op.resource = parts[2]
		if !(parent == "services" && op.resource == "routes" ||
			(parent == "services" || parent == "routes" || parent == "consumers") && op.resource == "plugins") {
			return op, false
		}
	} else if len(parts) > 2 {
		return op, false
	}
	op.list = len(parts)%2 == 1
	return op, secretKind(op.resource) || tlsKind(op.resource) || op.resource == "consumers" || op.resource == "services" || op.resource == "routes" || op.resource == "plugins"
}

func validReadOffset(s string) bool {
	return len(s) <= 4096 && readOffset.MatchString(s)
}

func readQuery(raw string) (url.Values, bool) {
	q, err := url.ParseQuery(raw)
	if err != nil {
		return nil, false
	}
	for k, v := range q {
		if len(v) != 1 {
			return nil, false
		}
		switch k {
		case "size":
			if !readSize.MatchString(v[0]) {
				return nil, false
			}
		case "offset":
			if !validReadOffset(v[0]) {
				return nil, false
			}
		case "tags":
			if len(v[0]) > 1024 || !readTags.MatchString(v[0]) {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return q, true
}

type readObject = map[string]any

// Read handles an authorized environment request. The caller checks CSRF for validation.
func Read(w http.ResponseWriter, r *http.Request, target store.TargetAccess) {
	WritePolicy{}.Read(w, r, target)
}

func (p WritePolicy) Read(w http.ResponseWriter, r *http.Request, target store.TargetAccess) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, code string) {
		writeReadError(w, status, code, nil)
	}
	prefix := target.Prefix() + "/admin"
	path, found := strings.CutPrefix(r.URL.Path, prefix)
	if !found || !readSlug.MatchString(target.Slug) || (path != "" && !strings.HasPrefix(path, "/")) ||
		r.URL.IsAbs() || r.URL.Host != "" || r.URL.EscapedPath() != r.URL.Path ||
		r.Header.Values("X-HTTP-Method-Override") != nil || r.Header.Values("X-Method-Override") != nil || r.Header.Values("X-HTTP-Method") != nil {
		fail(400, "INVALID_REQUEST")
		return
	}
	if path == "" {
		path = "/"
	}
	op, allowed := matchRead(r.Method, path)
	if !target.Allows(op.resource) {
		fail(403, "FORBIDDEN")
		return
	}
	demo := DemoEnabled(target.Environment)
	if !allowed || !demo && (strings.HasPrefix(path, "/king-demo/") || op.plugin == "king-demo") {
		fail(404, "NOT_FOUND")
		return
	}
	q, ok := readQuery(r.URL.RawQuery)
	if !ok || !op.list && (r.URL.RawQuery != "" || r.URL.ForceQuery) {
		fail(400, "INVALID_REQUEST")
		return
	}
	var body []byte
	if op.validate {
		typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || typ != "application/json" || r.Header.Get("Content-Encoding") != "" {
			fail(415, "INVALID_REQUEST")
			return
		}
		body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		body = bytes.TrimSpace(body)
		if err != nil || !json.Valid(body) || body[0] != '{' {
			fail(400, "INVALID_REQUEST")
			return
		}
		if !demo && op.resource == "plugins" {
			payload, ok := writeDecode(body)
			if !ok || payload["name"] == "king-demo" {
				fail(400, "INVALID_REQUEST")
				return
			}
		}
		if trafficKind(op.resource) && !validTrafficValidation(op.resource, body) {
			fail(400, "INVALID_REQUEST")
			return
		}
	} else if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		fail(400, "INVALID_REQUEST")
		return
	}

	client, err := newConnector(target)
	if err != nil {
		fail(502, "UPSTREAM_ERROR")
		return
	}
	if isGroup(op.resource) && !p.groupReadAllowed(r.Context(), client, target, op.resource) {
		fail(403, "FORBIDDEN")
		return
	}
	fetch := func(method, endpoint string, body []byte) (readObject, int) {
		resp, failure := client.do(r.Context(), method, endpoint, body, "")
		if failure != nil {
			fail(failure.status, failure.code)
			return nil, 0
		}
		defer resp.Body.Close()
		status := resp.StatusCode
		if status >= 300 && status < 400 || status >= 500 {
			if status == 504 {
				fail(504, "UPSTREAM_TIMEOUT")
			} else {
				fail(502, "UPSTREAM_ERROR")
			}
			return nil, 0
		}
		var obj readObject
		if !(status == 204 && op.validate) {
			data, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
			if os.IsTimeout(err) {
				fail(504, "UPSTREAM_TIMEOUT")
				return nil, 0
			}
			if err != nil || len(data) > 8<<20 || json.Unmarshal(data, &obj) != nil || obj == nil {
				if status < 400 {
					fail(502, "UPSTREAM_ERROR")
					return nil, 0
				}
				obj = nil
			}
		}
		if status >= 400 {
			code := "INVALID_REQUEST"
			if status == 404 && op.resource == "consumers" && !op.list {
				row, err := client.consumerByCustomID(r.Context(), path)
				if err != nil {
					fail(502, "UPSTREAM_ERROR")
					return nil, 0
				}
				if row != nil {
					return row, 200
				}
			}
			if status == 404 {
				code = "NOT_FOUND"
			}
			details := readErrorDetails(obj)
			if credentials[op.resource].plugin != "" || tlsKind(op.resource) || secretKind(op.resource) || vaultProbe.MatchString(op.path) || !readSafe(details, client.secret, client.origin) {
				details = nil
			}
			writeReadError(w, status, code, details)
			return nil, 0
		}
		return obj, status
	}
	if op.path == "/plugins/enabled" {
		// Use the same loaded-plugin inventory as schema requests.
		path = "/"
	}
	if op.plugin != "" {
		root, status := fetch("GET", "/", nil)
		if status == 0 {
			return
		}
		plugins, _ := root["plugins"].(readObject)
		if !readPluginLoaded(plugins["available_on_server"], op.plugin) {
			fail(404, "NOT_FOUND")
			return
		}
	}
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	obj, status := fetch(r.Method, path, body)
	if status == 0 {
		return
	}
	if status == 204 {
		w.WriteHeader(status)
		return
	}
	if !demo && !op.excludeDemo(obj) {
		fail(404, "NOT_FOUND")
		return
	}
	result := op.project(obj, client.endpoint(op.path), prefix)
	if result == nil || !readSafe(result, client.secret, client.origin) {
		fail(502, "UPSTREAM_ERROR")
		return
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(result)
}
