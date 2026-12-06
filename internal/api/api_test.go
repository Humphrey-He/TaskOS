package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"taskos/internal/api"
	"taskos/internal/config"
	"taskos/internal/domain"
	"taskos/internal/engine"
	"taskos/internal/executor"
	"taskos/internal/policy"
	"taskos/internal/testutil"
)

func TestAPIAuthScopeAndApproval(t *testing.T) {
	repo := testutil.Repo(t)
	s, root := testutil.DB(t)
	h := (&api.Server{Store: s, Policy: policy.Policy{Roots: []string{repo}}, Config: config.Config{DataDir: root}, Token: "test-token"}).Handler()
	call := func(method, path, body, token, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/api/tasks", "", "", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := call("GET", "/healthz", "", "", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	input, _ := json.Marshal(domain.Input{Goal: "report", Repository: repo, Budget: 2})
	if w := call("POST", "/api/tasks", string(input), "test-token", "https://evil.invalid"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := call("POST", "/api/tasks", `{"goal":"x","repository":"x","command":"rm"}`, "test-token", ""); w.Code != 400 {
		t.Fatal(w.Code)
	}
	w := call("POST", "/api/tasks", string(input), "test-token", "")
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var task domain.Task
	if err := json.Unmarshal(w.Body.Bytes(), &task); err != nil {
		t.Fatal(err)
	}
	if w = call("POST", "/api/tasks/"+task.ID+"/approve", `{"intent_digest":"wrong"}`, "test-token", ""); w.Code != 409 {
		t.Fatal(w.Code)
	}
	approval, _ := json.Marshal(map[string]string{"intent_digest": task.IntentDigest})
	if w = call("POST", "/api/tasks/"+task.ID+"/approve", string(approval), "test-token", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	ex, err := executor.New(policy.Policy{Roots: []string{repo}}, filepath.Join(root, "home"))
	if err != nil {
		t.Fatal(err)
	}
	e := engine.Engine{Store: s, Executor: ex, DataDir: root}
	if err = e.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Detail(task.ID)
	if len(d.Artifacts) != 1 {
		t.Fatal(d)
	}
	path := "/api/artifacts/" + d.Artifacts[0].ID
	if w = call("GET", path, "", "test-token", ""); w.Code != 200 || !json.Valid(w.Body.Bytes()) {
		t.Fatal(w.Code, w.Body.String())
	}
	if err = os.WriteFile(d.Artifacts[0].Path, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if w = call("GET", path, "", "test-token", ""); w.Code != http.StatusInternalServerError {
		t.Fatal(w.Code)
	}
	if bytes.Contains(w.Body.Bytes(), []byte("tampered")) {
		t.Fatal("corrupt content returned")
	}
}
