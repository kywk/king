package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"king/backend/store"
)

type writeObject = map[string]any
type writeError struct {
	status int
	code   string
}

func (e *writeError) Error() string { return e.code }

var (
	writeInvalid      = &writeError{400, "INVALID_REQUEST"}
	writeConflict     = &writeError{409, "PREVIEW_CONFLICT"}
	writeUpstream     = &writeError{502, "UPSTREAM_ERROR"}
	writeConfirmation = &writeError{428, "CONFIRMATION_REQUIRED"}
)

type writeOperation struct {
	method, path, kind, ref, parent, parentRef string
	generatedID, healthAction                  string
	body                                       writeObject
	submitted                                  json.RawMessage
	preview, requirePreview, demoAllowed       bool
}

var writeKinds = []string{groupKind, "iam", "workspaces", "services", "routes", "plugins", "consumers", "upstreams", "targets", "certificates", "ca_certificates", "snis", "keys", "key-sets", "vaults"}

type WritePolicy struct {
	environments []string
	resources    map[string]bool
}

func NewWritePolicy(environments, resources string) (WritePolicy, error) {
	p := WritePolicy{environments: strings.Split(environments, ",")}
	if resources == "" {
		return p, nil
	}
	p.resources = make(map[string]bool)
	for _, entry := range strings.Split(resources, ",") {
		slug, kind, ok := strings.Cut(entry, ":")
		if !ok || !readSlug.MatchString(slug) || !slices.Contains(writeKinds, kind) {
			return WritePolicy{}, errors.New("invalid KING_WRITE_RESOURCES: expected comma-separated environment:resource pairs")
		}
		p.resources[entry] = true
	}
	return p, nil
}

func (p WritePolicy) allows(slug, kind string) bool {
	if !slices.Contains(p.environments, slug) {
		return false
	}
	if p.resources == nil {
		// Keep the original upgrade defaults independent of new write kinds.
		return kind == "services" || kind == "routes" || kind == "plugins"
	}
	return p.resources[slug+":"+kind]
}

func (p WritePolicy) Capabilities(slug string) []string {
	var caps []string
	for _, kind := range writeKinds {
		if p.allows(slug, kind) {
			caps = append(caps, kind+".write")
		}
	}
	return caps
}

