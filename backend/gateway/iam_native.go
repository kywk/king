package gateway

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"

	"king/backend/store"
)

var nativeIAMPaths = map[string]string{
	"admins": "/admins", "groups": "/groups", "users": "/rbac/users", "roles": "/rbac/roles",
}

func (p WritePolicy) nativeIAMAccess(t store.TargetAccess) bool {
	return t.Granted("iam") && workspaceID.MatchString(t.WorkspaceID) && t.Granted(t.WorkspaceID) && p.allows(t.Slug, "iam")
}

func (p WritePolicy) nativeIAMAllowed(t store.TargetAccess, root writeResponse) bool {
	version, _ := root.data["version"].(string)
	_, simulation := root.data["king_iam_simulator"]
	return p.nativeIAMAccess(t) &&
		root.status == 200 && version != "" && !simulation && (root.data["edition"] == nil || root.data["edition"] == "enterprise")
}

// Never return an upstream URL or raw offset. Bind pagination to the target,
// connection revision, workspace and collection, independently of preview keys.
func nativeCursor(key []byte, t store.TargetAccess, path string) (cipher.AEAD, error) {
	mac := hmac.New(sha256.New, key)
	_ = json.NewEncoder(mac).Encode([]any{"king.iam.cursor.v1", t.ID, t.Revision, t.ConnectionVersion, t.Prefix(), path})
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (p WritePolicy) ReadNativeIAM(w http.ResponseWriter, r *http.Request, t store.TargetAccess, key []byte) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	fail := func(e *writeError) { writeReadError(w, e.status, e.code, nil) }
	kind, found := strings.CutPrefix(r.URL.Path, t.Prefix()+"/admin/iam-native/")
	path := nativeIAMPaths[kind]
	q, err := url.ParseQuery(r.URL.RawQuery)
	invalidCursor := len(q) > 0 && (len(q) != 1 || len(q["cursor"]) != 1 || q.Get("cursor") == "" || len(q.Get("cursor")) > 6000)
	if !found || path == "" || r.Method != "GET" || r.URL.IsAbs() || r.URL.Host != "" || r.URL.EscapedPath() != r.URL.Path ||
		r.ContentLength != 0 || len(r.TransferEncoding) != 0 || err != nil || invalidCursor ||
		r.Header.Values("X-HTTP-Method-Override") != nil || r.Header.Values("X-Method-Override") != nil || r.Header.Values("X-HTTP-Method") != nil {
		fail(writeInvalid)
		return
	}
	if len(key) == 0 || !p.nativeIAMAccess(t) {
		writeReadError(w, 403, "FORBIDDEN", nil)
		return
	}
	c, err := newConnector(t)
	if err != nil {
		fail(writeUpstream)
		return
	}
	root, err := c.call(r.Context(), "GET", "/", nil, "")
	if e, ok := err.(*writeError); ok {
		fail(e)
		return
	}
	if err != nil || !p.nativeIAMAllowed(t, root) {
		writeReadError(w, 403, "FORBIDDEN", nil)
		return
	}
	seal, err := nativeCursor(key, t, path)
	if err != nil {
		fail(writeUpstream)
		return
	}
	params := url.Values{"size": {"25"}}
	if token := q.Get("cursor"); token != "" {
		raw, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil {
			fail(writeInvalid)
			return
		}
		offset, err := seal.Open(nil, nil, raw, nil)
		if err != nil || !validReadOffset(string(offset)) {
			fail(writeInvalid)
			return
		}
		params.Set("offset", string(offset))
	}
	resp, failure := c.do(r.Context(), "GET", path+"?"+params.Encode(), nil, "")
	if failure != nil {
		fail(failure)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		writeReadError(w, 404, "NOT_FOUND", nil)
		return
	}
	if resp.StatusCode != 200 {
		fail(writeUpstream)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if err != nil || len(raw) > 4<<20 {
		fail(writeUpstream)
		return
	}
	obj, ok := writeDecode(raw)
	rows, okRows := obj["data"].([]any)
	if !ok || !okRows {
		fail(writeUpstream)
		return
	}
	for i, v := range rows {
		row, _ := v.(readObject)
		id, _ := row["id"].(string)
		if !workspaceID.MatchString(id) || row["ws_id"] != nil && row["ws_id"] != t.WorkspaceID ||
			row["workspace_id"] != nil && row["workspace_id"] != t.WorkspaceID {
			fail(writeUpstream)
			return
		}
		safe := readObject{"id": id}
		field := "name"
		if kind == "admins" {
			field = "username"
		}
		if name, _ := row[field].(string); readName.MatchString(name) {
			safe["name"] = name
		}
		if enabled, ok := row["enabled"].(bool); ok && kind == "users" {
			safe["enabled"] = enabled
		}
		if status, ok := row["status"].(json.Number); ok && kind == "admins" && len(status) == 1 && status >= "0" && status <= "5" {
			safe["status"] = status
		}
		rows[i] = safe
	}
	offset, ok := nativeOffset(obj, c.base+c.workspace, path)
	if !ok || offset != "" && offset == params.Get("offset") || !readSafe(rows, c.secret, c.origin) {
		fail(writeUpstream)
		return
	}
	result := readObject{"data": rows}
	if offset != "" {
		result["cursor"] = base64.RawURLEncoding.EncodeToString(seal.Seal(nil, nil, []byte(offset), nil))
	}
	_ = json.NewEncoder(w).Encode(result)
}

func nativeOffset(obj readObject, base, path string) (string, bool) {
	offset, _ := obj["offset"].(string)
	if obj["offset"] != nil && !validReadOffset(offset) {
		return "", false
	}
	if obj["next"] == nil {
		return offset, true
	}
	raw, _ := obj["next"].(string)
	next, err := url.Parse(raw)
	origin, _ := url.Parse(base)
	if err != nil || next.User != nil || next.Opaque != "" || strings.Contains(raw, "#") || strings.HasPrefix(raw, "//") || next.Path != origin.Path+path || next.EscapedPath() != next.Path ||
		next.IsAbs() && !strings.EqualFold(next.Scheme+"://"+next.Host, origin.Scheme+"://"+origin.Host) {
		return "", false
	}
	q, ok := readQuery(next.RawQuery)
	cursor := q.Get("offset")
	return cursor, ok && !q.Has("tags") && cursor != "" && (offset == "" || offset == cursor)
}
