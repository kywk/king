package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"regexp"

	"king/backend/iam"
	"king/backend/store"
)

var iamFields = writeSchema{
	"name": writeIdentifier, "kind": writeIdentifier,
	"source": writeIdentifier, "target": writeIdentifier,
	"endpoint": writeEnum("/services", "/routes"), "action": writeEnum("read", "create"),
}
var iamRevision = regexp.MustCompile(`^"[a-zA-Z0-9_-]{1,80}"$`)

type iamSnapshot struct {
	graph      iam.Graph
	self, etag string
	protected  map[string]bool
}

// Only the simulation contract attests to a complete, credential-bound graph
// and atomic If-Match. Never infer effective access from partial Kong lists.
func (c connector) iamSnapshot(ctx context.Context) (iamSnapshot, error) {
	var s iamSnapshot
	root, err := c.call(ctx, "GET", "/", nil, "")
	if err != nil {
		return s, err
	}
	if root.status != 200 || root.data["king_iam_simulator"] != "king-iam-sim-v1" || !c.supports(root.data) || c.workspace != "" {
		return s, store.ErrForbidden
	}
	res, err := c.call(ctx, "GET", "/iam", nil, "")
	if err != nil {
		return s, err
	}
	rows, ok := res.data["data"].([]any)
	if res.status != 200 || !iamRevision.MatchString(res.etag) || len(res.data) != 4 || res.data["contract"] != "king-iam-sim-v1" || res.data["complete"] != true || !ok {
		return s, store.ErrForbidden
	}
	s.graph = iam.Graph{}
	s.etag = res.etag
	s.self, _ = res.data["self"].(string)
	for _, v := range rows {
		row, _ := v.(writeObject)
		id, _ := row["id"].(string)
		if id == "" || s.graph[id] != nil {
			return s, store.ErrForbidden
		}
		s.graph[id] = row
	}
	s.protected, ok = s.graph.Protected(s.self)
	if !ok || !s.graph.IdentifiesKing(s.self) {
		return s, store.ErrForbidden
	}
	return s, nil
}

func (out *capabilityList) iamCapabilities(ctx context.Context, c connector) {
	if _, err := c.iamSnapshot(ctx); err == nil {
		out.Operations = append(out.Operations, operation{ID: "iam.list"}, operation{ID: "iam.create"}, operation{ID: "iam.delete"})
	}
}

func (p WritePolicy) ReadIAM(w http.ResponseWriter, r *http.Request, t store.TargetAccess) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if !t.Allows("iam") || !p.allows(t.Slug, "iam") || r.URL.RawQuery != "" || r.URL.ForceQuery || r.ContentLength != 0 {
		writeReadError(w, 403, "FORBIDDEN", nil)
		return
	}
	c, err := newConnector(t)
	var s iamSnapshot
	if err == nil {
		s, err = c.iamSnapshot(r.Context())
	}
	if err != nil {
		var e *writeError
		if errors.As(err, &e) {
			writeReadError(w, e.status, e.code, nil)
		} else {
			writeReadError(w, 403, "FORBIDDEN", nil)
		}
		return
	}
	rows := []writeObject{}
	for id, row := range s.graph {
		if !s.protected[id] {
			rows = append(rows, writeProject("iam", row))
		}
	}
	_ = json.NewEncoder(w).Encode(writeObject{"data": rows})
}

func (op writeOperation) iamPlan(ctx context.Context, c connector) (writePlan, error) {
	plan := writePlan{path: op.path, id: op.ref}
	if op.method != "POST" && op.method != "DELETE" || !readSafe(op.body, c.secret, c.origin) {
		return plan, writeInvalid
	}
	s, err := c.iamSnapshot(ctx)
	if err != nil {
		return plan, err
	}
	if op.method == "POST" {
		if _, exists := op.body["id"]; exists {
			return plan, writeInvalid
		}
		plan.id = op.generatedID
		op.body["id"] = plan.id
	}
	next, ok := s.graph.Change(s.self, plan.id, op.body)
	if !ok {
		return plan, store.ErrForbidden
	}
	plan.before = s.graph[plan.id]
	plan.etag = s.etag
	plan.scope = writeObject{"self": s.self, "next": next}
	return plan, nil
}

func verifyIAM(ctx context.Context, c connector, plan writePlan) bool {
	s, err := c.iamSnapshot(ctx)
	return err == nil && s.etag != plan.etag && s.self == plan.scope["self"] && reflect.DeepEqual(s.graph, plan.scope["next"])
}
