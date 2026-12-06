package store_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"taskos/internal/domain"
	"taskos/internal/store"
	"taskos/internal/testutil"
)

func TestConcurrentDispatchHasOneWinner(t *testing.T) {
	s, _ := testutil.DB(t)
	task, a := testutil.Claimed(t, s, "/fixture")
	testutil.Authorized(t, s, task, a)
	var wg sync.WaitGroup
	var winners atomic.Int32
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.Dispatch(task, a) == nil {
				winners.Add(1)
			}
		}()
	}
	wg.Wait()
	if winners.Load() != 1 {
		t.Fatal(winners.Load())
	}
	current, _ := s.Get(task.ID)
	if current.Used != 1 {
		t.Fatal(current.Used)
	}
}
func TestGrantCannotDispatchAnotherRunsActivity(t *testing.T) {
	s, _ := testutil.DB(t)
	one, a := testutil.Claimed(t, s, "/one")
	testutil.Authorized(t, s, one, a)
	two, b := testutil.Claimed(t, s, "/two")
	testutil.Authorized(t, s, two, b)
	if err := s.Dispatch(one, b); domain.Code(err) != "STATE_CONFLICT" {
		t.Fatal(err)
	}
	current, _ := s.Get(one.ID)
	if current.Used != 0 {
		t.Fatal("cross-run attempt consumed budget")
	}
}
func TestEmbeddedSQLiteFeatures(t *testing.T) {
	s, _ := testutil.DB(t)
	var mode string
	if err := s.DB.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("WAL mode: %s %v", mode, err)
	}
	if _, err := s.DB.Exec("CREATE VIRTUAL TABLE temp.fts_probe USING fts5(content)"); err != nil {
		t.Fatal("embedded driver lacks FTS5:", err)
	}
}

func TestApprovalAndDispatchAreAtomic(t *testing.T) {
	s, _ := testutil.DB(t)
	task := testutil.Task(t, s, "/fixture")
	if err := s.Approve(task.ID, "changed-intent"); domain.Code(err) != "INTENT_MISMATCH" {
		t.Fatalf("approval: %v", err)
	}
	current, _ := s.Get(task.ID)
	if current.State != domain.WaitingApproval {
		t.Fatal(current.State)
	}
	if err := s.Approve(task.ID, task.IntentDigest); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.Claim()
	if err != nil || claimed == nil {
		t.Fatal(err)
	}
	activities, _ := s.Activities(task.RunID)
	a := activities[0]
	testutil.Authorized(t, s, *claimed, a)
	if err = s.Dispatch(*claimed, a); err != nil {
		t.Fatal(err)
	}
	if err = s.Dispatch(*claimed, a); domain.Code(err) != "STATE_CONFLICT" {
		t.Fatalf("duplicate dispatch: %v", err)
	}
	current, _ = s.Get(task.ID)
	if current.Used != 1 {
		t.Fatalf("used=%d", current.Used)
	}
	var attempts, used int
	s.DB.QueryRow("SELECT COUNT(*) FROM activity_attempts").Scan(&attempts)
	s.DB.QueryRow("SELECT used FROM permission_grants").Scan(&used)
	if attempts != 1 || used != 1 {
		t.Fatalf("attempts=%d grant used=%d", attempts, used)
	}
	d, err := s.Detail(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for i, ev := range d.Events {
		if ev.Sequence != int64(i+1) {
			t.Fatal("event sequence gap")
		}
	}
}
func TestGrantChecksBeforeDispatch(t *testing.T) {
	for _, mutation := range []string{"UPDATE permission_grants SET revoked=1", "UPDATE permission_grants SET expires_at='2000-01-01T00:00:00Z'", "UPDATE permission_grants SET resource='/other'"} {
		t.Run(mutation, func(t *testing.T) {
			s, _ := testutil.DB(t)
			task, a := testutil.Claimed(t, s, "/fixture")
			testutil.Authorized(t, s, task, a)
			if _, err := s.DB.Exec(mutation); err != nil {
				t.Fatal(err)
			}
			if err := s.Dispatch(task, a); domain.Code(err) != "PERMISSION_DENIED" {
				t.Fatalf("dispatch: %v", err)
			}
			current, _ := s.Get(task.ID)
			if current.Used != 0 {
				t.Fatal("denied dispatch consumed budget")
			}
		})
	}
}
func TestBudgetAdmissionCannotOverspend(t *testing.T) {
	s, _ := testutil.DB(t)
	task, a := testutil.Claimed(t, s, "/fixture")
	testutil.Authorized(t, s, task, a)
	if _, err := s.DB.Exec("UPDATE workflow_runs SET used=activity_budget"); err != nil {
		t.Fatal(err)
	}
	if err := s.Dispatch(task, a); domain.Code(err) != "BUDGET_EXCEEDED" {
		t.Fatal(err)
	}
	var attempts int
	s.DB.QueryRow("SELECT COUNT(*) FROM activity_attempts").Scan(&attempts)
	if attempts != 0 {
		t.Fatal("over-budget dispatch produced attempt")
	}
}
func TestCancelDoesNotConcealUnknownOperation(t *testing.T) {
	s, _ := testutil.DB(t)
	task, a := testutil.Claimed(t, s, "/fixture")
	testutil.Authorized(t, s, task, a)
	if err := s.Dispatch(task, a); err != nil {
		t.Fatal(err)
	}
	if err := s.Cancel(task.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(task, domain.Cancelled, "cancel"); err != nil {
		t.Fatal(err)
	}
	current, _ := s.Get(task.ID)
	if current.State != domain.NeedsReconciliation {
		t.Fatalf("uncertain operation was hidden: %s", current.State)
	}
	if err := s.Cancel(task.ID); domain.Code(err) != "RECOVERY_REQUIRED" {
		t.Fatal(err)
	}
}
func TestCrashWithoutObservation(t *testing.T) {
	if path := os.Getenv("TASKOS_TEST_CRASH_DB"); path != "" {
		s, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		task, a := testutil.Claimed(t, s, "/fixture")
		testutil.Authorized(t, s, task, a)
		if err = s.Dispatch(task, a); err != nil {
			t.Fatal(err)
		}
		os.Exit(42) // intentionally bypass Close and all deferred cleanup
	}
	path := filepath.Join(t.TempDir(), "crash.db")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestCrashWithoutObservation$")
	cmd.Env = append(os.Environ(), "TASKOS_TEST_CRASH_DB="+path)
	err = cmd.Run()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 42 {
		t.Fatalf("unexpected helper result: %v", err)
	}
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	before, _ := s.List()
	if len(before) != 1 || before[0].State != domain.Running {
		t.Fatal(before)
	}
	if err = s.Recover(); err != nil {
		t.Fatal(err)
	}
	after, _ := s.List()
	if after[0].State != domain.NeedsReconciliation {
		t.Fatal(after[0].State)
	}
	a, _ := s.Activities(after[0].RunID)
	if a[0].Phase != domain.Unknown {
		t.Fatal(a[0].Phase)
	}
	if claimed, err := s.Claim(); err != nil || claimed != nil {
		t.Fatal("unknown operation was requeued")
	}
	var n int
	s.DB.QueryRow("SELECT COUNT(*) FROM activity_attempts").Scan(&n)
	if n != 1 {
		t.Fatal(n)
	}
}
func TestSchemaRejectsNewerVersion(t *testing.T) {
	s, root := testutil.DB(t)
	if _, err := s.DB.Exec("PRAGMA user_version=99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if next, err := store.Open(filepath.Join(root, "taskos.db")); err == nil {
		next.Close()
		t.Fatal("newer schema accepted")
	}
}
