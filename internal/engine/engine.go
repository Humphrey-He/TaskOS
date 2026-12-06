package engine

import (
	"context"
	"encoding/json"
	"time"

	"taskos/internal/domain"
	"taskos/internal/executor"
	"taskos/internal/store"
)

type Engine struct {
	Store    *store.Store
	Executor executor.Executor
	DataDir  string
}

func (e *Engine) Run(ctx context.Context, onError func(error)) {
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := e.RunOnce(ctx); err != nil && ctx.Err() == nil {
				onError(err)
			}
		}
	}
}
func (e *Engine) RunOnce(ctx context.Context) error {
	t, err := e.Store.Claim()
	if err != nil || t == nil {
		return err
	}
	if t.WorkflowVersion != domain.WorkflowVersion {
		return e.Store.Finish(*t, domain.Failed, "WORKFLOW_VERSION_UNSUPPORTED")
	}
	activities, err := e.Store.Activities(t.RunID)
	if err != nil {
		return err
	}
	for _, a := range activities {
		current, err := e.Store.Get(t.ID)
		if err != nil {
			return err
		}
		if current.State == domain.Cancelling {
			return e.Store.Finish(*t, domain.Cancelled, "cancelled at an activity boundary")
		}
		if ctx.Err() != nil {
			return ctx.Err()
		} // leave durable state for recovery
		if a.Phase == domain.Committed {
			continue
		}
		if a.Capability != "repository.inspect/v1" && a.Capability != "artifact.report/v1" {
			return e.Store.Finish(*t, domain.Failed, "CAPABILITY_UNAVAILABLE")
		}
		if a.Phase == domain.Pending {
			if err = e.Store.Advance(*t, a, domain.Pending, domain.Prepared, nil); err != nil {
				return e.fail(*t, err)
			}
			a.Phase = domain.Prepared
		}
		if a.Phase == domain.Prepared {
			if err = e.Store.Advance(*t, a, domain.Prepared, domain.Authorized, nil); err != nil {
				return e.fail(*t, err)
			}
			a.Phase = domain.Authorized
		}
		var result executor.Result
		if a.Phase == domain.Authorized {
			if err = e.Store.Dispatch(*t, a); err != nil {
				return e.fail(*t, err)
			}
			a.Phase = domain.Dispatched
			all, err := e.Store.Activities(t.RunID)
			if err != nil {
				return err
			}
			observation, invokeErr := e.Executor.Invoke(ctx, *t, a, all)
			if ctx.Err() != nil {
				return ctx.Err()
			} // dispatched without observation -> UNKNOWN on restart
			encoded, err := json.Marshal(observation)
			if err != nil {
				return err
			}
			if err = e.Store.Advance(*t, a, domain.Dispatched, domain.Observed, encoded); err != nil {
				return e.fail(*t, err)
			}
			a.Phase = domain.Observed
			a.Observation = encoded
			if invokeErr != nil {
				return e.fail(*t, invokeErr)
			}
		}
		if a.Phase == domain.Observed || a.Phase == domain.Verified {
			if err = json.Unmarshal(a.Observation, &result); err != nil {
				return e.fail(*t, domain.E("VERIFY_FAILED", "persisted observation is invalid"))
			}
			if err = executor.Verify(a, result); err != nil {
				return e.fail(*t, err)
			}
			if a.Phase == domain.Observed {
				if err = e.Store.Advance(*t, a, domain.Observed, domain.Verified, nil); err != nil {
					return e.fail(*t, err)
				}
				a.Phase = domain.Verified
			}
			if a.Capability == "artifact.report/v1" {
				artifact, err := executor.SaveReport(e.DataDir, *t, a, result.Report)
				if err != nil {
					return e.fail(*t, domain.E("ARTIFACT_WRITE_FAILED", "cannot durably store report"))
				}
				if err = e.Store.SaveArtifact(artifact); err != nil {
					return err
				}
			}
			if err = e.Store.Advance(*t, a, domain.Verified, domain.Committed, nil); err != nil {
				return e.fail(*t, err)
			}
			continue
		}
		return e.Store.Finish(*t, domain.NeedsReconciliation, "unrecognized or uncertain activity phase")
	}
	return e.Store.Finish(*t, domain.Succeeded, "all deterministic checks passed")
}
func (e *Engine) fail(t domain.Task, err error) error {
	if finishErr := e.Store.Finish(t, domain.Failed, domain.Code(err)); finishErr != nil {
		return finishErr
	}
	return err
}
