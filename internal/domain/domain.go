package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const WorkflowVersion = "repository-report/v1"

type State string

const (
	WaitingApproval     State = "WAITING_APPROVAL"
	Ready               State = "READY"
	Running             State = "RUNNING"
	Cancelling          State = "CANCELLING"
	Cancelled           State = "CANCELLED"
	Succeeded           State = "SUCCEEDED"
	Failed              State = "FAILED"
	NeedsReconciliation State = "NEEDS_RECONCILIATION"
)

type Phase string

const (
	Pending    Phase = "PENDING"
	Prepared   Phase = "PREPARED"
	Authorized Phase = "AUTHORIZED"
	Dispatched Phase = "DISPATCHED"
	Observed   Phase = "OBSERVED"
	Verified   Phase = "VERIFIED"
	Committed  Phase = "COMMITTED"
	Unknown    Phase = "UNKNOWN"
)

// Task status is a projection of its current Run. Activity phase is a separate
// persisted execution protocol, not another spelling of Task status.
type Task struct {
	ID              string `json:"id"`
	RunID           string `json:"run_id"`
	Goal            string `json:"goal"`
	Repository      string `json:"repository"`
	State           State  `json:"state"`
	IntentDigest    string `json:"intent_digest"`
	WorkflowVersion string `json:"workflow_version"`
	Budget          int    `json:"activity_budget"`
	Used            int    `json:"activities_used"`
	CreatedAt       string `json:"created_at"`
}

type Activity struct {
	ID          string          `json:"id"`
	RunID       string          `json:"run_id"`
	Step        int             `json:"step"`
	Capability  string          `json:"capability"`
	OperationID string          `json:"operation_id"`
	Phase       Phase           `json:"phase"`
	Observation json.RawMessage `json:"observation,omitempty"`
}

type Event struct {
	Sequence   int64           `json:"sequence"`
	Type       string          `json:"type"`
	ActivityID string          `json:"activity_id,omitempty"`
	At         string          `json:"at"`
	Data       json.RawMessage `json:"data"`
}

type Artifact struct {
	ID         string `json:"id"`
	TaskID     string `json:"task_id"`
	ActivityID string `json:"activity_id"`
	Hash       string `json:"sha256"`
	Size       int64  `json:"size"`
	Path       string `json:"-"`
	CreatedAt  string `json:"created_at"`
}

type Detail struct {
	Task       Task       `json:"task"`
	Activities []Activity `json:"activities"`
	Events     []Event    `json:"events"`
	Artifacts  []Artifact `json:"artifacts"`
}

type Input struct {
	Goal       string `json:"goal"`
	Repository string `json:"repository"`
	Budget     int    `json:"activity_budget"`
}

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string     { return e.Code + ": " + e.Message }
func E(code, message string) error { return &Error{code, message} }
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return "INTERNAL"
}
func ID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func Now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func Digest(value any) string {
	b, err := json.Marshal(value)
	if err != nil {
		panic(fmt.Sprintf("nonserializable internal intent: %v", err))
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func Terminal(s State) bool { return s == Succeeded || s == Failed || s == Cancelled }

func CanAdvance(from, to Phase) bool {
	switch from {
	case Pending:
		return to == Prepared
	case Prepared:
		return to == Authorized
	case Dispatched:
		return to == Observed
	case Observed:
		return to == Verified
	case Verified:
		return to == Committed
	}
	return false // AUTHORIZED -> DISPATCHED requires the admission transaction
}
