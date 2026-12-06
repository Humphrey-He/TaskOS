package executor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"taskos/internal/domain"
	"taskos/internal/policy"
)

type Result struct {
	OK         bool            `json:"ok"`
	Kind       string          `json:"kind"`
	Repository string          `json:"repository,omitempty"`
	Head       string          `json:"head,omitempty"`
	Status     string          `json:"status,omitempty"`
	ObservedAt string          `json:"observed_at"`
	ErrorCode  string          `json:"error_code,omitempty"`
	Report     json.RawMessage `json:"report,omitempty"`
}
type Executor interface {
	Invoke(context.Context, domain.Task, domain.Activity, []domain.Activity) (Result, error)
}
type Builtin struct {
	Policy policy.Policy
	Home   string
	Git    string
}

func New(p policy.Policy, home string) (*Builtin, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("git is required: %w", err)
	}
	git, err = filepath.Abs(git)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(home, 0700); err != nil {
		return nil, err
	}
	return &Builtin{p, home, git}, nil
}
func CleanEnvironment(home string) []string {
	env := []string{"HOME=" + home, "USERPROFILE=" + home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C", "LANG=C"}
	for _, key := range []string{"PATH", "SYSTEMROOT", "WINDIR", "TEMP", "TMP"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

type limitedBuffer struct {
	bytes.Buffer
	exceeded bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	space := 64*1024 - b.Len()
	if len(p) > space {
		b.exceeded = true
		p = p[:max(space, 0)]
	}
	_, _ = b.Buffer.Write(p)
	return n, nil
}
func (e *Builtin) git(ctx context.Context, repo string, args ...string) (string, error) {
	base := []string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.untrackedCache=false", "-C", repo}
	cmd := exec.CommandContext(ctx, e.Git, append(base, args...)...)
	cmd.Env = CleanEnvironment(e.Home)
	cmd.Dir = e.Home
	cmd.WaitDelay = time.Second
	var out, stderr limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	if out.exceeded || stderr.exceeded {
		return "", domain.E("OUTPUT_LIMIT", "git output exceeded 64 KiB")
	}
	// External stderr is deliberately not returned into API errors or logs.
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}
func (e *Builtin) Invoke(parent context.Context, t domain.Task, a domain.Activity, all []domain.Activity) (Result, error) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	result := Result{Kind: a.Capability, ObservedAt: domain.Now()}
	repo, err := e.Policy.Repository(t.Repository)
	if err != nil {
		result.ErrorCode = domain.Code(err)
		return result, err
	}
	switch a.Capability {
	case "repository.inspect/v1":
		top, err := e.git(ctx, repo, "rev-parse", "--show-toplevel")
		if err != nil {
			result.ErrorCode = "GIT_FAILED"
			return result, domain.E("GIT_FAILED", "cannot inspect repository root")
		}
		real, err := policy.Canonical(top)
		if err != nil || real != repo {
			result.ErrorCode = "RESOURCE_CONFLICT"
			return result, domain.E("RESOURCE_CONFLICT", "repository identity changed")
		}
		status, err := e.git(ctx, repo, "status", "--porcelain=v1", "--untracked-files=no")
		if err != nil {
			result.ErrorCode = "GIT_FAILED"
			return result, domain.E("GIT_FAILED", "cannot read repository status")
		}
		head, err := e.git(ctx, repo, "rev-parse", "--verify", "HEAD")
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				result.ErrorCode = "GIT_FAILED"
				return result, domain.E("GIT_FAILED", "cannot observe repository revision")
			}
			head = "UNBORN"
		}
		result.OK = true
		result.Repository = repo
		result.Head = head
		result.Status = status
		return result, nil
	case "artifact.report/v1":
		if len(all) < 1 || all[0].Phase != domain.Committed {
			return result, domain.E("STATE_CONFLICT", "repository observation is not committed")
		}
		var observation Result
		if err := json.Unmarshal(all[0].Observation, &observation); err != nil || !observation.OK {
			return result, domain.E("VERIFY_FAILED", "invalid repository observation")
		}
		report := struct {
			Workflow          string `json:"workflow"`
			TaskID            string `json:"task_id"`
			RunID             string `json:"run_id"`
			Goal              string `json:"goal"`
			SourceOperationID string `json:"source_operation_id"`
			Repository        Result `json:"repository_observation"`
			Limits            string `json:"limits"`
		}{domain.WorkflowVersion, t.ID, t.RunID, t.Goal, all[0].OperationID, observation, "M0 read-only metadata report; no model inference, patch application, or arbitrary command execution"}
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return result, err
		}
		result.OK = true
		result.Report = data
		return result, nil
	default:
		result.ErrorCode = "CAPABILITY_UNAVAILABLE"
		return result, domain.E("CAPABILITY_UNAVAILABLE", "capability is not in the built-in M0 allowlist")
	}
}
func Verify(a domain.Activity, r Result) error {
	if !r.OK || r.Kind != a.Capability {
		return domain.E("VERIFY_FAILED", "observation failed deterministic validation")
	}
	switch a.Capability {
	case "repository.inspect/v1":
		if r.Repository == "" || r.Head == "" {
			return domain.E("VERIFY_FAILED", "repository evidence is incomplete")
		}
	case "artifact.report/v1":
		if !json.Valid(r.Report) {
			return domain.E("VERIFY_FAILED", "report is not valid JSON")
		}
	default:
		return domain.E("CAPABILITY_UNAVAILABLE", "unknown capability")
	}
	return nil
}
func SaveReport(root string, t domain.Task, a domain.Activity, report []byte) (domain.Artifact, error) {
	// RawMessage observation serialization can remove whitespace. Normalize
	// report bytes before hashing so crash recovery recreates the same object.
	var compact bytes.Buffer
	if err := json.Compact(&compact, report); err != nil {
		return domain.Artifact{}, domain.E("VERIFY_FAILED", "report is not valid JSON")
	}
	report = compact.Bytes()
	sum := sha256.Sum256(report)
	hash := hex.EncodeToString(sum[:])
	dir := filepath.Join(root, "artifacts", "sha256", hash[:2])
	if err := os.MkdirAll(dir, 0700); err != nil {
		return domain.Artifact{}, err
	}
	path := filepath.Join(dir, hash+".json")
	if old, err := os.ReadFile(path); err == nil {
		if !bytes.Equal(old, report) {
			return domain.Artifact{}, domain.E("ARTIFACT_CORRUPT", "existing content does not match its hash")
		}
	} else {
		if !errors.Is(err, os.ErrNotExist) {
			return domain.Artifact{}, err
		}
		f, err := os.CreateTemp(dir, ".pending-")
		if err != nil {
			return domain.Artifact{}, err
		}
		temp := f.Name()
		defer os.Remove(temp)
		if err = f.Chmod(0600); err == nil {
			_, err = f.Write(report)
		}
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			return domain.Artifact{}, err
		}
		if err = os.Rename(temp, path); err != nil {
			return domain.Artifact{}, err
		}
		if runtime.GOOS == "linux" {
			d, err := os.Open(dir)
			if err != nil {
				return domain.Artifact{}, err
			}
			err = d.Sync()
			d.Close()
			if err != nil {
				return domain.Artifact{}, err
			}
		}
	}
	return domain.Artifact{ID: domain.Digest(a.OperationID), TaskID: t.ID, ActivityID: a.ID, Hash: hash, Size: int64(len(report)), Path: path, CreatedAt: domain.Now()}, nil
}
