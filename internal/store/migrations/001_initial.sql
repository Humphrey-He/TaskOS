CREATE TABLE tasks (
 id TEXT PRIMARY KEY, current_run_id TEXT NOT NULL, goal TEXT NOT NULL,
 repository TEXT NOT NULL, state TEXT NOT NULL, created_at TEXT NOT NULL
);
CREATE TABLE workflow_runs (
 id TEXT PRIMARY KEY, task_id TEXT NOT NULL UNIQUE REFERENCES tasks(id),
 workflow_version TEXT NOT NULL, state TEXT NOT NULL,
 intent_digest TEXT NOT NULL, activity_budget INTEGER NOT NULL CHECK(activity_budget >= 2),
 used INTEGER NOT NULL DEFAULT 0 CHECK(used >= 0 AND used <= activity_budget),
 created_at TEXT NOT NULL
);
CREATE TABLE activities (
 id TEXT PRIMARY KEY, run_id TEXT NOT NULL REFERENCES workflow_runs(id),
 step INTEGER NOT NULL, capability TEXT NOT NULL,
 operation_id TEXT NOT NULL UNIQUE, phase TEXT NOT NULL,
 observation BLOB, UNIQUE(run_id,step)
);
CREATE TABLE activity_attempts (
 id TEXT PRIMARY KEY, activity_id TEXT NOT NULL REFERENCES activities(id),
 attempt_no INTEGER NOT NULL, dispatch_id TEXT NOT NULL UNIQUE,
 operation_id TEXT NOT NULL, started_at TEXT NOT NULL,
 UNIQUE(activity_id,attempt_no)
);
CREATE TABLE approvals (
 id TEXT PRIMARY KEY, run_id TEXT NOT NULL UNIQUE REFERENCES workflow_runs(id),
 intent_digest TEXT NOT NULL, decided_at TEXT NOT NULL
);
CREATE TABLE permission_grants (
 id TEXT PRIMARY KEY, run_id TEXT NOT NULL UNIQUE REFERENCES workflow_runs(id),
 approval_id TEXT NOT NULL REFERENCES approvals(id),
 resource TEXT NOT NULL, expires_at TEXT NOT NULL, revoked INTEGER NOT NULL DEFAULT 0,
 max_invocations INTEGER NOT NULL, used INTEGER NOT NULL DEFAULT 0,
 CHECK(used >= 0 AND used <= max_invocations)
);
CREATE TABLE task_events (
 id INTEGER PRIMARY KEY AUTOINCREMENT, task_id TEXT NOT NULL REFERENCES tasks(id),
 sequence INTEGER NOT NULL, event_type TEXT NOT NULL, activity_id TEXT NOT NULL,
 occurred_at TEXT NOT NULL, payload BLOB NOT NULL, UNIQUE(task_id,sequence)
);
CREATE TABLE artifacts (
 id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES tasks(id),
 activity_id TEXT NOT NULL REFERENCES activities(id), content_hash TEXT NOT NULL,
 size INTEGER NOT NULL, storage_path TEXT NOT NULL, created_at TEXT NOT NULL,
 UNIQUE(activity_id,content_hash)
);
CREATE INDEX runs_state_created ON workflow_runs(state,created_at);
CREATE INDEX events_task_sequence ON task_events(task_id,sequence);
PRAGMA user_version=1;
