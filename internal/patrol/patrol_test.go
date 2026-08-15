package patrol_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"ecoday/internal/errs"
	"ecoday/internal/model"
	"ecoday/internal/patrol"
	"ecoday/internal/seed"
	"ecoday/internal/store"
)

// recorder is a walker that writes down what it was handed.
type recorder struct {
	mu sync.Mutex
	// walked lists the tasks the walker was called for, in order.
	walked []string
	// contexts lists the context of every call.
	contexts []context.Context
	// findings is what the walker answers.
	findings int
	// fail makes the walker refuse the task with this identifier.
	fail string
	// before runs before the walker answers, so a test can cancel mid round.
	before func(task *model.Task)
}

func (r *recorder) Walker() patrol.Walker {
	return func(ctx context.Context, task *model.Task) (int, error) {
		r.mu.Lock()
		r.walked = append(r.walked, task.ID)
		r.contexts = append(r.contexts, ctx)
		r.mu.Unlock()

		if r.before != nil {
			r.before(task)
		}
		if r.fail != "" && task.ID == r.fail {
			return 0, errs.New(errs.CodePermitOverload, "task %s: quota is full", task.ID)
		}
		return r.findings, nil
	}
}

func (r *recorder) Walked() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.walked))
	copy(out, r.walked)
	return out
}

func (r *recorder) Contexts() []context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]context.Context, len(r.contexts))
	copy(out, r.contexts)
	return out
}

// newRunner builds a runner on the demo data set.
func newRunner(t *testing.T, rec *recorder, cfg patrol.Config) (*patrol.Runner, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return patrol.NewRunner(st, rec.Walker(), cfg), st
}

// openTasks is the task filter the round normally uses.
func openTasks() store.TaskFilter {
	return store.TaskFilter{State: model.TaskOpen}
}

func TestDefaultBudget(t *testing.T) {
	if patrol.DefaultBudget != 2*time.Second {
		t.Fatalf("DefaultBudget = %v", patrol.DefaultBudget)
	}
	rec := &recorder{}
	runner, _ := newRunner(t, rec, patrol.Config{})
	if got := runner.Budget(); got != patrol.DefaultBudget {
		t.Fatalf("Budget = %v, want the default", got)
	}
	explicit, _ := newRunner(t, rec, patrol.Config{Budget: 5 * time.Second})
	if got := explicit.Budget(); got != 5*time.Second {
		t.Fatalf("Budget = %v", got)
	}
}

func TestWalkWalksEveryOpenTask(t *testing.T) {
	rec := &recorder{findings: 1}
	runner, st := newRunner(t, rec, patrol.Config{})

	summary, err := runner.Walk(context.Background(), openTasks())
	if err != nil {
		t.Fatalf("Walk returned %v", err)
	}
	if summary.Total != 4 {
		t.Fatalf("Total = %d, want 4", summary.Total)
	}
	if summary.Walked != 4 || summary.Skipped != 0 || summary.Failed != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.Findings != 4 {
		t.Errorf("Findings = %d, want 4", summary.Findings)
	}
	if summary.Stopped {
		t.Error("Stopped = true on a round that went through")
	}
	if len(summary.Results) != 4 {
		t.Fatalf("Results holds %d entry(s), want 4", len(summary.Results))
	}

	want := []string{"TK-0001", "TK-0002", "TK-0003", "TK-0006"}
	walked := rec.Walked()
	for i := range want {
		if walked[i] != want[i] {
			t.Errorf("call %d walked %s, want %s", i, walked[i], want[i])
		}
		if summary.Results[i].TaskID != want[i] {
			t.Errorf("result %d is %s, want %s", i, summary.Results[i].TaskID, want[i])
		}
		if !summary.Results[i].Walked {
			t.Errorf("result %d was not marked as walked", i)
		}
	}

	// A walked task is closed with the findings it produced.
	for _, id := range want {
		task, err := st.Task(id)
		if err != nil {
			t.Fatalf("Task returned %v", err)
		}
		if task.State != model.TaskDone {
			t.Errorf("%s is %s, want done", id, task.State)
		}
		if task.Findings != 1 {
			t.Errorf("%s wrote down %d finding(s), want 1", id, task.Findings)
		}
	}
}

