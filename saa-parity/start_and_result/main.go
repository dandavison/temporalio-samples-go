// Standalone-activity (SAA) vs workflow-activity parity: basic start and result.
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

func Add(ctx context.Context, a, b int) (int, error) {
	return a + b, nil
}

// AddWorkflow runs Add(3,4) with StartToCloseTimeout=10s.
func AddWorkflow(ctx workflow.Context) (int, error) {
	ao := workflow.ActivityOptions{StartToCloseTimeout: 10 * time.Second}
	ctx = workflow.WithActivityOptions(ctx, ao)
	var out int
	if err := workflow.ExecuteActivity(ctx, Add, 3, 4).Get(ctx, &out); err != nil {
		return 0, err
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

func main() {
	c := mustClient()
	defer c.Close()

	u := uuid.NewString()
	tq := fmt.Sprintf("go-saa-parity-start_and_result-%s", u)
	wfID := "saa-parity-start_and_result-wf-" + u

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(Add)
	w.RegisterWorkflow(AddWorkflow)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)

	ctx := context.Background()

	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, AddWorkflow)
	if err != nil {
		log.Fatalln("ExecuteWorkflow:", err)
	}
	var wfRes int
	if err := we.Get(ctx, &wfRes); err != nil {
		log.Fatalln("workflow Get:", err)
	}

	actID := "saa-add-" + u
	h, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  actID,
		TaskQueue:           tq,
		StartToCloseTimeout: 10 * time.Second,
	}, Add, 3, 4)
	if err != nil {
		log.Fatalln("ExecuteActivity:", err)
	}
	var saaRes int
	if err := h.Get(ctx, &saaRes); err != nil {
		log.Fatalln("activity Get:", err)
	}

	if wfRes != 7 || saaRes != 7 {
		log.Fatalf("expected 7,7 got wf=%d saa=%d", wfRes, saaRes)
	}
	fmt.Println("PASS")
}
