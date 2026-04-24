// SAA vs workflow-activity parity: async activity completion.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

var (
	tokMu    sync.Mutex
	tokStore = make(map[string][]byte)
)

// AsyncAdd records TaskToken and returns pending; a+b is completed out-of-band.
func AsyncAdd(ctx context.Context, a, b int) (int, error) {
	_ = a + b
	i := activity.GetInfo(ctx)
	tok := make([]byte, len(i.TaskToken))
	copy(tok, i.TaskToken)
	tokMu.Lock()
	tokStore[i.ActivityID] = tok
	tokMu.Unlock()
	return 0, activity.ErrResultPending
}

func waitToken(activityID string) []byte {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		tokMu.Lock()
		b, ok := tokStore[activityID]
		tokMu.Unlock()
		if ok {
			return b
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil
}

// AsyncWf uses fixed activity ID to correlate with the token store.
func AsyncWf(ctx workflow.Context) (int, error) {
	aid := "async-wf-1"
	ao := workflow.ActivityOptions{
		ActivityID:          aid,
		StartToCloseTimeout: 2 * time.Minute,
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	var r int
	if err := workflow.ExecuteActivity(ctx, AsyncAdd, 3, 4).Get(ctx, &r); err != nil {
		return 0, err
	}
	return r, nil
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
	tq := fmt.Sprintf("go-saa-parity-async_completion-%s", u)
	wfID := "saa-parity-async-wf-" + u
	ctx := context.Background()
	ns := "default"

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(AsyncAdd)
	w.RegisterWorkflow(AsyncWf)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)

	tokMu.Lock()
	tokStore = make(map[string][]byte)
	tokMu.Unlock()

	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, AsyncWf)
	if err != nil {
		log.Fatalln("ExecuteWorkflow:", err)
	}
	ttWf := waitToken("async-wf-1")
	if len(ttWf) == 0 {
		log.Fatalln("no task token (wf)")
	}
	if err := c.CompleteActivity(ctx, ttWf, 7, nil); err != nil {
		log.Fatalln("CompleteActivity (wf):", err)
	}
	var wfN int
	if err := we.Get(ctx, &wfN); err != nil || wfN != 7 {
		fmt.Println("MISMATCH: async wf result", wfN, err)
		os.Exit(1)
	}

	tokMu.Lock()
	tokStore = make(map[string][]byte)
	tokMu.Unlock()
	aid1 := "async-saa-1"
	h1, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  aid1,
		TaskQueue:           tq,
		StartToCloseTimeout: 2 * time.Minute,
	}, AsyncAdd, 3, 4)
	if err != nil {
		log.Fatalln("ExecuteActivity:", err)
	}
	tt1 := waitToken(aid1)
	if err := c.CompleteActivity(ctx, tt1, 7, nil); err != nil {
		log.Fatalln("CompleteActivity (saa1):", err)
	}
	var s1 int
	if err := h1.Get(ctx, &s1); err != nil || s1 != 7 {
		fmt.Println("MISMATCH: async saa1", s1, err)
		os.Exit(1)
	}

	tokMu.Lock()
	tokStore = make(map[string][]byte)
	tokMu.Unlock()
	aid2 := "async-saa-2"
	h2, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  aid2,
		TaskQueue:           tq,
		StartToCloseTimeout: 2 * time.Minute,
	}, AsyncAdd, 3, 4)
	if err != nil {
		log.Fatalln("ExecuteActivity 2:", err)
	}
	run2 := h2.GetRunID()
	_ = waitToken(aid2)
	if err := c.CompleteActivityByActivityID(ctx, ns, aid2, run2, 7, nil); err != nil {
		log.Fatalln("CompleteActivityByActivityID:", err)
	}
	var s2 int
	if err := h2.Get(ctx, &s2); err != nil || s2 != 7 {
		fmt.Println("MISMATCH: async saa2 ById", s2, err)
		os.Exit(1)
	}
	fmt.Println("PASS")
}
