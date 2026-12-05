package issuewriter

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/go-jose/go-jose/v4"
)

func TestCreatePendingIncludesGateInInitialIssueRequest(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var createCalls atomic.Int32
	var permissionUnverified atomic.Bool
	var gateMissing atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/app/installations/21/access_tokens":
			var request struct {
				Repositories []string
				Permissions  map[string]string
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil ||
				!slices.Equal(request.Repositories, []string{"services"}) || request.Permissions["issues"] != "write" {
				t.Error("token was not requested with repository-scoped issue write access")
			}
			issuePermission := "write"
			if permissionUnverified.Load() {
				issuePermission = "read"
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token": "installation-test-token", "permissions": map[string]string{"issues": issuePermission},
				"repositories": []map[string]string{{"full_name": "NerdsWhoFish/services"}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/NerdsWhoFish/services/labels/decision-needed":
			if r.Header.Get("Authorization") != "Bearer installation-test-token" {
				t.Error("label check lacks repository-scoped installation token")
			}
			if gateMissing.Load() {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"name": "decision-needed"})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/NerdsWhoFish/services/issues":
			createCalls.Add(1)
			var request struct {
				Title  string
				Body   string
				Labels []string
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil ||
				request.Title != "Synthetic bug" || request.Body != "Synthetic report" ||
				!slices.Equal(request.Labels, []string{"decision-needed"}) ||
				r.Header.Get("Authorization") != "Bearer installation-test-token" {
				t.Error("initial issue creation lacked the pending gate or expected report")
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"number": 4, "labels": []map[string]string{{"name": "decision-needed"}},
			})
		default:
			t.Errorf("unexpected GitHub request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	writer := GitHub{appID: "42", installation: 21, signer: signer, api: server.URL, client: server.Client()}
	create := func() (int, error) {
		return writer.CreatePending(t.Context(), "NerdsWhoFish/services", "Synthetic bug", "Synthetic report")
	}
	permissionUnverified.Store(true)
	if _, err := create(); err == nil || createCalls.Load() != 0 {
		t.Fatal("issue creation must wait for the confirmed installation permission")
	}
	permissionUnverified.Store(false)
	gateMissing.Store(true)
	if _, err := create(); err == nil || createCalls.Load() != 0 {
		t.Fatal("issue creation must wait for the pending label")
	}
	gateMissing.Store(false)
	if number, err := create(); err != nil || number != 4 || createCalls.Load() != 1 {
		t.Fatalf("issue creation = %d, %v, calls %d", number, err, createCalls.Load())
	}
}
