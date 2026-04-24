// SAA vs WF parity: non-retryable application error stops after one attempt.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

func Failing(ctx context.Context) (string, error) {
	_ = activity.GetInfo(ctx)
	return "", temporal.NewNonRetryableApplicationError("nope", "BusinessRuleFailed", nil)
}

func failWF(ctx workflow.Context) (string, error) {
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: 50 * time.Millisecond, MaximumAttempts: 5},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	var s string
	if err := workflow.ExecuteActivity(ctx, Failing).Get(ctx, &s); err != nil {
		return "", err
	}
	return s, nil
}

func mustClient() client.Client {
	c, err := client.Dial(client.Options{HostPort: "localhost:7233", Namespace: "default"})
	if err != nil {
		log.Fatalln("dial:", err)
	}
	return c
}

func appMatch(err error) (typ string, nretry bool, ok bool) {
	// SAA: often *ApplicationError at top. WF: *WorkflowExecutionError > *ActivityError > *ApplicationError.
	for e := err; e != nil; e = errors.Unwrap(e) {
		var app *temporal.ApplicationError
		if errors.As(e, &app) {
			if app.Type() == "BusinessRuleFailed" && app.NonRetryable() {
				return app.Type(), true, true
			}
			return app.Type(), app.NonRetryable(), false
		}
	}
	return "", false, false
}

func oneScheduledWFA(c client.Client, ctx context.Context, wfID, runID string) (bool, error) {
	n := 0
	it := c.GetWorkflowHistory(ctx, wfID, runID, false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
	for it.HasNext() {
		ev, err := it.Next()
		if err != nil {
			return false, err
		}
		if ev.GetEventType() == enumspb.EVENT_TYPE_ACTIVITY_TASK_SCHEDULED {
			if a := ev.GetActivityTaskScheduledEventAttributes(); a != nil && a.GetActivityType().GetName() == "Failing" {
				n++
			}
		}
	}
	return n == 1, nil
}

func main() {
	c := mustClient()
	defer c.Close()
	u := uuid.NewString()
	tq := fmt.Sprintf("go-saa-parity-retry_policy_nonretryable-%s", u)
	wfID := "saa-parity-nr-wf-" + u
	actID := "saa-nr-" + u
	ctx := context.Background()

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(Failing)
	w.RegisterWorkflow(failWF)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)

	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, failWF)
	if err != nil {
		log.Fatalln("ExecuteWorkflow:", err)
	}
	var z string
	wfErr := we.Get(ctx, &z)
	t1, n1, ok1 := appMatch(wfErr)
	if !ok1 || t1 != "BusinessRuleFailed" || !n1 {
		fmt.Println("MISMATCH: wf err shape", wfErr, t1, n1, ok1)
		os.Exit(1)
	}
	one, err := oneScheduledWFA(c, ctx, wfID, we.GetRunID())
	if err != nil {
		log.Fatalln("history", err)
	}
	if !one {
		fmt.Println("MISMATCH: expected exactly one Failing schedule in history")
		os.Exit(1)
	}

	h, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  actID,
		TaskQueue:           tq,
		StartToCloseTimeout: 10 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: 50 * time.Millisecond, MaximumAttempts: 5},
	}, Failing)
	if err != nil {
		log.Fatalln("ExecuteActivity:", err)
	}
	var s string
	saaErr := h.Get(ctx, &s)
	t2, n2, ok2 := appMatch(saaErr)
	if !ok2 || t2 != "BusinessRuleFailed" || !n2 {
		fmt.Println("MISMATCH: saa err shape", saaErr, t2, n2, ok2)
		os.Exit(1)
	}
	d, err := h.Describe(ctx, client.DescribeActivityOptions{})
	if err != nil {
		log.Fatalln("Describe:", err)
	}
	if d.Attempt != 1 {
		fmt.Println("MISMATCH: SAA attempt want 1 got", d.Attempt)
		os.Exit(1)
	}
	lf := d.GetLastFailure()
	if lf == nil {
		fmt.Println("MISMATCH: last failure nil")
		os.Exit(1)
	}
	var ap *temporal.ApplicationError
	if !errors.As(lf, &ap) {
		var ae *temporal.ActivityError
		if errors.As(lf, &ae) {
			_ = errors.As(errors.Unwrap(ae), &ap)
		}
	}
	if ap != nil {
		if ap.Type() != "BusinessRuleFailed" || !ap.NonRetryable() {
			fmt.Println("MISMATCH: describe last failure", ap)
			os.Exit(1)
		}
	}
	fmt.Println("PASS")
}
