// SAA vs workflow-activity parity: SCHEDULE_TO_START timeout with no poller.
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
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

func Add(ctx context.Context, a, b int) (int, error) {
	return a + b, nil
}

// StsWf runs Add on a separate activity task queue (no worker there).
func StsWf(ctx workflow.Context, noWorkerTQ string) (int, error) {
	ao := workflow.ActivityOptions{
		TaskQueue:              noWorkerTQ,
		ScheduleToStartTimeout: 2 * time.Second,
		StartToCloseTimeout:    5 * time.Second,
		RetryPolicy:            &temporal.RetryPolicy{MaximumAttempts: 1},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	var z int
	if err := workflow.ExecuteActivity(ctx, Add, 1, 2).Get(ctx, &z); err != nil {
		return 0, err
	}
	return z, nil
}

func timeoutType(err error) (enumspb.TimeoutType, bool) {
	var te *temporal.TimeoutError
	if errors.As(err, &te) {
		return te.TimeoutType(), true
	}
	var ae *temporal.ActivityError
	if errors.As(err, &ae) {
		return timeoutType(errors.Unwrap(ae))
	}
	var we *temporal.WorkflowExecutionError
	if errors.As(err, &we) {
		return timeoutType(errors.Unwrap(we))
	}
	return 0, false
}

func mustClient() client.Client {
	c, err := client.Dial(client.Options{HostPort: "localhost:7233", Namespace: "default"})
	if err != nil {
		log.Fatalln("dial client:", err)
	}
	return c
}

func main() {
	c := mustClient()
	defer c.Close()
	u := uuid.NewString()
	tq := fmt.Sprintf("go-saa-parity-schedule_to_start_no_worker-%s", u)
	noWorkerTq := fmt.Sprintf("go-saa-parity-no-worker-%s", u)
	wfID := "saa-parity-sts-wf-" + u
	ctx := context.Background()

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(Add)
	w.RegisterWorkflow(StsWf)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)

	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, StsWf, noWorkerTq)
	if err != nil {
		log.Fatalln("ExecuteWorkflow:", err)
	}
	var wOut int
	wfErr := we.Get(ctx, &wOut)
	wT, wOk := timeoutType(wfErr)

	actID := "sts-saa-" + u
	h, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                     actID,
		TaskQueue:              noWorkerTq,
		ScheduleToStartTimeout: 2 * time.Second,
		StartToCloseTimeout:    5 * time.Second,
		RetryPolicy:            &temporal.RetryPolicy{MaximumAttempts: 1},
	}, Add, 1, 2)
	if err != nil {
		log.Fatalln("ExecuteActivity:", err)
	}
	var sOut int
	saaErr := h.Get(ctx, &sOut)
	sT, sOk := timeoutType(saaErr)

	if !wOk || !sOk {
		fmt.Printf("MISMATCH: timeout type missing wf=%v (ok=%v) saa=%v (ok=%v)\n", wfErr, wOk, saaErr, sOk)
		os.Exit(1)
	}
	if wT != sT {
		fmt.Printf("MISMATCH: timeout type wf=%v saa=%v\n", wT, sT)
		os.Exit(1)
	}
	if wT != enumspb.TIMEOUT_TYPE_SCHEDULE_TO_START {
		fmt.Printf("MISMATCH: expected SCHEDULE_TO_START wf=%v saa=%v\n", wT, sT)
		os.Exit(1)
	}
	fmt.Println("PASS")
}
