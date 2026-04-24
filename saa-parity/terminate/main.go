// SAA vs workflow-activity parity: terminate (stubborn activity, no ctx check).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

func Stubborn(ctx context.Context) error {
	for {
		time.Sleep(100 * time.Millisecond)
	}
}

// TerminateWF runs Stubborn with 30s STC until the execution is stopped from outside.
func TerminateWF(ctx workflow.Context) error {
	ao := workflow.ActivityOptions{StartToCloseTimeout: 30 * time.Second}
	ctx = workflow.WithActivityOptions(ctx, ao)
	return workflow.ExecuteActivity(ctx, Stubborn).Get(ctx, nil)
}

func mustClient() client.Client {
	c, err := client.Dial(client.Options{HostPort: "localhost:7233", Namespace: "default"})
	if err != nil {
		log.Fatalln("dial client:", err)
	}
	return c
}

func mismatch(msg string) {
	fmt.Println("MISMATCH: " + msg)
}

func main() {
	c := mustClient()
	defer c.Close()
	u := uuid.NewString()
	tq := fmt.Sprintf("go-saa-parity-terminate-%s", u)
	ctx := context.Background()

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(Stubborn)
	w.RegisterWorkflow(TerminateWF)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)

	wfID := "saa-parity-term-wf-" + u
	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, TerminateWF)
	if err != nil {
		log.Fatalln("ExecuteWorkflow:", err)
	}
	time.Sleep(500 * time.Millisecond)
	if err := c.TerminateWorkflow(ctx, wfID, "", "test"); err != nil {
		log.Fatalln("TerminateWorkflow:", err)
	}
	dwe, err := c.DescribeWorkflowExecution(ctx, wfID, we.GetRunID())
	if err != nil {
		log.Fatalln("DescribeWorkflowExecution:", err)
	}
	wfSt := dwe.WorkflowExecutionInfo.GetStatus()
	wfStatusOK := wfSt == enumspb.WORKFLOW_EXECUTION_STATUS_TERMINATED
	wfGetErr := we.Get(ctx, nil)
	wfSuccess := wfGetErr == nil

	actID := "stubborn-" + u
	h, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  actID,
		TaskQueue:           tq,
		StartToCloseTimeout: 30 * time.Second,
	}, Stubborn)
	if err != nil {
		log.Fatalln("ExecuteActivity:", err)
	}
	time.Sleep(500 * time.Millisecond)
	if err := h.Terminate(ctx, client.TerminateActivityOptions{Reason: "test"}); err != nil {
		log.Fatalln("handle.Terminate:", err)
	}
	var dact *client.ActivityExecutionDescription
	for i := 0; i < 200; i++ {
		var err error
		dact, err = h.Describe(ctx, client.DescribeActivityOptions{})
		if err == nil && dact != nil && dact.Status != enumspb.ACTIVITY_EXECUTION_STATUS_RUNNING {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if dact == nil {
		mismatch("missing activity Describe after wait")
		os.Exit(1)
	}
	saaSt := dact.Status
	saaGetErr := h.Get(ctx, nil)
	saaSuccess := saaGetErr == nil
	saaNonComplete := saaSt != enumspb.ACTIVITY_EXECUTION_STATUS_COMPLETED

	exit := 0
	if !wfStatusOK {
		mismatch("workflow not TERMINATED: " + wfSt.String())
		exit = 1
	}
	if saaSt == enumspb.ACTIVITY_EXECUTION_STATUS_RUNNING {
		mismatch("SAA not left RUNNING in time")
		exit = 1
	}
	if saaSt == enumspb.ACTIVITY_EXECUTION_STATUS_COMPLETED {
		mismatch("SAA completed (unexpected success path)")
		exit = 1
	}
	if saaGetErr == nil {
		mismatch("SAA handle.Get should error")
		exit = 1
	}
	if wfSuccess {
		mismatch("workflow should not return success result")
		exit = 1
	}
	if saaSuccess {
		mismatch("SAA should not return success from Get")
		exit = 1
	}
	if !saaNonComplete {
		mismatch("SAA status should not be COMPLETED")
		exit = 1
	}
	if exit != 0 {
		os.Exit(1)
	}
	fmt.Println("PASS")
}
