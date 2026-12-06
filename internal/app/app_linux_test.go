package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"taskos/internal/app"
	"taskos/internal/config"
	"taskos/internal/domain"
	"taskos/internal/store"
	"taskos/internal/testutil"
)

func TestLinuxLifecycleHTTPUnixAndRestart(t *testing.T) {
	root, err := os.MkdirTemp("", "taskos-app-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	repo := testutil.Repo(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	cfg := config.Config{DataDir: root, AllowedRoots: []string{repo}, HTTPAddr: addr}
	hc := &http.Client{Timeout: 2 * time.Second}
	base := "http://" + addr
	start := func() func() {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- app.Run(ctx, cfg, log.New(io.Discard, "", 0)) }()
		stop := func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(10 * time.Second):
				t.Error("daemon shutdown timed out")
			}
		}
		for range 100 {
			select {
			case err := <-done:
				cancel()
				t.Fatalf("daemon failed to start: %v", err)
			default:
			}
			r, e := hc.Get(base + "/healthz")
			if e == nil {
				r.Body.Close()
				if r.StatusCode == 200 {
					return stop
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		stop()
		t.Fatal("daemon startup timeout")
		return func() {}
	}
	stop := start()
	stopped := false
	defer func() {
		if !stopped {
			stop()
		}
	}()
	token, err := cfg.Token(false)
	if err != nil {
		t.Fatal(err)
	}
	call := func(client *http.Client, baseURL, method, path string, input any) []byte {
		var body io.Reader
		if input != nil {
			b, e := json.Marshal(input)
			if e != nil {
				t.Fatal(e)
			}
			body = bytes.NewReader(b)
		}
		req, e := http.NewRequest(method, baseURL+path, body)
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, e := io.ReadAll(res.Body)
		if e != nil || res.StatusCode >= 400 {
			t.Fatalf("API %s: %d %s %v", path, res.StatusCode, b, e)
		}
		return b
	}
	unauth, err := hc.Get(base + "/api/tasks")
	if err != nil {
		t.Fatal(err)
	}
	unauth.Body.Close()
	if unauth.StatusCode != 401 {
		t.Fatal("management API accepted unauthenticated request")
	}
	var task domain.Task
	if err = json.Unmarshal(call(hc, base, "POST", "/api/tasks", domain.Input{Goal: "native Linux report", Repository: repo, Budget: 2}), &task); err != nil {
		t.Fatal(err)
	}
	call(hc, base, "POST", "/api/tasks/"+task.ID+"/approve", map[string]string{"intent_digest": task.IntentDigest})
	var detail domain.Detail
	for range 100 {
		if err = json.Unmarshal(call(hc, base, "GET", "/api/tasks/"+task.ID, nil), &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Task.State == domain.Succeeded {
			break
		}
		if detail.Task.State == domain.Failed || detail.Task.State == domain.NeedsReconciliation {
			t.Fatal(detail.Task.State)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if detail.Task.State != domain.Succeeded || len(detail.Artifacts) != 1 {
		t.Fatalf("workflow did not finish: %+v", detail.Task)
	}
	unix := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", cfg.Socket())
	}}}
	call(unix, "http://unix", "GET", "/api/tasks/"+task.ID, nil)
	data := call(hc, base, "GET", "/api/artifacts/"+detail.Artifacts[0].ID, nil)
	hash := sha256.Sum256(data)
	if hex.EncodeToString(hash[:]) != detail.Artifacts[0].Hash {
		t.Fatal("downloaded artifact hash mismatch")
	}
	unix.CloseIdleConnections()
	hc.CloseIdleConnections()
	stop()
	stopped = true
	stop = start()
	stopped = false
	if err = json.Unmarshal(call(hc, base, "GET", "/api/tasks/"+task.ID, nil), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Task.State != domain.Succeeded || detail.Task.Used != 2 {
		t.Fatal("restart changed completed task")
	}
	stop()
	stopped = true
	db, err := store.Open(filepath.Join(root, "taskos.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var attempts int
	if err = db.DB.QueryRow("SELECT COUNT(*) FROM activity_attempts").Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 {
		t.Fatalf("duplicate attempts after restart: %d", attempts)
	}
}