func (p WritePolicy) writeParse(r *http.Request, t store.TargetAccess) (writeOperation, error) {
	op := writeOperation{requirePreview: t.IsProduction}
	if !slices.Contains(p.environments, t.Slug) {
		return op, store.ErrForbidden
	}
	u := r.URL
	if u.IsAbs() || u.Host != "" || u.EscapedPath() != u.Path || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || r.Header.Get("Content-Encoding") != "" {
		return op, writeInvalid
	}
	for _, h := range []string{"X-HTTP-Method-Override", "X-Method-Override", "X-HTTP-Method", "X-King-Preview", "X-King-Delete-Target", "Content-Type"} {
		if len(r.Header.Values(h)) > 1 || (strings.Contains(h, "Method") && len(r.Header.Values(h)) > 0) {
			return op, writeInvalid
		}
	}
	prefix := t.Prefix()
	op.preview = u.Path == prefix+"/previews"
	op.method = r.Method
	if op.preview {
		if r.Method != "POST" {
			return op, writeInvalid
		}
	} else {
		var ok bool
		op.path, ok = strings.CutPrefix(u.Path, prefix+"/admin")
		if !ok {
			return op, writeInvalid
		}
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
	if err != nil || len(raw) > 1<<20 {
		return op, writeInvalid
	}
	if op.method == "DELETE" || op.method == "PUT" {
		if len(raw) != 0 {
			return op, writeInvalid
		}
	} else {
		typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || typ != "application/json" {
			return op, &writeError{415, "INVALID_REQUEST"}
		}
		obj, ok := writeDecode(raw)
		if !ok {
			return op, writeInvalid
		}
		if op.preview {
			op.method, _ = obj["method"].(string)
			op.path, _ = obj["path"].(string)
			op.body, _ = obj["body"].(writeObject)
			expected := 3
			if op.method == "DELETE" || op.method == "PUT" {
				expected = 2
			}
			if len(obj) != expected {
				return op, writeInvalid
			}
		} else {
			op.body = obj
		}
		if op.method != "PUT" && op.method != "DELETE" && len(op.body) == 0 {
			return op, writeInvalid
		}
	}
	if !strings.HasPrefix(op.path, "/") {
		return op, writeInvalid
	}
	parts := strings.Split(op.path[1:], "/")
	for _, p := range parts {
		if !writeIdentifier(p) {
			return op, writeInvalid
		}
	}
	nestedCredential := credentialPath(parts)
	if len(parts) >= 3 {
		op.parent, op.parentRef = parts[0], parts[1]
		parts = parts[2:]
		allowed := nestedCredential ||
			op.parent == groupKind && groupChild(parts[0]) != "" ||
			op.parent == "upstreams" && parts[0] == "targets" ||
			op.parent == "services" && (parts[0] == "routes" || parts[0] == "plugins") ||
			(op.parent == "routes" || op.parent == "consumers") && parts[0] == "plugins"
		if !allowed {
			return op, writeInvalid
		}
	}
	op.kind = parts[0]
	if op.kind == "targets" && op.parent != "upstreams" || !nestedCredential && !slices.Contains(writeKinds, op.kind) {
		return op, writeInvalid
	}
	if op.parent == groupKind {
		op.kind = groupChild(op.kind)
	}
	switch op.method {
	case "PUT":
		if op.kind != "targets" || len(parts) != 3 || !writeEnum("healthy", "unhealthy")(parts[2]) {
			return op, writeInvalid
		}
		op.ref, op.healthAction = parts[1], parts[2]
	case "POST":
		if len(parts) != 1 {
			return op, writeInvalid
		}
	case "PATCH", "DELETE":
		if len(parts) != 2 {
			return op, writeInvalid
		}
		op.ref = parts[1]
	default:
		return op, writeInvalid
	}
	permission := op.kind
	if nestedCredential {
		permission = "consumers"
	}
	if isGroup(op.kind) {
		if !p.groupEnabled(t) || op.kind == groupMembers && op.method == "PATCH" {
			return op, store.ErrForbidden
		}
	} else if !t.Allows(permission) || !p.allows(t.Slug, permission) {
		return op, store.ErrForbidden
	}
	if isGroup(op.kind) || op.kind == "iam" || op.kind == "workspaces" || tlsKind(op.kind) || secretKind(op.kind) {
		op.requirePreview = true
	} else if op.preview && !t.IsProduction {
		return op, writeInvalid
	}
	if !op.preview {
		if !op.requirePreview && (r.Header.Get("X-King-Preview") != "" || r.Header.Get("X-King-Delete-Target") != "") {
			return op, writeConflict
		}
		if op.requirePreview && (r.Header.Get("X-King-Preview") == "" || op.method == "DELETE" && r.Header.Get("X-King-Delete-Target") == "") {
			return op, writeConfirmation
		}
	}
	op.submitted, _ = json.Marshal(op.body)
	return op, nil
}

type writeResponse struct {
	status int
	data   writeObject
	etag   string
}

func (c connector) call(ctx context.Context, method, path string, body writeObject, etag string) (writeResponse, error) {
	var out writeResponse
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, failure := c.do(ctx, method, path, payload, etag)
	if failure != nil {
		return out, failure
	}
	defer res.Body.Close()
	out.status = res.StatusCode
	out.etag = res.Header.Get("ETag")
	if out.status == 204 {
		return out, nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20+1))
	if errors.Is(err, context.DeadlineExceeded) {
		return out, &writeError{504, "UPSTREAM_TIMEOUT"}
	}
	if err != nil || len(raw) > 4<<20 {
		return out, writeUpstream
	}
	out.data, _ = writeDecode(raw)
	// The internal root inventory may contain the admin origin and TLS configuration.
	if path != "/" && !safeAdminResponse(path, out.data, c) {
		return out, writeUpstream
	}
	if out.status >= 400 && out.status < 500 && out.status != 408 {
		return out, nil
	}
	if out.status < 200 || out.status >= 300 || out.data == nil {
		return out, writeUpstream
	}
	return out, nil
}

func writeRecord(db writeStore, id, outcome string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return db.RecordResult(ctx, id, outcome)
}

type writeStore interface {
	Target(context.Context, []byte, string) (store.TargetAccess, error)
	WithResourceLock(context.Context, string, func(context.Context) error) error
	SavePreview(context.Context, store.Write, store.Proof) (time.Time, error)
	BeginWrite(context.Context, store.Write, *store.Proof, store.Intent) error
	RecordResult(context.Context, string, string) error
}

