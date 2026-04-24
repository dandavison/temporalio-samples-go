// SAA vs WF parity: heartbeat details survive failure+retry.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

// Per-run attempt entry starts (index = attempt# minus 1).
var (
	attemptMu  sync.Mutex
	wfStarts   []int
	saaStarts  []int
)

func resetMarkers() {
	attemptMu.Lock()
	defer attemptMu.Unlock()
	wfStarts, saaStarts = nil, nil
}

func mark(kind string, start int) {
	attemptMu.Lock()
	defer attemptMu.Unlock()
	if kind == "wf" {
		wfStarts = append(wfStarts, start)
	} else {
		saaStarts = append(saaStarts, start)
	}
}

// Counter: heartbeat from last failure details; simulates crash at n == target/2 on attempt 1.
func Counter(ctx context.Context, kind string, target int) (int, error) {
	inf := activity.GetInfo(ctx)
	attempt := inf.Attempt
	start := 0
	if activity.HasHeartbeatDetails(ctx) {
		_ = activity.GetHeartbeatDetails(ctx, &start)
	}
	mark(kind, start)
	for n := start; n < target; n++ {
		activity.RecordHeartbeat(ctx, n)
		if attempt == 1 && n == target/2 {
			return 0, errors.New("simulated crash")
		}
		time.Sleep(50 * time.Millisecond)
	}
	return target, nil
}

func counterWF(ctx workflow.Context) (int, error) {
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		HeartbeatTimeout:    5 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    50 * time.Millisecond,
			BackoffCoefficient: 1,
			MaximumAttempts:    5,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	var r int
	if err := workflow.ExecuteActivity(ctx, Counter, "wf", 10).Get(ctx, &r); err != nil {
		return 0, err
	}
	return r, nil
}

func mustClient() client.Client {
	c, err := client.Dial(client.Options{HostPort: "localhost:7233", Namespace: "default"})
	if err != nil {
		log.Fatalln("dial:", err)
	}
	return c
}

func main() {
	resetMarkers()
	c := mustClient()
	defer c.Close()
	u := uuid.NewString()
	tq := fmt.Sprintf("go-saa-parity-heartbeat_details_checkpoint-%s", u)
	wfID := "saa-parity-hbd-wf-" + u
	actID := "saa-hbd-" + u
	ctx := context.Background()

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(Counter)
	w.RegisterWorkflow(counterWF)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)

	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, counterWF)
	if err != nil {
		log.Fatalln("ExecuteWorkflow:", err)
	}
	var wfN int
	if err := we.Get(ctx, &wfN); err != nil || wfN != 10 {
		fmt.Println("MISMATCH: wf result", err, wfN)
		os.Exit(1)
	}
	attemptMu.Lock()
	wfCopy := append([]int(nil), wfStarts...)
	attemptMu.Unlock()
	if len(wfCopy) < 2 {
		fmt.Println("MISMATCH: expected >=2 attempts worth of start markers (wf), got", wfCopy)
		os.Exit(1)
	}
	// Two marker entries = two on-worker invocations (retry). (History may not list >1
	// ActivityTaskStarted for the same schedule on all servers.)
	if wfCopy[1] < 10/2 {
		fmt.Println("MISMATCH: wf 2nd attempt start", wfCopy[1], "want >=", 10/2)
		os.Exit(1)
	}

	h, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  actID,
		TaskQueue:           tq,
		StartToCloseTimeout: 30 * time.Second,
		HeartbeatTimeout:    5 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    50 * time.Millisecond,
			BackoffCoefficient: 1,
			MaximumAttempts:    5,
		},
	}, Counter, "saa", 10)
	if err != nil {
		log.Fatalln("ExecuteActivity:", err)
	}
	var saaN int
	if err := h.Get(ctx, &saaN); err != nil || saaN != 10 {
		fmt.Println("MISMATCH: saa", err, saaN)
		os.Exit(1)
	}
	d, err := h.Describe(ctx, client.DescribeActivityOptions{})
	if err != nil {
		log.Fatalln("Describe:", err)
	}
	attemptMu.Lock()
	saaCopy := append([]int(nil), saaStarts...)
	attemptMu.Unlock()
	if len(saaCopy) < 2 {
		fmt.Println("MISMATCH: saa start markers", saaCopy)
		os.Exit(1)
	}
	if d.Attempt < 2 {
		fmt.Println("MISMATCH: SAA need attempt >=2, got", d.Attempt, "lastFailure=", d.GetLastFailure())
		os.Exit(1)
	}
	if saaCopy[1] < 10/2 {
		fmt.Println("MISMATCH: saa 2nd attempt start", saaCopy[1], "want >=", 10/2)
		os.Exit(1)
	}
	fmt.Println("PASS")
}
