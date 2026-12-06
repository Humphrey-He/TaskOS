package policy_test

import (
	"os"
	"path/filepath"
	"testing"

	"taskos/internal/domain"
	"taskos/internal/policy"
	"taskos/internal/testutil"
)

func TestRepositoryScope(t *testing.T) {
	repo := testutil.Repo(t)
	p := policy.Policy{Roots: []string{repo}}
	if _, err := p.Repository(repo); err != nil {
		t.Fatal(err)
	}
	outside := testutil.Repo(t)
	if _, err := p.Repository(outside); domain.Code(err) != "PERMISSION_DENIED" {
		t.Fatalf("outside accepted: %v", err)
	}
	if _, err := p.Repository(filepath.Join(repo, "..")); domain.Code(err) != "PERMISSION_DENIED" {
		t.Fatalf("traversal accepted: %v", err)
	}
	link := filepath.Join(repo, "escape")
	if err := os.Symlink(outside, link); err == nil {
		if _, err := p.Repository(link); domain.Code(err) != "PERMISSION_DENIED" {
			t.Fatalf("symlink accepted: %v", err)
		}
	}
}
func TestWorktreeGitIndirectionRejected(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: /outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := (policy.Policy{Roots: []string{root}}).Repository(root); domain.Code(err) != "PERMISSION_DENIED" {
		t.Fatalf("gitdir indirection accepted: %v", err)
	}
}