// Write keeps the standalone entry point subject to the same deployment policy.
func Write(w http.ResponseWriter, r *http.Request, tokenHash []byte, target store.TargetAccess, db *store.Store, key []byte) {
	policy, err := NewWritePolicy(os.Getenv("KING_WRITE_ENVIRONMENTS"), os.Getenv("KING_WRITE_RESOURCES"))
	if err != nil {
		policy = WritePolicy{}
	}
	policy.Write(w, r, tokenHash, target, db, key)
}

func (p WritePolicy) Write(w http.ResponseWriter, r *http.Request, tokenHash []byte, target store.TargetAccess, db writeStore, key []byte) {
	id := w.Header().Get("X-Request-Id")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	op, err := p.writeParse(r, target)
	var result writeResponse
	if err == nil {
		result, err = op.run(r, id, tokenHash, target, db, key)
	}
	if err != nil {
		var failure *writeError
		switch {
		case errors.As(err, &failure):
		case errors.Is(err, store.ErrForbidden):
			failure = &writeError{403, "FORBIDDEN"}
		case errors.Is(err, store.ErrConflict):
			failure = writeConflict
		default:
			failure = &writeError{503, "AUDIT_UNAVAILABLE"}
		}
		data := writeObject{"kingCode": failure.code, "requestId": id, "message": http.StatusText(failure.status)}
		if op.kind == "consumers" {
			consumerError(data, failure, result.data)
		}
		if failure.code == "UPSTREAM_ERROR" && result.status >= 400 && result.status < 500 {
			if code, ok := result.data["code"].(json.Number); ok {
				data["code"] = code
			}
			if fields, ok := result.data["fields"].(writeObject); ok {
				safe := writeObject{}
				for field, value := range fields {
					if writeFields[op.kind][field] != nil && writeEnum("required field missing", "expected a string", "expected an integer", "expected a boolean", "invalid value")(value) {
						safe[field] = value
					}
				}
				if len(safe) > 0 {
					data["fields"] = safe
				}
			}
			for _, msg := range []string{"schema violation", "Not found", "UNIQUE violation detected", "invalid primary key"} {
				if result.data["message"] == msg {
					data["message"] = msg
				}
			}
		}
		result = writeResponse{status: failure.status, data: data}
	}
	w.WriteHeader(result.status)
	if result.status != 204 {
		_ = json.NewEncoder(w).Encode(result.data)
	}
}