func TestWalkOfOnePermit(t *testing.T) {
	rec := &recorder{findings: 2}
	runner, _ := newRunner(t, rec, patrol.Config{})
	summary, err := runner.Walk(context.Background(), store.TaskFilter{
		PermitID: "PM-2026-001", State: model.TaskOpen,
	})
	if err != nil {
		t.Fatalf("Walk returned %v", err)
	}
	if summary.Total != 1 || summary.Walked != 1 || summary.Findings != 2 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestWalkOfNothing(t *testing.T) {
	rec := &recorder{}
	runner, _ := newRunner(t, rec, patrol.Config{})
	summary, err := runner.Walk(context.Background(), store.TaskFilter{PermitID: "PM-NOPE"})
	if err != nil {
		t.Fatalf("Walk returned %v", err)
	}
	if summary.Total != 0 || summary.Walked != 0 || summary.Skipped != 0 {
		t.Fatalf("summary = %+v", summary)
	}
	if len(rec.Walked()) != 0 {
		t.Fatalf("the walker was called %d time(s)", len(rec.Walked()))
	}
}

func TestWalkReportsAClosedTask(t *testing.T) {
	rec := &recorder{}
	runner, _ := newRunner(t, rec, patrol.Config{})
	// Every task, not only the open ones: two of them are already closed.
	summary, err := runner.Walk(context.Background(), store.TaskFilter{})
	if err != nil {
		t.Fatalf("Walk returned %v", err)
	}
	if summary.Total != 6 {
		t.Fatalf("Total = %d, want 6", summary.Total)
	}
	if summary.Walked != 4 {
		t.Errorf("Walked = %d, want 4", summary.Walked)
	}
	if summary.Failed != 2 {
		t.Errorf("Failed = %d, want 2", summary.Failed)
	}

	closed := 0
	for _, result := range summary.Results {
		if result.Code == errs.CodeTaskClosed {
			closed++
			if result.Walked {
				t.Errorf("%s was marked as walked even though it is closed", result.TaskID)
			}
		}
	}
	if closed != 2 {
		t.Errorf("%d result(s) carry TASK_CLOSED, want 2", closed)
	}
}

func TestWalkReportsAFailedCheck(t *testing.T) {
	rec := &recorder{findings: 1, fail: "TK-0002"}
	runner, st := newRunner(t, rec, patrol.Config{})
	summary, err := runner.Walk(context.Background(), openTasks())
	if err != nil {
		t.Fatalf("Walk returned %v", err)
	}
	if summary.Walked != 4 {
		t.Errorf("Walked = %d, want 4", summary.Walked)
	}
	if summary.Failed != 1 {
		t.Errorf("Failed = %d, want 1", summary.Failed)
	}
	if summary.Findings != 3 {
		t.Errorf("Findings = %d, want 3", summary.Findings)
	}

	var failed patrol.Result
	for _, result := range summary.Results {
		if result.TaskID == "TK-0002" {
			failed = result
		}
	}
	if failed.Code != errs.CodePermitOverload {
		t.Errorf("the failed result carries %q", failed.Code)
	}
	// A failed check stays open so somebody can walk it again.
	task, err := st.Task("TK-0002")
	if err != nil {
		t.Fatalf("Task returned %v", err)
	}
	if task.State != model.TaskOpen {
		t.Errorf("TK-0002 is %s, want it left open", task.State)
	}
}

func TestWalkStopsOnFailureWhenAsked(t *testing.T) {
	rec := &recorder{findings: 1, fail: "TK-0002"}
	runner, _ := newRunner(t, rec, patrol.Config{StopOnFailure: true})
	summary, err := runner.Walk(context.Background(), openTasks())
	if err == nil {
		t.Fatal("Walk reported success even though it stopped early")
	}
	if !errors.Is(err, errs.PermitOverload) {
		t.Errorf("Walk returned %v, want the failure of the check", err)
	}
	if summary.Walked != 2 {
		t.Errorf("Walked = %d, want 2", summary.Walked)
	}
	if summary.Skipped != 2 {
		t.Errorf("Skipped = %d, want 2", summary.Skipped)
	}
	if !summary.Stopped || summary.Reason == "" {
		t.Errorf("summary = %+v", summary)
	}
	if got := len(rec.Walked()); got != 2 {
		t.Errorf("the walker was called %d time(s), want 2", got)
	}
}

func TestWalkStopsOnAClosedTaskWhenAsked(t *testing.T) {
	rec := &recorder{}
	runner, _ := newRunner(t, rec, patrol.Config{StopOnFailure: true})
	summary, err := runner.Walk(context.Background(), store.TaskFilter{})
	if !errors.Is(err, errs.TaskClosed) {
		t.Fatalf("Walk returned %v, want TaskClosed", err)
	}
	if !summary.Stopped {
		t.Error("Stopped = false")
	}
	if summary.Walked+summary.Failed+summary.Skipped != summary.Total {
		t.Errorf("the summary does not add up: %+v", summary)
	}
}

func TestWalkOfAContextThatIsAlreadyDone(t *testing.T) {
	rec := &recorder{}
	runner, _ := newRunner(t, rec, patrol.Config{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	summary, err := runner.Walk(ctx, openTasks())
	if err == nil {
		t.Fatal("Walk reported success even though the caller had given up")
	}
	if !errors.Is(err, errs.Deadline) {
		t.Errorf("Walk returned %v, want Deadline", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Walk returned %v, which does not carry the cancellation", err)
	}
	if summary.Walked != 0 {
		t.Errorf("Walked = %d, want 0", summary.Walked)
	}
	if summary.Skipped != summary.Total {
		t.Errorf("Skipped = %d, want all %d", summary.Skipped, summary.Total)
	}
	if !summary.Stopped {
		t.Error("Stopped = false")
	}
	if got := len(rec.Walked()); got != 0 {
		t.Errorf("the walker was called %d time(s) after the caller gave up", got)
	}
}

func TestSummaryAddsUp(t *testing.T) {
	rec := &recorder{findings: 1, fail: "TK-0003"}
	runner, _ := newRunner(t, rec, patrol.Config{})
	summary, err := runner.Walk(context.Background(), store.TaskFilter{})
	if err != nil {
		t.Fatalf("Walk returned %v", err)
	}
	// Every task is either walked or skipped; a walked one may still have failed.
	if summary.Walked+summary.Skipped+2 != summary.Total {
		t.Errorf("summary = %+v", summary)
	}
	if len(summary.Results) != summary.Total-summary.Skipped {
		t.Errorf("Results holds %d entry(s) for %d task(s)",
			len(summary.Results), summary.Total-summary.Skipped)
	}
}

func TestTimeoutHelper(t *testing.T) {
	if !patrol.Timeout(context.DeadlineExceeded) {
		t.Error("a deadline that ran out is a timeout")
	}
	if !patrol.Timeout(errs.New(errs.CodeDeadline, "x")) {
		t.Error("a Deadline failure is a timeout")
	}
	if !patrol.Timeout(errs.Wrap(errs.CodeDeadline, context.DeadlineExceeded, "round")) {
		t.Error("a wrapped deadline is a timeout")
	}
	if patrol.Timeout(errs.New(errs.CodeTaskClosed, "x")) {
		t.Error("a closed task is not a timeout")
	}
	if patrol.Timeout(nil) {
		t.Error("nil is not a timeout")
	}
}

func TestWalkerSeesTheTask(t *testing.T) {
	rec := &recorder{findings: 1}
	seen := map[string]string{}
	rec.before = func(task *model.Task) {
		seen[task.ID] = task.PermitID
	}
	runner, _ := newRunner(t, rec, patrol.Config{})
	if _, err := runner.Walk(context.Background(), openTasks()); err != nil {
		t.Fatalf("Walk returned %v", err)
	}
	want := map[string]string{
		"TK-0001": "PM-2026-001",
		"TK-0002": "PM-2026-002",
		"TK-0003": "PM-2026-003",
		"TK-0006": "PM-2026-005",
	}
	for id, permitID := range want {
		if seen[id] != permitID {
			t.Errorf("%s was walked for permit %q, want %q", id, seen[id], permitID)
		}
	}
}

// seedStore loads the demo data set into a store.
func seedStore(t *testing.T, st *store.Store) error {
	t.Helper()
	return seed.Load(st)
}
