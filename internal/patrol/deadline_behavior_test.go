package patrol_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/patrol"
	"ecoday/internal/store"
)

// The tests in this file pin how a round of checks honours the caller.
//
// 一轮核查是调用方发起的，所以调用方的期限和撤销必须一路传到底：单家核查的
// context 要挂在调用方的 context 上，两家之间也要回头看一眼调用方还在不在。
// 单家自己的时限只能让这家更早结束，绝不能让它比调用方活得更久。

func TestPatrolDeadlineStopsBetweenChecksWhenTheCallerGivesUp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	rec := &recorder{findings: 1}
	rec.before = func(task *model.Task) {
		// The caller gives up while the very first check is being walked.
		if task.ID == "TK-0001" {
			cancel()
		}
	}
	runner, _ := newRunner(t, rec, patrol.Config{Budget: 10 * time.Second})
	defer cancel()

	summary, err := runner.Walk(ctx, openTasks())
	if err == nil {
		t.Fatal("Walk reported success even though the caller gave up during the round")
	}
	if !errors.Is(err, errs.Deadline) {
		t.Errorf("Walk returned %v, want Deadline", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Walk returned %v, which does not carry the cancellation", err)
	}
	if summary.Total != 4 {
		t.Fatalf("Total = %d, want 4", summary.Total)
	}
	if summary.Walked != 1 {
		t.Errorf("Walked = %d, want 1: the round has to stop after the first check", summary.Walked)
	}
	if summary.Skipped != 3 {
		t.Errorf("Skipped = %d, want 3", summary.Skipped)
	}
	if !summary.Stopped {
		t.Error("Stopped = false")
	}
	if got := len(rec.Walked()); got != 1 {
		t.Errorf("the walker was called %d time(s) after the caller gave up, want 1", got)
	}
}

func TestPatrolDeadlineStopsPartWayThroughALongRound(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rec := &recorder{findings: 1}
	rec.before = func(task *model.Task) {
		// Give up once two checks are behind us.
		if len(rec.Walked()) == 2 {
			cancel()
		}
	}
	runner, _ := newRunner(t, rec, patrol.Config{Budget: 10 * time.Second})

	summary, err := runner.Walk(ctx, openTasks())
	if err == nil {
		t.Fatal("Walk reported success even though the caller gave up during the round")
	}
	if summary.Walked != 2 {
		t.Errorf("Walked = %d, want 2", summary.Walked)
	}
	if summary.Skipped != 2 {
		t.Errorf("Skipped = %d, want 2", summary.Skipped)
	}
	if summary.Walked+summary.Skipped != summary.Total {
		t.Errorf("the summary does not add up: %+v", summary)
	}
}

func TestPatrolDeadlineHandsEachCheckAContextOfTheCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	rec := &recorder{findings: 1}
	runner, _ := newRunner(t, rec, patrol.Config{Budget: 10 * time.Second})

	summary, err := runner.Walk(ctx, openTasks())
	if err != nil {
		t.Fatalf("Walk returned %v", err)
	}
	if summary.Walked != 4 {
		t.Fatalf("Walked = %d, want 4", summary.Walked)
	}

	contexts := rec.Contexts()
	if len(contexts) != 4 {
		t.Fatalf("the walker was handed %d context(s), want 4", len(contexts))
	}
	// Giving up now has to reach every context the round handed out, because each
	// one hangs off the caller's context.
	cancel()
	for i, checkCtx := range contexts {
		if checkCtx.Err() == nil {
			t.Errorf("check %d was handed a context that does not hang off the caller: "+
				"cancelling the caller left it live", i)
		}
	}
}

func TestPatrolDeadlineNeverOutlivesTheCaller(t *testing.T) {
	// The caller allows the whole round fifty milliseconds while a single check is
	// allowed ten seconds, so every check has to inherit the tighter deadline.
	callerBudget := 50 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), callerBudget)
	defer cancel()

	callerDeadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("the caller context carries no deadline")
	}

	rec := &recorder{findings: 1}
	runner, _ := newRunner(t, rec, patrol.Config{Budget: 10 * time.Second})
	if _, err := runner.Walk(ctx, openTasks()); err != nil {
		t.Fatalf("Walk returned %v", err)
	}

	contexts := rec.Contexts()
	if len(contexts) == 0 {
		t.Fatal("the walker was never called")
	}
	for i, checkCtx := range contexts {
		deadline, ok := checkCtx.Deadline()
		if !ok {
			t.Errorf("check %d was handed a context without a deadline, "+
				"even though the caller set one", i)
			continue
		}
		if deadline.After(callerDeadline) {
			t.Errorf("check %d was handed a deadline of %v, which outlives the caller's %v",
				i, deadline, callerDeadline)
		}
	}
}