func (op writeOperation) run(r *http.Request, id string, tokenHash []byte, target store.TargetAccess, db writeStore, key []byte) (result writeResponse, err error) {
	client, err := newConnector(target)
	if err != nil {
		return result, err
	}
	if id == "" || op.requirePreview && len(key) == 0 {
		return result, &writeError{503, "AUDIT_UNAVAILABLE"}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	// Serialize aliases and nested writes, including creates that have no ID yet.
	err = db.WithResourceLock(ctx, "gateway:"+client.base, func(ctx context.Context) error {
		current, e := db.Target(ctx, tokenHash, target.Slug)
		if e != nil {
			return e
		}
		current.WorkspaceID = target.WorkspaceID
		if current != target {
			return writeConflict
		}
		// Never trust a capability advertised before the target was upgraded.
		root, e := client.call(ctx, http.MethodGet, "/", nil, "")
		if e != nil {
			return e
		}
		if root.status != http.StatusOK || !client.supports(root.data) {
			return &writeError{http.StatusForbidden, "UNSUPPORTED_GATEWAY"}
		}
		previewID := r.Header.Get("X-King-Preview")
		if op.preview {
			previewID = writePreviewID()
		}
		spec, credential := credentials[op.kind]
		if credential {
			plugins, _ := root.data["plugins"].(writeObject)
			if !releasedVersion(plugins["available_on_server"], spec.plugin) {
				return &writeError{403, "UNSUPPORTED_PLUGIN"}
			}
		}
		if op.method == "POST" && (credential || op.kind == "iam" || tlsKind(op.kind) || secretKind(op.kind) || op.kind == "consumers" || op.kind == "services" && op.body["name"] == nil) {
			if !op.requirePreview {
				previewID = writePreviewID()
			}
			op.generatedID = newCreateID(op.kind, previewID)
		}
		op.demoAllowed = op.kind == "plugins" && DemoEnabled(target.Environment)
		var plan writePlan
		if isGroup(op.kind) {
			plan, e = op.groupPlan(ctx, client, root.data)
		} else {
			plan, e = op.resolve(ctx, client)
		}
		if e != nil {
			return e
		}
		if op.kind == "routes" {
			cfg, _ := root.data["configuration"].(writeObject)
			flavor, _ := cfg["router_flavor"].(string)
			if !op.routeSupported(plan.before, flavor) {
				return writeInvalid
			}
			plan.scope["router_flavor"] = flavor
		}
		if op.kind == "plugins" {
			plugins, _ := root.data["plugins"].(writeObject)
			if !releasedVersion(plugins["available_on_server"], writePluginName(op.body, plan.before)) {
				return &writeError{http.StatusForbidden, "UNSUPPORTED_PLUGIN"}
			}
		}
		auth := store.Write{Scope: target.WriteScope(op.kind), TokenHash: tokenHash, Slug: target.Slug, Revision: target.Revision, RequirePreview: isGroup(op.kind) || op.kind == "iam" || op.kind == "workspaces" || tlsKind(op.kind) || secretKind(op.kind)}
		var proof *store.Proof
		if op.requirePreview {
			proof = plan.proof(key, previewID, auth, op, client.secret)
			if op.preview {
				expiry, e := db.SavePreview(ctx, auth, *proof)
				if e != nil {
					return e
				}
				result = writeResponse{status: 200, data: writeObject{"previewId": previewID, "expiresAt": expiry.UTC(), "diff": plan.diff(op)}}
				if secretKind(op.kind) {
					result.data["secretImpact"] = readFields(plan.scope, "references blocked")
				} else if tlsKind(op.kind) {
					result.data["tlsImpact"] = readFields(plan.scope, "certificate references blocked")
				}
				if op.method == "DELETE" {
					result.data["deleteTarget"] = plan.id
				}
				return nil
			}
			if op.method == "DELETE" && r.Header.Get("X-King-Delete-Target") != plan.id {
				return writeConflict
			}
		}

		if plan.scope["blocked"] == true {
			if secretKind(op.kind) {
				return &writeError{409, "RESOURCE_IN_USE"}
			}
			return &writeError{409, "TLS_IN_USE"}
		}
		result, e = op.submit(ctx, id, db, client, plan, auth, proof)
		return e
	})
	return result, err
}

func (op writeOperation) submit(ctx context.Context, id string, db writeStore, client connector, plan writePlan, auth store.Write, proof *store.Proof) (writeResponse, error) {
	intent := store.Intent{RequestID: id, Action: op.kind + "." + strings.ToLower(op.method), ResourceID: plan.id}
	if op.healthAction != "" {
		intent.Action = "targets." + op.healthAction
	}
	if e := db.BeginWrite(ctx, auth, proof, intent); e != nil {
		return writeResponse{}, e
	}
	result, e := client.call(ctx, op.method, plan.path, op.body, plan.etag)
	outcome := "succeeded"
	switch {
	case e == authFailed || e == upstreamForbidden:
		outcome = "failed"
	case e != nil:
		outcome = "unknown"
	case result.status >= 400:
		outcome = "failed"
	case isGroup(op.kind):
		if !op.verifyGroup(ctx, client, plan, result) {
			outcome = "unknown"
		} else if result.status != 204 {
			result.data = groupProject(op.kind, result.data)
		}
	case op.healthAction != "":
		if result.status != 204 {
			outcome = "unknown"
		}
	case result.status == 204 && op.method != "DELETE",
		result.status != 204 && (!writeIdentifier(result.data["id"]) || (op.ref != "" || op.generatedID != "") && result.data["id"] != plan.id), result.status == 202:
		outcome = "unknown"
	default:
		result.data = writeProject(op.kind, result.data)
	}
	if outcome == "succeeded" && client.enterprise && !isGroup(op.kind) && !op.verifyWorkspaceWrite(ctx, client, plan, result) {
		outcome = "unknown"
	}
	if writeRecord(db, id, outcome) != nil && outcome != "unknown" {
		outcome = "unknown"
		_ = writeRecord(db, id, outcome)
	}
	if outcome == "unknown" {
		status := 502
		if e, ok := e.(*writeError); ok && e.status == 504 {
			status = 504
		}
		return result, &writeError{status, "WRITE_OUTCOME_UNKNOWN"}
	}
	if outcome == "failed" {
		if e != nil {
			return result, e
		}
		return result, &writeError{result.status, "UPSTREAM_ERROR"}
	}
	return result, nil
}
