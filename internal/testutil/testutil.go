package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"taskos/internal/domain"
	"taskos/internal/store"
)

func Repo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repository")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "init", "-q", repo)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("TaskOS trusted test fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return repo
}
func DB(t *testing.T) (*store.Store, string) {
	t.Helper()
	root := t.TempDir()
	s, err := store.Open(filepath.Join(root, "taskos.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, root
}
func Task(t *testing.T, s *store.Store, repo string) domain.Task {
	t.Helper()
	task, err := s.Create(domain.Input{Goal: "metadata report", Repository: repo, Budget: 2})
	if err != nil {
		t.Fatal(err)
	}
	return task
}
func Claimed(t *testing.T, s *store.Store, repo string) (domain.Task, domain.Activity) {
	t.Helper()
	task := Task(t, s, repo)
	if err := s.Approve(task.ID, task.IntentDigest); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.Claim()
	if err != nil || claimed == nil {
		t.Fatalf("claim: %v", err)
	}
	activities, err := s.Activities(task.RunID)
	if err != nil {
		t.Fatal(err)
	}
	return *claimed, activities[0]
}
func Authorized(t *testing.T, s *store.Store, task domain.Task, a domain.Activity) {
	t.Helper()
	if err := s.Advance(task, a, domain.Pending, domain.Prepared, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Advance(task, a, domain.Prepared, domain.Authorized, nil); err != nil {
		t.Fatal(err)
	}
}
