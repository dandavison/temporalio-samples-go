// SAA vs WF parity: user cancel with heartbeats; outer Get returns cancel.
//
// Go has no public ActivityCancellationDetails. Client cancel Reason on
// client.CancelActivityOptions is not reliably available as context.Cause
// in the activity implementation across SDK versions—compare cancel-family
// errors on workflow.Get / activity handle.Get only.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

func Loopy(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		activity.RecordHeartbeat(ctx, "tick")
		time.Sleep(100 * time.Millisecond)
	}
}

func LoopyWF(ctx workflow.Context) error {
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Minute,
		HeartbeatTimeout:    5 * time.Second,
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	return workflow.ExecuteActivity(ctx, Loopy).Get(ctx, nil)
}

func mustClient() client.Client {
	c, err := client.Dial(client.Options{HostPort: "localhost:7233", Namespace: "default"})
	if err != nil {
		log.Fatalln("dial:", err)
	}
	return c
}

func isCancelish(err error) bool {
	if err == nil {
		return false
	}
	if temporal.IsCanceledError(err) {
		return true
	}
	var ae *temporal.ActivityError
	if errors.As(err, &ae) {
		return isCancelish(errors.Unwrap(ae))
	}
	var we *temporal.WorkflowExecutionError
	if errors.As(err, &we) {
		return isCancelish(errors.Unwrap(we))
	}
	for e := err; e != nil; e = errors.Unwrap(e) {
		if temporal.IsCanceledError(e) {
			return true
		}
	}
	return false
}

func main() {
	c := mustClient()
	defer c.Close()
	u := uuid.NewString()
	tq := fmt.Sprintf("go-saa-parity-cancel_details-%s", u)
	wfID := "saa-parity-cd-wf-" + u
	actID := "saa-cd-" + u
	ctx := context.Background()

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(Loopy)
	w.RegisterWorkflow(LoopyWF)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)

	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, LoopyWF)
	if err != nil {
		log.Fatalln("ExecuteWorkflow:", err)
	}
	time.Sleep(500 * time.Millisecond)
	if err := c.CancelWorkflow(ctx, wfID, ""); err != nil {
		log.Fatalln("CancelWorkflow:", err)
	}
	wfErr := we.Get(ctx, nil)
	if !isCancelish(wfErr) {
		fmt.Println("MISMATCH: wf not cancel", wfErr)
		os.Exit(1)
	}

	h, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  actID,
		TaskQueue:           tq,
		StartToCloseTimeout: 2 * time.Minute,
		HeartbeatTimeout:    5 * time.Second,
	}, Loopy)
	if err != nil {
		log.Fatalln("ExecuteActivity:", err)
	}
	time.Sleep(500 * time.Millisecond)
	if err := h.Cancel(ctx, client.CancelActivityOptions{Reason: "test-reason-saa"}); err != nil {
		log.Fatalln("handle.Cancel:", err)
	}
	saaErr := h.Get(ctx, nil)
	if !isCancelish(saaErr) {
		fmt.Println("MISMATCH: saa not cancel", saaErr)
		os.Exit(1)
	}
	fmt.Println("PASS")
}
