// SAA vs workflow-activity parity: cancel propagation requires heartbeat.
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

func LongTask(ctx context.Context, heartbeat bool) (string, error) {
	if !heartbeat {
		time.Sleep(5 * time.Second)
		return "normal-done", nil
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		activity.RecordHeartbeat(ctx, "tick")
		time.Sleep(200 * time.Millisecond)
	}
	return "unexpected", nil
}

// CancelLong runs LongTask(heartbeat) with 8s STC; optional 5s heartbeat timeout.
// Outer tests cancel via client.CancelWorkflow (WF) or handle.Cancel (SAA) as per the parity doc.
func CancelLong(ctx workflow.Context, heartbeat bool) (string, error) {
	ao := workflow.ActivityOptions{StartToCloseTimeout: 8 * time.Second}
	if heartbeat {
		ao.HeartbeatTimeout = 5 * time.Second
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	var out string
	if err := workflow.ExecuteActivity(ctx, LongTask, heartbeat).Get(ctx, &out); err != nil {
		return "", err
	}
	return out, nil
}

func mustClient() client.Client {
	c, err := client.Dial(client.Options{HostPort: "localhost:7233", Namespace: "default"})
	if err != nil {
		log.Fatalln("dial client:", err)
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
	if errors.Is(err, context.Canceled) {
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

// runA heartbeat=false. WF path: client.CancelWorkflow. SAA path: handle.Cancel.
// Spec: both should observe the activity completing "normal-done" with nil (cancel w/o hb does not propagate to activity).
func runA(ctx context.Context, c client.Client, tq, label string) (wfErr error, wOut, sOut string, saaErr error) {
	wfID := fmt.Sprintf("saa-parity-cancel-wfA-%s-%s", label, uuid.NewString())
	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, CancelLong, false)
	if err != nil {
		return err, "", "", err
	}
	time.Sleep(500 * time.Millisecond)
	if err := c.CancelWorkflow(ctx, wfID, ""); err != nil {
		return err, "", "", err
	}
	var w string
	wfErr = we.Get(ctx, &w)
	wOut = w

	actID := "long-saaA-" + label + "-" + uuid.NewString()
	h, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  actID,
		TaskQueue:           tq,
		StartToCloseTimeout: 8 * time.Second,
	}, LongTask, false)
	if err != nil {
		return wfErr, wOut, "", err
	}
	time.Sleep(500 * time.Millisecond)
	if err := h.Cancel(ctx, client.CancelActivityOptions{}); err != nil {
		return wfErr, wOut, "", err
	}
	var s string
	saaErr = h.Get(ctx, &s)
	sOut = s
	return wfErr, wOut, sOut, saaErr
}

// runB heartbeat=true. WF: CancelWorkflow (cancel propagates to heartbeating activity). SAA: handle.Cancel.
func runB(ctx context.Context, c client.Client, tq, label string) (wfErr, saaErr error) {
	wfID := fmt.Sprintf("saa-parity-cancel-wfB-%s-%s", label, uuid.NewString())
	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, CancelLong, true)
	if err != nil {
		return err, err
	}
	time.Sleep(500 * time.Millisecond)
	if err := c.CancelWorkflow(ctx, wfID, ""); err != nil {
		return err, err
	}
	var w string
	wfErr = we.Get(ctx, &w)
	_ = w

	actID := "long-saaB-" + label + "-" + uuid.NewString()
	h, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  actID,
		TaskQueue:           tq,
		StartToCloseTimeout: 8 * time.Second,
		HeartbeatTimeout:    5 * time.Second,
	}, LongTask, true)
	if err != nil {
		return wfErr, err
	}
	time.Sleep(500 * time.Millisecond)
	if err := h.Cancel(ctx, client.CancelActivityOptions{}); err != nil {
		return wfErr, err
	}
	var s string
	saaErr = h.Get(ctx, &s)
	_ = s
	return wfErr, saaErr
}

func main() {
	c := mustClient()
	defer c.Close()
	u := uuid.NewString()
	tq := fmt.Sprintf("go-saa-parity-cancel_requires_heartbeat-%s", u)

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(LongTask)
	w.RegisterWorkflow(CancelLong)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)
	ctx := context.Background()

	// (a) no heartbeat: expect both completion success + "normal-done" (cancel does not reach activity w/o hb)
	wfA, wOut, sOut, saaA := runA(ctx, c, tq, "a")
	aParity := (wfA == nil && saaA == nil && wOut == "normal-done" && sOut == "normal-done")
	if !aParity {
		fmt.Printf("MISMATCH: (a) hb-off wf err=%v out=%q | saa err=%v out=%q\n", wfA, wOut, saaA, sOut)
	}
	// (b) with heartbeat: expect both cancel-family errors
	wfB, saaB := runB(ctx, c, tq, "b")
	bParity := isCancelish(wfB) && isCancelish(saaB)
	if !bParity {
		fmt.Printf("MISMATCH: (b) hb-on wf err=%v | saa err=%v\n", wfB, saaB)
	}
	if aParity && bParity {
		fmt.Println("PASS")
		return
	}
	os.Exit(1)
}
