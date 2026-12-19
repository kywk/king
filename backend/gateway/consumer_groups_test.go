package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"king/backend/store"
)

func TestConsumerGroupPolicyFollowsMembership(t *testing.T) {
	const ws = "11111111-1111-1111-1111-111111111111"
	const base = "/consumer_groups/g"
	const members = base + "/consumers"
	const plugins = base + "/plugins"
	rows := map[string]writeObject{"/consumers/a": {"id": "a"}, "/consumers/b": {"id": "b"}}
	hits := map[string]int{}
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" {
			fmt.Fprint(w, `{"edition":"enterprise","version":"3.9.5","configuration":{"database":"postgres"},"features":{"consumer_groups":true},"plugins":{"available_on_server":{"rate-limiting-advanced":true}}}`)
			return
		}
		if strings.HasPrefix(path, "/proxy/") {
			id := strings.TrimPrefix(path, "/proxy/")
			if rows[members+"/"+id] != nil && rows[plugins+"/p"] != nil {
				hits[id]++
				if hits[id] > groupLimit(rows[plugins+"/p"]) {
					w.WriteHeader(429)
				}
			}
			return
		}
		path, ok := strings.CutPrefix(path, "/"+ws)
		if !ok {
			t.Errorf("outside workspace: %s", r.URL)
			w.WriteHeader(500)
			return
		}
		if path == "/schemas/plugins/"+groupPlugin {
			fmt.Fprint(w, `{"fields":[{"consumer_group":{"type":"foreign","reference":"consumer_groups"}}]}`)
			return
		}
		var body writeObject
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		switch r.Method {
		case "GET":
			if path == members || path == plugins || path == "/consumer_groups" {
				data := []writeObject{}
				for key, row := range rows {
					if tail, ok := strings.CutPrefix(key, path+"/"); ok && !strings.Contains(tail, "/") {
						data = append(data, row)
					}
				}
				json.NewEncoder(w).Encode(writeObject{"data": data})
				return
			}
		case "POST", "PATCH":
			switch path {
			case "/consumer_groups":
				path = base
				body["id"] = "g"
			case base:
				body["id"] = "g"
			case members:
				path += "/" + body["consumer"].(string)
				body = rows["/consumers/"+body["consumer"].(string)]
			case plugins, plugins + "/p":
				path = plugins + "/p"
				body["id"] = "p"
				body["consumer_group"] = writeObject{"id": "g"}
			default:
				t.Errorf("unexpected mutation %s", path)
			}
			body["token"] = "hidden"
			rows[path] = body
		case "DELETE":
			delete(rows, path)
			w.WriteHeader(204)
			return
		}
		if rows[path] == nil {
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(rows[path])
	}))
	defer mock.Close()
	t.Setenv("KING_SECRET_CG", "test-only")
	db := &writeTestDB{target: store.TargetAccess{Environment: store.Environment{Slug: "dev", Enterprise: true}, BaseURL: mock.URL, SecretRef: "KING_SECRET_CG", Grants: ws}}
	target := db.target
	target.WorkspaceID = ws
	policy, _ := NewWritePolicy("dev", "")
	send := func(method, path, body, proof string, status int) writeObject {
		t.Helper()
		r := httptest.NewRequest(method, target.Prefix()+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if proof != "" {
			r.Header.Set("X-King-Preview", proof)
		}
		if method == "DELETE" {
			r.Header.Set("X-King-Delete-Target", path[strings.LastIndex(path, "/")+1:])
		}
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-Id", "test")
		switch {
		case path == "/capabilities":
			policy.CapabilitiesHTTP(w, r, target, false)
		case method == "GET":
			policy.Read(w, r, target)
		default:
			policy.Write(w, r, nil, target, db, []byte("test"))
		}
		if w.Code != status || strings.Contains(w.Body.String(), "hidden") {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		var data writeObject
		_ = json.Unmarshal(w.Body.Bytes(), &data)
		return data
	}
	send("GET", "/admin/consumer_groups", "", "", 403)
	groupPaths := []string{"/consumer_groups", members, plugins}
	for _, path := range groupPaths {
		send("POST", "/admin"+path, `{"name":"test"}`, "", 403)
	}
	policy, _ = NewWritePolicy("dev", "dev:consumer_groups")
	send("POST", "/admin/consumers/"+ws+"/key-auth", `{"key":"hidden"}`, "", 403)
	send("PATCH", "/admin"+members+"/a", `{"consumer":"b"}`, "", 403)
	if !strings.Contains(fmt.Sprint(send("GET", "/capabilities", "", "", 200)), groupPlugins+".create") {
		t.Fatal("missing group plugin capability")
	}
	for _, path := range groupPaths {
		send("POST", "/admin"+path, `{"name":"test"}`, "", 428)
	}
	apply := func(method, path, body string) {
		t.Helper()
		status := 200
		payload := fmt.Sprintf(`{"method":%q,"path":%q`, method, path)
		if method == "DELETE" {
			status = 204
		} else {
			payload += `,"body":` + body
		}
		proof := send("POST", "/previews", payload+"}", "", 200)
		send(method, "/admin"+path, body, proof["previewId"].(string), status)
	}
	apply("POST", "/consumer_groups", `{"name":"test"}`)
	send("POST", "/previews", `{"method":"POST","path":"/consumer_groups/g/consumers","body":{"admin":"king"}}`, "", 400)
	apply("PATCH", base, `{"name":"team"}`)
	send("GET", "/admin/consumer_groups", "", "", 200)
	proof := send("POST", "/previews", `{"method":"PATCH","path":"/consumer_groups/g","body":{"name":"changed"}}`, "", 200)
	apply("POST", members, `{"consumer":"a"}`)
	send("PATCH", "/admin"+base, `{"name":"changed"}`, proof["previewId"].(string), 409)
	apply("POST", members, `{"consumer":"b"}`)
	const config = `{"name":"rate-limiting-advanced","config":{"identifier":"consumer","strategy":"local","limit":[1],"window_size":[60]}}`
	apply("POST", plugins, config)
	send("GET", "/admin"+plugins, "", "", 200)
	send("POST", "/previews", `{"method":"DELETE","path":"/consumer_groups/g"}`, "", 409)
	proxy := func(id string, status int) {
		t.Helper()
		res, err := http.Get(mock.URL + "/proxy/" + id)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("%s: %d", id, res.StatusCode)
		}
	}
	for _, id := range []string{"a", "b", "c"} {
		proxy(id, 200)
	}
	proxy("a", 429)
	proxy("b", 429)
	proxy("c", 200)
	apply("DELETE", members+"/a", "")
	proxy("a", 200)
	proxy("b", 429)
	apply("PATCH", plugins+"/p", strings.Replace(config, "[1]", "[5]", 1))
	proxy("b", 200)
	apply("DELETE", plugins+"/p", "")
	apply("DELETE", members+"/b", "")
	apply("DELETE", base, "")
}
