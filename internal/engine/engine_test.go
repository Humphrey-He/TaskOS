package engine_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"taskos/internal/domain"
	"taskos/internal/engine"
	"taskos/internal/executor"
	"taskos/internal/policy"
	"taskos/internal/store"
	"taskos/internal/testutil"
)

type counter struct {
	inner executor.Executor
	calls map[string]int
}

func TestUnknownWorkflowVersionCannotExecute(t *testing.T) {
	repo := testutil.Repo(t)
	s, root := testutil.DB(t)
	task := testutil.Task(t, s, repo)
	if err := s.Approve(task.ID, task.IntentDigest); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE workflow_runs SET workflow_version='unsupported/v2' WHERE id=?", task.RunID); err != nil {
		t.Fatal(err)
	}
	ex, err := executor.New(policy.Policy{Roots: []string{repo}}, filepath.Join(root, "home"))
	if err != nil {
		t.Fatal(err)
	}
	c := &counter{ex, map[string]int{}}
	e := engine.Engine{Store: s, Executor: c, DataDir: root}
	if err = e.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	d, err := s.Detail(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Task.State != domain.Failed || d.Task.Used != 0 || len(c.calls) != 0 {
		t.Fatal("unknown workflow was executed")
	}
}

func (c *counter) Invoke(ctx context.Context, t domain.Task, a domain.Activity, all []domain.Activity) (executor.Result, error) {
	c.calls[a.Capability]++
	return c.inner.Invoke(ctx, t, a, all)
}
func TestGoldenPathAndNoDuplicateDispatch(t *testing.T) {
	repo := testutil.Repo(t)
	s, root := testutil.DB(t)
	task := testutil.Task(t, s, repo)
	if err := s.Approve(task.ID, task.IntentDigest); err != nil {
		t.Fatal(err)
	}
	ex, err := executor.New(policy.Policy{Roots: []string{repo}}, filepath.Join(root, "home"))
	if err != nil {
		t.Fatal(err)
	}
	count := &counter{ex, map[string]int{}}
	e := engine.Engine{Store: s, Executor: count, DataDir: root}
	if err = e.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err = e.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	d, err := s.Detail(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Task.State != domain.Succeeded || d.Task.Used != 2 || len(d.Artifacts) != 1 {
		t.Fatalf("%+v", d)
	}
	if count.calls["repository.inspect/v1"] != 1 || count.calls["artifact.report/v1"] != 1 {
		t.Fatal(count.calls)
	}
	for _, a := range d.Activities {
		if a.Phase != domain.Committed {
			t.Fatal(a.Phase)
		}
	}
	data, err := os.ReadFile(d.Artifacts[0].Path)
	if err != nil || !json.Valid(data) {
		t.Fatalf("report: %v", err)
	}
}
func TestRecoveryReusesSavedObservation(t *testing.T) {
	repo := testutil.Repo(t)
	s, root := testutil.DB(t)
	task, a := testutil.Claimed(t, s, repo)
	testutil.Authorized(t, s, task, a)
	ex, err := executor.New(policy.Policy{Roots: []string{repo}}, filepath.Join(root, "home"))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Dispatch(task, a); err != nil {
		t.Fatal(err)
	}
	result, err := ex.Invoke(context.Background(), task, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(result)
	if err = s.Advance(task, a, domain.Dispatched, domain.Observed, data); err != nil {
		t.Fatal(err)
	}
	s.Close()
	next, err := store.Open(filepath.Join(root, "taskos.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if err = next.Recover(); err != nil {
		t.Fatal(err)
	}
	count := &counter{ex, map[string]int{}}
	e := engine.Engine{Store: next, Executor: count, DataDir: root}
	if err = e.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if count.calls["repository.inspect/v1"] != 0 || count.calls["artifact.report/v1"] != 1 {
		t.Fatal(count.calls)
	}
	d, _ := next.Detail(task.ID)
	if d.Task.State != domain.Succeeded || d.Task.Used != 2 {
		t.Fatalf("%+v", d.Task)
	}
}

func TestRecoveryAfterReportFileBeforeMetadata(t *testing.T) {
	repo := testutil.Repo(t)
	s, root := testutil.DB(t)
	task, first := testutil.Claimed(t, s, repo)
	ex, err := executor.New(policy.Policy{Roots: []string{repo}}, filepath.Join(root, "home"))
	if err != nil {
		t.Fatal(err)
	}
	observe := func(a domain.Activity) executor.Result {
		testutil.Authorized(t, s, task, a)
		if err := s.Dispatch(task, a); err != nil {
			t.Fatal(err)
		}
		all, _ := s.Activities(task.RunID)
		result, err := ex.Invoke(context.Background(), task, a, all)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(result)
		if err = s.Advance(task, a, domain.Dispatched, domain.Observed, data); err != nil {
			t.Fatal(err)
		}
		if err = executor.Verify(a, result); err != nil {
			t.Fatal(err)
		}
		if err = s.Advance(task, a, domain.Observed, domain.Verified, nil); err != nil {
			t.Fatal(err)
		}
		return result
	}
	observe(first)
	if err = s.Advance(task, first, domain.Verified, domain.Committed, nil); err != nil {
		t.Fatal(err)
	}
	all, _ := s.Activities(task.RunID)
	second := all[1]
	result := observe(second)
	original, err := executor.SaveReport(root, task, second, result.Report)
	if err != nil {
		t.Fatal(err)
	}
	s.Close() // report exists, but metadata and COMMITTED have not been persisted
	next, err := store.Open(filepath.Join(root, "taskos.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if err = next.Recover(); err != nil {
		t.Fatal(err)
	}
	count := &counter{ex, map[string]int{}}
	e := engine.Engine{Store: next, Executor: count, DataDir: root}
	if err = e.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	d, err := next.Detail(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Task.State != domain.Succeeded || len(d.Artifacts) != 1 || d.Artifacts[0].Hash != original.Hash {
		t.Fatal(d)
	}
	if len(count.calls) != 0 {
		t.Fatal("recovery re-invoked executor:", count.calls)
	}
}

type blocking struct{ started, release chan struct{} }

func (b *blocking) Invoke(_ context.Context, t domain.Task, a domain.Activity, _ []domain.Activity) (executor.Result, error) {
	close(b.started)
	<-b.release
	return executor.Result{OK: true, Kind: a.Capability, Repository: t.Repository, Head: "fixture", ObservedAt: domain.Now()}, nil
}
func TestInFlightCancellationRetainsObservation(t *testing.T) {
	repo := testutil.Repo(t)
	s, root := testutil.DB(t)
	task := testutil.Task(t, s, repo)
	if err := s.Approve(task.ID, task.IntentDigest); err != nil {
		t.Fatal(err)
	}
	b := &blocking{make(chan struct{}), make(chan struct{})}
	e := engine.Engine{Store: s, Executor: b, DataDir: root}
	done := make(chan error, 1)
	go func() { done <- e.RunOnce(context.Background()) }()
	select {
	case <-b.started:
	case err := <-done:
		t.Fatalf("engine ended before invocation: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("engine did not start invocation")
	}
	if err := s.Cancel(task.ID); err != nil {
		t.Fatal(err)
	}
	close(b.release)
	<-done
	d, err := s.Detail(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Task.State != domain.Cancelled {
		t.Fatal(d.Task.State)
	}
	if d.Activities[0].Phase != domain.Observed || len(d.Activities[0].Observation) == 0 {
		t.Fatal("cancel discarded observed result")
	}
}
