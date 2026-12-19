package store

import "strings"

const scopeColumns = `,e.enterprise_workspaces,coalesce((SELECT string_agg(g.scope,',' ORDER BY g.scope)
 FROM workspace_grant g JOIN active_grant direct USING (principal_id,environment_id)
 WHERE g.environment_id=e.id AND g.principal_id=s.principal_id),'')`

type Scope struct {
	WorkspaceID    string `json:"workspaceId,omitempty"`
	GlobalResource string `json:"globalResource,omitempty"`
}

func (t TargetAccess) Granted(scope string) bool {
	return t.Enterprise && scope != "" && !strings.Contains(scope, ",") && strings.Contains(","+t.Grants+",", ","+scope+",")
}

func (t TargetAccess) Allows(kind string) bool {
	if kind == "iam" {
		return t.WorkspaceID == "" && t.Granted(kind)
	}
	if !t.Enterprise {
		return t.WorkspaceID == "" && kind != "workspaces"
	}
	if kind == "workspaces" || kind == "ca_certificates" {
		return t.WorkspaceID == "" && t.Granted(kind)
	}
	return t.WorkspaceID != "" && t.Granted(t.WorkspaceID)
}

func (t TargetAccess) Prefix() string {
	path := "/api/environments/" + t.Slug
	if t.WorkspaceID != "" {
		path += "/workspaces/" + t.WorkspaceID
	}
	return path
}

func (t TargetAccess) WriteScope(kind string) Scope {
	if t.Enterprise && t.WorkspaceID == "" {
		return Scope{GlobalResource: kind}
	}
	return Scope{WorkspaceID: t.WorkspaceID}
}
