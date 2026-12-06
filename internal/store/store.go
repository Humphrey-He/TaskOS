package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
	"taskos/internal/domain"
)

//go:embed migrations/001_initial.sql
var migration string

type Store struct{ DB *sql.DB }

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // short transactions serialize admission and budget use
	fail := func(err error) (*Store, error) { db.Close(); return nil, err }
	for _, q := range []string{"PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL", "PRAGMA synchronous=FULL"} {
		if _, err = db.Exec(q); err != nil {
			return fail(err)
		}
	}
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fail(err)
	}
	if version > 1 {
		return fail(fmt.Errorf("database schema %d is newer than supported version 1", version))
	}
	if version == 0 {
		tx, e := db.Begin()
		if e != nil {
			return fail(e)
		}
		if _, e = tx.Exec(migration); e != nil {
			tx.Rollback()
			return fail(e)
		}
		if e = tx.Commit(); e != nil {
			return fail(e)
		}
	}
	if err = os.Chmod(path, 0600); err != nil {
		return fail(err)
	}
	return &Store{db}, nil
}
func (s *Store) Close() error { return s.DB.Close() }
func (s *Store) transaction(fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
func event(tx *sql.Tx, taskID, typ, activityID string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO task_events(task_id,sequence,event_type,activity_id,occurred_at,payload) SELECT ?,COALESCE(MAX(sequence),0)+1,?,?,?,? FROM task_events WHERE task_id=?", taskID, typ, activityID, domain.Now(), b, taskID)
	return err
}
func state(tx *sql.Tx, taskID string, next domain.State) error {
	if _, err := tx.Exec("UPDATE tasks SET state=? WHERE id=?", next, taskID); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE workflow_runs SET state=? WHERE task_id=?", next, taskID)
	return err
}

const taskQuery = "SELECT t.id,r.id,t.goal,t.repository,t.state,r.intent_digest,r.workflow_version,r.activity_budget,r.used,t.created_at FROM tasks t JOIN workflow_runs r ON r.id=t.current_run_id"

type scanner interface{ Scan(...any) error }

func scanTask(r scanner) (t domain.Task, err error) {
	err = r.Scan(&t.ID, &t.RunID, &t.Goal, &t.Repository, &t.State, &t.IntentDigest, &t.WorkflowVersion, &t.Budget, &t.Used, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = domain.E("NOT_FOUND", "task not found")
	}
	return
}
func (s *Store) Get(id string) (domain.Task, error) {
	return scanTask(s.DB.QueryRow(taskQuery+" WHERE t.id=?", id))
}
func (s *Store) List() ([]domain.Task, error) {
	rows, err := s.DB.Query(taskQuery + " ORDER BY t.created_at DESC LIMIT 200")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.Task{}
	for rows.Next() {
		t, e := scanTask(rows)
		if e != nil {
			return nil, e
		}
		items = append(items, t)
	}
	return items, rows.Err()
}
func (s *Store) Create(input domain.Input) (domain.Task, error) {
	t := domain.Task{ID: domain.ID(), RunID: domain.ID(), Goal: input.Goal, Repository: input.Repository, State: domain.WaitingApproval, WorkflowVersion: domain.WorkflowVersion, Budget: input.Budget, CreatedAt: domain.Now()}
	t.IntentDigest = domain.Digest(struct {
		Goal, Repository, Workflow string
		Budget                     int
	}{t.Goal, t.Repository, t.WorkflowVersion, t.Budget})
	err := s.transaction(func(tx *sql.Tx) error {
		if _, err := tx.Exec("INSERT INTO tasks VALUES(?,?,?,?,?,?)", t.ID, t.RunID, t.Goal, t.Repository, t.State, t.CreatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO workflow_runs VALUES(?,?,?,?,?,?,0,?)", t.RunID, t.ID, t.WorkflowVersion, t.State, t.IntentDigest, t.Budget, t.CreatedAt); err != nil {
			return err
		}
		for i, capability := range []string{"repository.inspect/v1", "artifact.report/v1"} {
			if _, err := tx.Exec("INSERT INTO activities(id,run_id,step,capability,operation_id,phase) VALUES(?,?,?,?,?,?)", domain.ID(), t.RunID, i, capability, domain.ID(), domain.Pending); err != nil {
				return err
			}
		}
		return event(tx, t.ID, "task.created", "", map[string]any{"workflow": t.WorkflowVersion, "intent_digest": t.IntentDigest, "capabilities": []string{"repository.inspect/v1", "artifact.report/v1"}})
	})
	return t, err
}
func (s *Store) Approve(id, digest string) error {
	return s.transaction(func(tx *sql.Tx) error {
		t, err := scanTask(tx.QueryRow(taskQuery+" WHERE t.id=?", id))
		if err != nil {
			return err
		}
		if t.State != domain.WaitingApproval {
			return domain.E("STATE_CONFLICT", "task is not awaiting approval")
		}
		if digest != t.IntentDigest {
			return domain.E("INTENT_MISMATCH", "approval does not match immutable execution intent")
		}
		approval, grant := domain.ID(), domain.ID()
		if _, err = tx.Exec("INSERT INTO approvals VALUES(?,?,?,?)", approval, t.RunID, digest, domain.Now()); err != nil {
			return err
		}
		expires := time.Now().UTC().Add(time.Hour).Format(time.RFC3339Nano)
		if _, err = tx.Exec("INSERT INTO permission_grants VALUES(?,?,?,?,?,0,?,0)", grant, t.RunID, approval, t.Repository, expires, t.Budget); err != nil {
			return err
		}
		if err = state(tx, id, domain.Ready); err != nil {
			return err
		}
		return event(tx, id, "approval.granted", "", map[string]string{"grant_id": grant, "intent_digest": digest, "expires_at": expires})
	})
}
func (s *Store) Claim() (*domain.Task, error) {
	var task *domain.Task
	err := s.transaction(func(tx *sql.Tx) error {
		t, err := scanTask(tx.QueryRow(taskQuery+" WHERE t.state=? ORDER BY t.created_at LIMIT 1", domain.Ready))
		if domain.Code(err) == "NOT_FOUND" {
			return nil
		}
		if err != nil {
			return err
		}
		if err = state(tx, t.ID, domain.Running); err != nil {
			return err
		}
		t.State = domain.Running
		task = &t
		return event(tx, t.ID, "run.started", "", map[string]string{"run_id": t.RunID})
	})
	return task, err
}
func (s *Store) Activities(runID string) ([]domain.Activity, error) {
	rows, err := s.DB.Query("SELECT id,run_id,step,capability,operation_id,phase,observation FROM activities WHERE run_id=? ORDER BY step", runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.Activity{}
	for rows.Next() {
		var a domain.Activity
		var observation []byte
		if err = rows.Scan(&a.ID, &a.RunID, &a.Step, &a.Capability, &a.OperationID, &a.Phase, &observation); err != nil {
			return nil, err
		}
		a.Observation = json.RawMessage(observation)
		items = append(items, a)
	}
	return items, rows.Err()
}
func ensureRunning(tx *sql.Tx, task domain.Task) error {
	var st domain.State
	if err := tx.QueryRow("SELECT state FROM tasks WHERE id=? AND current_run_id=?", task.ID, task.RunID).Scan(&st); err != nil {
		return domain.E("STATE_CONFLICT", "task and run do not match")
	}
	if st != domain.Running {
		return domain.E("STATE_CONFLICT", "task is no longer running")
	}
	return nil
}
func (s *Store) Advance(t domain.Task, a domain.Activity, from, to domain.Phase, observation []byte) error {
	if a.RunID != t.RunID {
		return domain.E("STATE_CONFLICT", "activity belongs to another run")
	}
	if !domain.CanAdvance(from, to) {
		return domain.E("STATE_CONFLICT", "invalid activity transition")
	}
	if to == domain.Observed && !json.Valid(observation) {
		return domain.E("INVALID_ARGUMENT", "observation must be valid JSON")
	}
	return s.transaction(func(tx *sql.Tx) error {
		if from == domain.Dispatched && to == domain.Observed {
			var st domain.State
			if err := tx.QueryRow("SELECT state FROM tasks WHERE id=? AND current_run_id=?", t.ID, t.RunID).Scan(&st); err != nil {
				return err
			}
			if st != domain.Running && st != domain.Cancelling {
				return domain.E("STATE_CONFLICT", "task cannot accept observation")
			}
		} else if err := ensureRunning(tx, t); err != nil {
			return err
		}
		query := "UPDATE activities SET phase=? WHERE id=? AND run_id=? AND phase=?"
		args := []any{to, a.ID, t.RunID, from}
		if observation != nil {
			query = "UPDATE activities SET phase=?,observation=? WHERE id=? AND run_id=? AND phase=?"
			args = []any{to, observation, a.ID, t.RunID, from}
		}
		r, err := tx.Exec(query, args...)
		if err != nil {
			return err
		}
		n, _ := r.RowsAffected()
		if n != 1 {
			return domain.E("STATE_CONFLICT", "activity phase changed")
		}
		return event(tx, t.ID, "activity."+string(to), a.ID, map[string]string{"operation_id": a.OperationID})
	})
}
func (s *Store) Dispatch(t domain.Task, a domain.Activity) error {
	if a.RunID != t.RunID {
		return domain.E("STATE_CONFLICT", "activity belongs to another run")
	}
	return s.transaction(func(tx *sql.Tx) error {
		if err := ensureRunning(tx, t); err != nil {
			return err
		}
		var resource, expires string
		var revoked, used, max int
		if err := tx.QueryRow("SELECT resource,expires_at,revoked,used,max_invocations FROM permission_grants WHERE run_id=?", t.RunID).Scan(&resource, &expires, &revoked, &used, &max); err != nil {
			return domain.E("PERMISSION_DENIED", "grant missing")
		}
		exp, e := time.Parse(time.RFC3339Nano, expires)
		if e != nil || revoked != 0 || !exp.After(time.Now()) || resource != t.Repository {
			return domain.E("PERMISSION_DENIED", "grant expired, revoked, or mismatched")
		}
		if used >= max {
			return domain.E("BUDGET_EXCEEDED", "grant invocation budget exhausted")
		}
		result, err := tx.Exec("UPDATE workflow_runs SET used=used+1 WHERE id=? AND used<activity_budget", t.RunID)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		if n != 1 {
			return domain.E("BUDGET_EXCEEDED", "task activity budget exhausted")
		}
		result, err = tx.Exec("UPDATE activities SET phase=? WHERE id=? AND run_id=? AND operation_id=? AND phase=?", domain.Dispatched, a.ID, t.RunID, a.OperationID, domain.Authorized)
		if err != nil {
			return err
		}
		n, _ = result.RowsAffected()
		if n != 1 {
			return domain.E("STATE_CONFLICT", "activity was already dispatched")
		}
		if _, err = tx.Exec("UPDATE permission_grants SET used=used+1 WHERE run_id=?", t.RunID); err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO activity_attempts SELECT ?,?,COALESCE(MAX(attempt_no),0)+1,?,?,? FROM activity_attempts WHERE activity_id=?", domain.ID(), a.ID, domain.ID(), a.OperationID, domain.Now(), a.ID); err != nil {
			return err
		}
		return event(tx, t.ID, "activity.DISPATCHED", a.ID, map[string]string{"operation_id": a.OperationID})
	})
}
func (s *Store) Finish(t domain.Task, next domain.State, reason string) error {
	return s.transaction(func(tx *sql.Tx) error {
		var current domain.State
		if err := tx.QueryRow("SELECT state FROM tasks WHERE id=?", t.ID).Scan(&current); err != nil {
			return err
		}
		if domain.Terminal(current) {
			return nil
		}
		if current == domain.Cancelling {
			next = domain.Cancelled
		}
		var uncertain int
		if err := tx.QueryRow("SELECT COUNT(*) FROM activities WHERE run_id=? AND phase IN (?,?)", t.RunID, domain.Dispatched, domain.Unknown).Scan(&uncertain); err != nil {
			return err
		}
		if uncertain > 0 {
			next = domain.NeedsReconciliation
			if _, err := tx.Exec("UPDATE activities SET phase=? WHERE run_id=? AND phase=?", domain.Unknown, t.RunID, domain.Dispatched); err != nil {
				return err
			}
		}
		if next == domain.Succeeded {
			var unfinished int
			if err := tx.QueryRow("SELECT COUNT(*) FROM activities WHERE run_id=? AND phase<>?", t.RunID, domain.Committed).Scan(&unfinished); err != nil {
				return err
			}
			if unfinished != 0 {
				return domain.E("STATE_CONFLICT", "unfinished activities cannot succeed")
			}
		}
		if err := state(tx, t.ID, next); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE permission_grants SET revoked=1 WHERE run_id=?", t.RunID); err != nil {
			return err
		}
		return event(tx, t.ID, "run."+string(next), "", map[string]string{"reason": reason})
	})
}
func (s *Store) Cancel(id string) error {
	return s.transaction(func(tx *sql.Tx) error {
		t, err := scanTask(tx.QueryRow(taskQuery+" WHERE t.id=?", id))
		if err != nil {
			return err
		}
		if domain.Terminal(t.State) {
			return domain.E("STATE_CONFLICT", "task is terminal")
		}
		next := domain.Cancelled
		if t.State == domain.Running || t.State == domain.Cancelling {
			next = domain.Cancelling
		}
		if t.State == domain.NeedsReconciliation {
			return domain.E("RECOVERY_REQUIRED", "unknown operations require reconciliation before cancellation")
		}
		if err = state(tx, id, next); err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE permission_grants SET revoked=1 WHERE run_id=?", t.RunID); err != nil {
			return err
		}
		return event(tx, id, "task.cancel_requested", "", map[string]any{})
	})
}
func (s *Store) Recover() error {
	return s.transaction(func(tx *sql.Tx) error {
		rows, err := tx.Query("SELECT id,task_id,state FROM workflow_runs WHERE state IN (?,?)", domain.Running, domain.Cancelling)
		if err != nil {
			return err
		}
		type item struct {
			id, task string
			status   domain.State
		}
		items := []item{}
		for rows.Next() {
			var r item
			if err = rows.Scan(&r.id, &r.task, &r.status); err != nil {
				rows.Close()
				return err
			}
			items = append(items, r)
		}
		if err = rows.Close(); err != nil {
			return err
		}
		for _, r := range items {
			var uncertain int
			if err = tx.QueryRow("SELECT COUNT(*) FROM activities WHERE run_id=? AND phase=?", r.id, domain.Dispatched).Scan(&uncertain); err != nil {
				return err
			}
			next := domain.Ready
			if uncertain > 0 {
				next = domain.NeedsReconciliation
				if _, err = tx.Exec("UPDATE activities SET phase=? WHERE run_id=? AND phase=?", domain.Unknown, r.id, domain.Dispatched); err != nil {
					return err
				}
			}
			if r.status == domain.Cancelling && uncertain == 0 {
				next = domain.Cancelled
			}
			if err = state(tx, r.task, next); err != nil {
				return err
			}
			if next == domain.NeedsReconciliation || next == domain.Cancelled {
				if _, err = tx.Exec("UPDATE permission_grants SET revoked=1 WHERE run_id=?", r.id); err != nil {
					return err
				}
			}
			if err = event(tx, r.task, "recovery."+string(next), "", map[string]int{"unknown_operations": uncertain}); err != nil {
				return err
			}
		}
		return nil
	})
}
func (s *Store) SaveArtifact(a domain.Artifact) error {
	return s.transaction(func(tx *sql.Tx) error {
		result, err := tx.Exec("INSERT INTO artifacts VALUES(?,?,?,?,?,?,?) ON CONFLICT(activity_id,content_hash) DO NOTHING", a.ID, a.TaskID, a.ActivityID, a.Hash, a.Size, a.Path, a.CreatedAt)
		if err != nil {
			return err
		}
		count, _ := result.RowsAffected()
		if count == 0 {
			return nil
		}
		return event(tx, a.TaskID, "artifact.created", a.ActivityID, map[string]string{"artifact_id": a.ID, "sha256": a.Hash})
	})
}
func (s *Store) Artifact(id string) (a domain.Artifact, err error) {
	err = s.DB.QueryRow("SELECT id,task_id,activity_id,content_hash,size,storage_path,created_at FROM artifacts WHERE id=?", id).Scan(&a.ID, &a.TaskID, &a.ActivityID, &a.Hash, &a.Size, &a.Path, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = domain.E("NOT_FOUND", "artifact not found")
	}
	return
}
func (s *Store) Detail(id string) (d domain.Detail, err error) {
	d.Task, err = s.Get(id)
	if err != nil {
		return
	}
	d.Activities, err = s.Activities(d.Task.RunID)
	if err != nil {
		return
	}
	d.Events = []domain.Event{}
	d.Artifacts = []domain.Artifact{}
	rows, e := s.DB.Query("SELECT sequence,event_type,activity_id,occurred_at,payload FROM task_events WHERE task_id=? ORDER BY sequence LIMIT 1000", id)
	if e != nil {
		err = e
		return
	}
	for rows.Next() {
		var ev domain.Event
		var payload []byte
		if err = rows.Scan(&ev.Sequence, &ev.Type, &ev.ActivityID, &ev.At, &payload); err != nil {
			rows.Close()
			return
		}
		ev.Data = json.RawMessage(payload)
		d.Events = append(d.Events, ev)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return
	}
	rows, e = s.DB.Query("SELECT id,task_id,activity_id,content_hash,size,storage_path,created_at FROM artifacts WHERE task_id=?", id)
	if e != nil {
		err = e
		return
	}
	defer rows.Close()
	for rows.Next() {
		var a domain.Artifact
		if err = rows.Scan(&a.ID, &a.TaskID, &a.ActivityID, &a.Hash, &a.Size, &a.Path, &a.CreatedAt); err != nil {
			return
		}
		d.Artifacts = append(d.Artifacts, a)
	}
	err = rows.Err()
	return
}
