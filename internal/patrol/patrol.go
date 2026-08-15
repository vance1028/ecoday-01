// Package patrol walks a round of on-site checks.
//
// 一轮现场核查是批量作业：调用方给一个总的时限，核查一家一家地走，走不完就停。
// 每一家还有自己的单家时限，那是从调用方的期限上派生出来的，所以单家时限再长也
// 不会超过调用方给的总时限；调用方一撤销，正在走的那一家和后面没走的都要停。
package patrol

import (
	"context"
	"errors"
	"time"

	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/store"
)

// DefaultBudget is how long one single check may take unless the caller asks
// otherwise.
const DefaultBudget = 2 * time.Second

// Walker walks one single check.
//
// It is handed the context of that one check and the task it has to walk, and it
// answers how many findings it wrote down.
type Walker func(ctx context.Context, task *model.Task) (int, error)

// Config is how a round of checks is walked.
type Config struct {
	// Budget is how long one single check may take; zero means DefaultBudget,
	// a negative value means the single checks are not limited on their own.
	Budget time.Duration
	// StopOnFailure makes the round stop at the first check that fails.
	StopOnFailure bool
}

// Runner walks a round of on-site checks.
type Runner struct {
	store *store.Store
	walk  Walker
	cfg   Config
}

// NewRunner builds a runner.
func NewRunner(st *store.Store, walk Walker, cfg Config) *Runner {
	if cfg.Budget == 0 {
		cfg.Budget = DefaultBudget
	}
	return &Runner{store: st, walk: walk, cfg: cfg}
}

// Result is what happened to one check of the round.
type Result struct {
	TaskID   string `json:"task_id"`
	PermitID string `json:"permit_id"`
	// Walked reports whether the check was really walked.
	Walked bool `json:"walked"`
	// Findings is how many problems the check wrote down.
	Findings int `json:"findings"`
	// Code is the code of the failure, empty when the check went through.
	Code errs.Code `json:"code,omitempty"`
	// Detail is the human readable part of the failure.
	Detail string `json:"detail,omitempty"`
}

// Summary is the outcome of one round.
type Summary struct {
	// Total is how many checks the round set out to walk.
	Total int `json:"total"`
	// Walked is how many of them were really walked.
	Walked int `json:"walked"`
	// Skipped is how many were never started.
	Skipped int `json:"skipped"`
	// Failed is how many were walked but failed.
	Failed int `json:"failed"`
	// Findings is how many problems the whole round wrote down.
	Findings int `json:"findings"`
	// Stopped reports whether the round stopped before it was through.
	Stopped bool `json:"stopped"`
	// Reason says why it stopped, empty when it went through.
	Reason string `json:"reason,omitempty"`
	// Results are the per check outcomes, in the order they were walked.
	Results []Result `json:"results"`
}

// checkContext derives the context of one single check from the context of the
// round.
//
// It has to hang off the caller's context, so a cancelled round cancels the
// check that is running and a round with a short deadline is never outlived by
// one of its checks. The caller of this function owns the returned cancel and
// has to call it once the check is done.
func (r *Runner) checkContext(parent context.Context) (context.Context, context.CancelFunc) {
	if r.cfg.Budget < 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, r.cfg.Budget)
}

// Walk walks a round of on-site checks.
//
// It stops as soon as the caller's context is done and reports the checks it
// never got to as skipped. The checks are walked one after another, in the order
// the store hands the tasks out.
func (r *Runner) Walk(ctx context.Context, filter store.TaskFilter) (Summary, error) {
	tasks := r.store.ListTasks(filter)
	summary := Summary{Total: len(tasks), Results: make([]Result, 0, len(tasks))}

	if err := ctx.Err(); err != nil {
		summary.Skipped = summary.Total
		summary.Stopped = true
		summary.Reason = err.Error()
		return summary, errs.Wrap(errs.CodeDeadline, err, "patrol: the round never started")
	}

	for index, task := range tasks {
		// The caller may have run out of time or given up between two checks.
		if err := ctx.Err(); err != nil {
			summary.Skipped = len(tasks) - index
			summary.Stopped = true
			summary.Reason = err.Error()
			return summary, errs.Wrap(errs.CodeDeadline, err,
				"patrol: stopped after %d of %d check(s)", index, len(tasks))
		}

		result := Result{TaskID: task.ID, PermitID: task.PermitID}
		if !task.Open() {
			result.Code = errs.CodeTaskClosed
			result.Detail = "the check is " + string(task.State)
			summary.Failed++
			summary.Results = append(summary.Results, result)
			if r.cfg.StopOnFailure {
				summary.Skipped = len(tasks) - index - 1
				summary.Stopped = true
				summary.Reason = result.Detail
				return summary, errs.New(errs.CodeTaskClosed,
					"patrol: check %s is %s", task.ID, task.State)
			}
			continue
		}

		checkCtx, cancel := r.checkContext(ctx)
		findings, err := r.walk(checkCtx, task)
		cancel()

		result.Walked = true
		summary.Walked++
		if err != nil {
			result.Code = errs.CodeOf(err)
			if result.Code == "" {
				result.Code = errs.CodeBadRequest
			}
			result.Detail = err.Error()
			summary.Failed++
			summary.Results = append(summary.Results, result)
			if r.cfg.StopOnFailure {
				summary.Skipped = len(tasks) - index - 1
				summary.Stopped = true
				summary.Reason = err.Error()
				return summary, errs.Wrap(errs.CodeBadRequest, err,
					"patrol: check %s failed", task.ID)
			}
			continue
		}

		result.Findings = findings
		summary.Findings += findings
		summary.Results = append(summary.Results, result)

		task.State = model.TaskDone
		task.Findings = findings
		if err := r.store.PutTask(task); err != nil {
			return summary, err
		}
	}
	return summary, nil
}

// Budget returns the single check budget the runner works to.
func (r *Runner) Budget() time.Duration {
	return r.cfg.Budget
}

// Timeout reports whether err says that time ran out.
func Timeout(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errs.Deadline)
}
