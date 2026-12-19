package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"king/backend/store"
)

var workspaceID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

func workspaceRow(row readObject) bool {
	id, _ := row["id"].(string)
	name, _ := row["name"].(string)
	return workspaceID.MatchString(id) && readName.MatchString(name)
}

// The URL segment is always the immutable Kong UUID, never a supplied name.
func (c connector) workspaceInventory(ctx context.Context, visit func(readObject) error) error {
	return c.visitTLSReferences(ctx, "workspaces", func(row readObject) error {
		if !workspaceRow(row) {
			return writeUpstream
		}
		return visit(row)
	})
}

// WorkspaceRequest resolves the selected ID or serves the two directory views.
// Only a verified request continues to the normal King gateway handlers.
func WorkspaceRequest(w http.ResponseWriter, r *http.Request, t store.TargetAccess) bool {
	w.Header().Set("Content-Type", "application/json")
	path := strings.TrimPrefix(r.URL.Path, t.Prefix())
	directory := path == "/workspaces"
	management := path == "/admin/workspaces" && r.Method == "GET"
	if !directory && !management && t.WorkspaceID == "" {
		return true
	}
	if management && !t.Allows("workspaces") || t.WorkspaceID != "" && (!workspaceID.MatchString(t.WorkspaceID) || !t.Granted(t.WorkspaceID)) {
		writeReadError(w, 403, "FORBIDDEN", nil)
		return false
	}
	if (directory || management) && (r.URL.RawQuery != "" || r.URL.ForceQuery || r.ContentLength != 0) {
		writeReadError(w, 400, "INVALID_REQUEST", nil)
		return false
	}
	c, err := newConnector(t)
	if err == nil {
		if directory || management {
			rows := []readObject{}
			err = c.workspaceInventory(r.Context(), func(row readObject) error {
				if management || t.Granted(row["id"].(string)) {
					rows = append(rows, readFields(row, "id name"))
				}
				return nil
			})
			if err == nil {
				_ = json.NewEncoder(w).Encode(readObject{"data": rows})
				return false
			}
		} else {
			var res writeResponse
			res, err = c.lookup(r.Context(), "workspaces", t.WorkspaceID, false)
			if err == nil && workspaceRow(res.data) && res.data["id"] == t.WorkspaceID {
				return true
			}
		}
	}
	if e, ok := err.(*writeError); ok {
		writeReadError(w, e.status, e.code, nil)
	} else {
		writeReadError(w, 502, "UPSTREAM_ERROR", nil)
	}
	return false
}

func (c connector) endpoint(path string) string {
	if path == "/" || strings.HasPrefix(path, "/workspaces/") || strings.HasPrefix(path, "/workspaces?") || path == "/workspaces" {
		return c.base
	}
	return c.base + c.workspace
}

func (op writeOperation) workspacePlan(ctx context.Context, c connector) (writePlan, error) {
	plan := writePlan{path: op.path, scope: writeObject{}}
	if op.method == "POST" {
		name, _ := op.body["name"].(string)
		if len(op.body) != 1 || !readSlug.MatchString(name) || name == "default" || !readSafe(name, c.secret, c.origin) {
			return plan, writeInvalid
		}
		plan.id = name
		_, err := c.lookup(ctx, "workspaces", name, true)
		return plan, err
	}
	if op.method != "DELETE" || !workspaceID.MatchString(op.ref) {
		return plan, writeInvalid
	}
	row, err := c.lookup(ctx, "workspaces", op.ref, false)
	if err != nil {
		return plan, err
	}
	if !workspaceRow(row.data) || row.data["id"] != op.ref || strings.EqualFold(row.data["name"].(string), "default") {
		return plan, store.ErrForbidden
	}
	plan.id, plan.etag, plan.before = op.ref, row.etag, row.data
	return plan, nil
}

// Only expose a count per reference, never other workspaces' service names or IDs.
func (c connector) globalCAReferences(ctx context.Context, plan *writePlan) error {
	refs := []string{}
	ids := []string{}
	err := c.workspaceInventory(ctx, func(ws readObject) error {
		id := ws["id"].(string)
		ids = append(ids, id)
		scoped := c
		scoped.workspace = "/" + id
		return scoped.visitTLSReferences(ctx, "services", func(row readObject) error {
			if row["ca_certificates"] == nil {
				return nil
			}
			if !writeStrings(row["ca_certificates"]) {
				return writeUpstream
			}
			for _, v := range row["ca_certificates"].([]any) {
				if v == plan.id {
					refs = append(refs, "Service in an Enterprise workspace")
				}
			}
			return nil
		})
	})
	if err != nil || len(ids) == 0 {
		return writeUpstream
	}
	plan.scope["workspaces"] = ids
	plan.scope["references"] = refs
	plan.scope["blocked"] = len(refs) > 0
	return nil
}

func (c connector) supports(root readObject) bool {
	return supportedGateway(root) && (!c.enterprise || root["edition"] == "enterprise")
}

// Verify identity on the same scoped connector while the target lock is held.
// A missing read-back after submission is an unknown outcome, never a retry.
func (op writeOperation) verifyWorkspaceWrite(ctx context.Context, c connector, plan writePlan, result writeResponse) bool {
	if op.kind == "iam" {
		return verifyIAM(ctx, c, plan)
	}
	path := plan.path
	if op.method == "POST" {
		id, ok := result.data["id"].(string)
		if !ok || !writeIdentifier(id) {
			return false
		}
		path += "/" + id
	}
	if op.healthAction != "" {
		path = strings.TrimSuffix(path, "/"+op.healthAction)
	}
	row, err := c.call(ctx, "GET", path, nil, "")
	if err != nil {
		return false
	}
	if op.method == "DELETE" {
		return row.status == 404
	}
	if row.status != 200 || !writeIdentifier(row.data["id"]) {
		return false
	}
	if op.healthAction != "" {
		return row.data["id"] == plan.id
	}
	if op.kind == "workspaces" && (!workspaceRow(row.data) || row.data["name"] != op.body["name"]) {
		return false
	}
	return row.data["id"] == result.data["id"]
}
