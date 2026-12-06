package executor_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"taskos/internal/domain"
	"taskos/internal/executor"
	"taskos/internal/policy"
	"taskos/internal/testutil"
)

func TestChildEnvironmentDoesNotInheritCredentials(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "test-secret")
	t.Setenv("OPENAI_API_KEY", "test-secret")
	t.Setenv("GIT_SSH_COMMAND", "malicious")
	env := strings.Join(executor.CleanEnvironment(t.TempDir()), "\n")
	if strings.Contains(env, "test-secret") || strings.Contains(env, "GIT_SSH_COMMAND") {
		t.Fatal("credential or injected Git setting inherited")
	}
	if !strings.Contains(env, "GIT_CONFIG_NOSYSTEM=1") {
		t.Fatal("system configuration was not disabled")
	}
}
func TestUnknownCapabilityCannotExecute(t *testing.T) {
	repo := testutil.Repo(t)
	e, err := executor.New(policy.Policy{Roots: []string{repo}}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.Invoke(context.Background(), domain.Task{Repository: repo}, domain.Activity{Capability: "process.execute"}, nil)
	if domain.Code(err) != "CAPABILITY_UNAVAILABLE" {
		t.Fatal(err)
	}
}
func TestContentAddressedReportIsIdempotent(t *testing.T) {
	root := t.TempDir()
	task := domain.Task{ID: "task"}
	a := domain.Activity{ID: "activity", OperationID: "stable-operation"}
	one, err := executor.SaveReport(root, task, a, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	two, err := executor.SaveReport(root, task, a, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if one.ID != two.ID || one.Hash != two.Hash || one.Path != two.Path {
		t.Fatal("same operation and report did not converge")
	}
	if err = os.WriteFile(one.Path, []byte("corrupted"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = executor.SaveReport(root, task, a, []byte("{}")); domain.Code(err) != "ARTIFACT_CORRUPT" {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(one.Path), ".pending-*"))
	if len(files) != 0 {
		t.Fatal("temporary files left behind")
	}
}
