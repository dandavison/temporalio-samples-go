// SAA vs WF parity: raw PauseActivity / UnpauseActivity RPCs (workflowservice).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	commonpb "go.temporal.io/api/common/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

// Run ~12s (spec suggested 30s; shortened for a bounded end-to-end test).
func Pausy(ctx context.Context) (string, error) {
	end := time.Now().Add(12 * time.Second)
	for time.Now().Before(end) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		activity.RecordHeartbeat(ctx, "h")
		time.Sleep(200 * time.Millisecond)
	}
	return "done", nil
}

func pausyWF(ctx workflow.Context) (string, error) {
	ao := workflow.ActivityOptions{
		ActivityID:          "par-pausy-1",
		StartToCloseTimeout: 60 * time.Second,
		HeartbeatTimeout:    5 * time.Second,
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	var s string
	if err := workflow.ExecuteActivity(ctx, Pausy).Get(ctx, &s); err != nil {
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

func main() {
	c := mustClient()
	defer c.Close()
	u := uuid.NewString()
	tq := fmt.Sprintf("go-saa-parity-pause_unpause-%s", u)
	wfID := "saa-parity-pu-wf-" + u
	actSaa := "saa-pu-" + u
	ctx := context.Background()
	ws := c.WorkflowService()
	ns := "default"

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(Pausy)
	w.RegisterWorkflow(pausyWF)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)

	// --- WF path
	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, pausyWF)
	if err != nil {
		log.Fatalln("ExecuteWorkflow:", err)
	}
	rid := we.GetRunID()
	time.Sleep(500 * time.Millisecond)
	_, err = ws.PauseActivity(ctx, &workflowservice.PauseActivityRequest{
		Namespace: ns,
		Execution: &commonpb.WorkflowExecution{WorkflowId: wfID, RunId: rid},
		Activity:  &workflowservice.PauseActivityRequest_Id{Id: "par-pausy-1"},
		Reason:    "parity-test",
	})
	if err != nil {
		log.Fatalln("PauseActivity wf:", err)
	}
	time.Sleep(1 * time.Second)
	_, err = ws.UnpauseActivity(ctx, &workflowservice.UnpauseActivityRequest{
		Namespace: ns,
		Execution: &commonpb.WorkflowExecution{WorkflowId: wfID, RunId: rid},
		Activity:  &workflowservice.UnpauseActivityRequest_Id{Id: "par-pausy-1"},
	})
	if err != nil {
		log.Fatalln("UnpauseActivity wf:", err)
	}
	var wfOut string
	if err := we.Get(ctx, &wfOut); err != nil || wfOut != "done" {
		log.Fatalf("wf result %q %v", wfOut, err)
	}

	// --- SAA path
	hs, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  actSaa,
		TaskQueue:           tq,
		StartToCloseTimeout: 60 * time.Second,
		HeartbeatTimeout:    5 * time.Second,
	}, Pausy)
	if err != nil {
		log.Fatalln("SAA start:", err)
	}
	aid := actSaa
	arid := hs.GetRunID()
	time.Sleep(500 * time.Millisecond)

	// Shapes: (1) empty workflow id, run = activity run (2) workflowId = activity id (3) both from handle
	shapes := []struct {
		name string
		exec *commonpb.WorkflowExecution
	}{
		{"emptyWf_runActivityRun", &commonpb.WorkflowExecution{WorkflowId: "", RunId: arid}},
		{"actId_wf_runActivityRun", &commonpb.WorkflowExecution{WorkflowId: aid, RunId: arid}},
		{"actId_emptyRun", &commonpb.WorkflowExecution{WorkflowId: aid, RunId: ""}},
	}
	var perr, uperr error
	okSaa := false
	for _, s := range shapes {
		_, perr = ws.PauseActivity(ctx, &workflowservice.PauseActivityRequest{
			Namespace: ns, Execution: s.exec,
			Activity:  &workflowservice.PauseActivityRequest_Id{Id: aid},
			Reason:    "parity-test",
		})
		if perr != nil {
			continue
		}
		_, uperr = ws.UnpauseActivity(ctx, &workflowservice.UnpauseActivityRequest{
			Namespace: ns, Execution: s.exec,
			Activity:  &workflowservice.UnpauseActivityRequest_Id{Id: aid},
		})
		if uperr == nil {
			okSaa = true
			break
		}
	}
	if !okSaa {
		fmt.Println("MISMATCH: SAA Pause/Unpause. last pause=", perr, "last unpause=", uperr)
		os.Exit(1)
	}
	var saaOut string
	if err := hs.Get(ctx, &saaOut); err != nil || saaOut != "done" {
		log.Fatalf("saa %q %v", saaOut, err)
	}
	fmt.Println("PASS")
}
