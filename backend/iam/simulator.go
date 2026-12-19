package iam

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

// The v1 simulator pins the connector identity and its original grant.
// A different self assertion or missing grant cannot establish isolation.
const (
	SelfID  = "10000000-0000-4000-8000-000000000001"
	roleID  = "10000000-0000-4000-8000-000000000002"
	grantID = "10000000-0000-4000-8000-000000000003"
)

func (g Graph) IdentifiesKing(self string) bool {
	return self == SelfID && g[self]["name"] == "king" &&
		g[roleID]["kind"] == "role" && g[roleID]["name"] == "king-role" &&
		g[grantID]["kind"] == "grant" && g[grantID]["source"] == self && g[grantID]["target"] == roleID
}

func Simulator(secret string) http.Handler {
	graph := Graph{
		SelfID:  {"kind": "user", "name": "king", "id": SelfID},
		roleID:  {"kind": "role", "name": "king-role", "id": roleID},
		grantID: {"kind": "grant", "source": SelfID, "target": roleID, "id": grantID},
	}
	var mu sync.Mutex
	revision := fmt.Sprintf("%q", rand.Text())
	var mailbox []string
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"king_iam_simulator":"king-iam-sim-v1","edition":"enterprise","version":"3.9.5","configuration":{"database":"postgres"}}`)
	})
	mux.HandleFunc("GET /workspaces", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"data":[]}`) })
	mux.HandleFunc("GET /mailbox", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(mailbox) })
	mux.HandleFunc("GET /iam", func(w http.ResponseWriter, r *http.Request) {
		rows := []Row{}
		for _, row := range graph {
			rows = append(rows, row)
		}
		w.Header().Set("ETag", revision)
		json.NewEncoder(w).Encode(Row{"contract": "king-iam-sim-v1", "complete": true, "self": SelfID, "data": rows})
	})
	change := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-Match") != revision {
			w.WriteHeader(412)
			return
		}
		id := r.PathValue("id")
		var row Row
		if r.Method == "POST" {
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&row) != nil || row == nil {
				w.WriteHeader(400)
				return
			}
			id, _ = row["id"].(string)
		}
		next, ok := graph.Change(SelfID, id, row)
		if !ok {
			w.WriteHeader(403)
			return
		}
		graph = next
		revision = fmt.Sprintf("%q", rand.Text())
		if row == nil {
			w.WriteHeader(204)
			return
		}
		if row["kind"] == "admin" {
			mailbox = append(mailbox, fmt.Sprintf("Invitation for %s@example.test to join as administrator", row["name"]))
		}
		json.NewEncoder(w).Encode(row)
	}
	mux.HandleFunc("POST /iam", change)
	mux.HandleFunc("DELETE /iam/{id}", change)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secret {
			w.WriteHeader(403)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		mux.ServeHTTP(w, r)
	})
}