func TestPatrolDeadlineKeepsTheSingleCheckBudget(t *testing.T) {
	// With no deadline of its own, the caller lets the single check budget decide.
	budget := 300 * time.Millisecond
	rec := &recorder{findings: 1}
	runner, _ := newRunner(t, rec, patrol.Config{Budget: budget})

	start := time.Now()
	if _, err := runner.Walk(context.Background(), openTasks()); err != nil {
		t.Fatalf("Walk returned %v", err)
	}
	for i, checkCtx := range rec.Contexts() {
		deadline, ok := checkCtx.Deadline()
		if !ok {
			t.Errorf("check %d was handed a context without a deadline", i)
			continue
		}
		if deadline.Before(start) {
			t.Errorf("check %d was handed a deadline of %v, which is already gone", i, deadline)
		}
		if deadline.After(start.Add(budget + time.Second)) {
			t.Errorf("check %d was handed a deadline of %v, which is well past its budget of %v",
				i, deadline, budget)
		}
	}
}

func TestPatrolDeadlineWithoutASingleCheckBudget(t *testing.T) {
	// A negative budget means the single checks are not limited on their own, but
	// they still hang off the caller.
	ctx, cancel := context.WithCancel(context.Background())
	rec := &recorder{findings: 1}
	runner, _ := newRunner(t, rec, patrol.Config{Budget: -1})

	if _, err := runner.Walk(ctx, openTasks()); err != nil {
		t.Fatalf("Walk returned %v", err)
	}
	contexts := rec.Contexts()
	if len(contexts) != 4 {
		t.Fatalf("the walker was handed %d context(s), want 4", len(contexts))
	}
	for i, checkCtx := range contexts {
		if _, ok := checkCtx.Deadline(); ok {
			t.Errorf("check %d was handed a deadline even though the budget is off", i)
		}
	}
	cancel()
	for i, checkCtx := range contexts {
		if checkCtx.Err() == nil {
			t.Errorf("check %d was handed a context that does not hang off the caller", i)
		}
	}
}

func TestPatrolDeadlineTheCheckSeesTheCancellationItself(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	st := store.New()
	if err := seedStore(t, st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}

	// A walker that reads its own context has to see the cancellation the caller
	// made, so it can stop whatever it was doing on site.
	seen := map[string]error{}
	runner := patrol.NewRunner(st, func(checkCtx context.Context, task *model.Task) (int, error) {
		if task.ID == "TK-0001" {
			cancel()
			seen[task.ID] = checkCtx.Err()
			return 0, checkCtx.Err()
		}
		seen[task.ID] = checkCtx.Err()
		return 1, nil
	}, patrol.Config{Budget: 10 * time.Second})

	summary, err := runner.Walk(ctx, openTasks())
	if err == nil {
		t.Fatal("Walk reported success even though the caller gave up")
	}
	if got, ok := seen["TK-0001"]; !ok {
		t.Fatal("the first check was never walked")
	} else if got == nil {
		t.Error("the first check was handed a context that stayed live after the caller gave up")
	}
	if _, ok := seen["TK-0002"]; ok {
		t.Error("the second check was walked even though the caller had given up")
	}
	if summary.Skipped != 3 {
		t.Errorf("Skipped = %d, want 3", summary.Skipped)
	}
}

func TestPatrolDeadlineLeavesTheRemainingChecksOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rec := &recorder{findings: 1}
	rec.before = func(task *model.Task) {
		if task.ID == "TK-0001" {
			cancel()
		}
	}
	runner, st := newRunner(t, rec, patrol.Config{Budget: 10 * time.Second})
	if _, err := runner.Walk(ctx, openTasks()); err == nil {
		t.Fatal("Walk reported success even though the caller gave up")
	}

	// The checks the round never got to are still waiting for somebody.
	open := st.ListTasks(store.TaskFilter{State: model.TaskOpen})
	if len(open) != 3 {
		t.Fatalf("%d check(s) are still open, want 3", len(open))
	}
	for _, task := range open {
		if task.ID == "TK-0001" {
			t.Error("the check that was walked is still open")
		}
	}
}

func TestPatrolDeadlineOfARoundThatRunsOutOfTime(t *testing.T) {
	// The caller allows the round almost no time at all, and the walker takes a
	// little longer than that, so the round has to stop.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	st := store.New()
	if err := seedStore(t, st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	runner := patrol.NewRunner(st, func(checkCtx context.Context, task *model.Task) (int, error) {
		select {
		case <-checkCtx.Done():
			return 0, checkCtx.Err()
		case <-time.After(40 * time.Millisecond):
			return 1, nil
		}
	}, patrol.Config{Budget: 10 * time.Second})

	summary, err := runner.Walk(ctx, openTasks())
	if err == nil {
		t.Fatal("Walk reported success even though the round ran out of time")
	}
	if !patrol.Timeout(err) {
		t.Errorf("Walk returned %v, which does not read as a timeout", err)
	}
	if summary.Walked >= summary.Total {
		t.Errorf("the round walked %d of %d check(s) even though it ran out of time",
			summary.Walked, summary.Total)
	}
	if !summary.Stopped {
		t.Error("Stopped = false")
	}
}
