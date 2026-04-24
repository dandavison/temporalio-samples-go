// SAA vs workflow-activity parity: activity.GetInfo() fields.
// Note: go.temporal.io/sdk activity.Info does not expose ScheduleToStartTimeout; comparison uses available fields.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

// InfoSnapshot holds comparable fields from activity.GetInfo (workflow-safe to return).
type InfoSnapshot struct {
	WorkflowExecutionID   string
	WorkflowExecutionRun  string
	ActivityRunID         string
	ActivityID            string
	ActivityTypeName      string
	TaskQueue             string
	Attempt               int32
	ScheduleToClose       time.Duration
	StartToClose          time.Duration
	Heartbeat             time.Duration
	IsWorkflowActivityVal bool
}

func Snapshot(ctx context.Context) (InfoSnapshot, error) {
	i := activity.GetInfo(ctx)
	return InfoSnapshot{
		WorkflowExecutionID:   i.WorkflowExecution.ID,
		WorkflowExecutionRun:  i.WorkflowExecution.RunID,
		ActivityRunID:         i.ActivityRunID,
		ActivityID:            i.ActivityID,
		ActivityTypeName:      i.ActivityType.Name,
		TaskQueue:             i.TaskQueue,
		Attempt:               i.Attempt,
		ScheduleToClose:       i.ScheduleToCloseTimeout,
		StartToClose:          i.StartToCloseTimeout,
		Heartbeat:             i.HeartbeatTimeout,
		IsWorkflowActivityVal: i.IsWorkflowActivity(),
	}, nil
}

// InfoWF runs Snapshot with StartToCloseTimeout=10s.
func InfoWF(ctx workflow.Context) (InfoSnapshot, error) {
	ao := workflow.ActivityOptions{StartToCloseTimeout: 10 * time.Second}
	ctx = workflow.WithActivityOptions(ctx, ao)
	var s InfoSnapshot
	if err := workflow.ExecuteActivity(ctx, Snapshot).Get(ctx, &s); err != nil {
		return InfoSnapshot{}, err
	}
	return s, nil
}

func mustClient() client.Client {
	c, err := client.Dial(client.Options{HostPort: "localhost:7233", Namespace: "default"})
	if err != nil {
		log.Fatalln("dial client:", err)
	}
	return c
}

func mismatch(field, wfv, saav string) {
	fmt.Printf("MISMATCH: %s wf=%s saa=%s\n", field, wfv, saav)
}

func main() {
	c := mustClient()
	defer c.Close()
	u := uuid.NewString()
	tq := fmt.Sprintf("go-saa-parity-activity_info-%s", u)
	wfID := "saa-parity-activity_info-wf-" + u
	actID := "saa-snapshot-" + u

	w := worker.New(c, tq, worker.Options{})
	w.RegisterActivity(Snapshot)
	w.RegisterWorkflow(InfoWF)
	if err := w.Start(); err != nil {
		log.Fatalln("worker start:", err)
	}
	defer w.Stop()
	time.Sleep(200 * time.Millisecond)

	ctx := context.Background()
	we, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: wfID, TaskQueue: tq}, InfoWF)
	if err != nil {
		log.Fatalln("ExecuteWorkflow:", err)
	}
	var wfInfo InfoSnapshot
	if err := we.Get(ctx, &wfInfo); err != nil {
		log.Fatalln("workflow Get:", err)
	}

	h, err := c.ExecuteActivity(ctx, client.StartActivityOptions{
		ID:                  actID,
		TaskQueue:           tq,
		StartToCloseTimeout: 10 * time.Second,
	}, Snapshot)
	if err != nil {
		log.Fatalln("ExecuteActivity:", err)
	}
	var saaInfo InfoSnapshot
	if err := h.Get(ctx, &saaInfo); err != nil {
		log.Fatalln("SAA Get:", err)
	}

	exit := 0
	if wfInfo.WorkflowExecutionID == "" {
		mismatch("WorkflowExecution.ID", "<non-empty>", "")
		exit = 1
	}
	if wfInfo.WorkflowExecutionRun == "" {
		mismatch("WorkflowExecution.RunID", "<non-empty>", "")
		exit = 1
	}
	if !wfInfo.IsWorkflowActivityVal {
		mismatch("IsWorkflowActivity", "true", "false")
		exit = 1
	}
	if saaInfo.WorkflowExecutionID != "" {
		mismatch("SAA.WorkflowExecution.ID", `""`, saaInfo.WorkflowExecutionID)
		exit = 1
	}
	if saaInfo.WorkflowExecutionRun != "" {
		mismatch("SAA.WorkflowExecution.RunID", `""`, saaInfo.WorkflowExecutionRun)
		exit = 1
	}
	if saaInfo.ActivityRunID == "" {
		mismatch("SAA.ActivityRunID", "<non-empty>", "")
		exit = 1
	}
	if saaInfo.IsWorkflowActivityVal {
		mismatch("SAA.IsWorkflowActivity", "false", "true")
		exit = 1
	}
	if wfInfo.Attempt != 1 || saaInfo.Attempt != 1 {
		mismatch("Attempt", fmt.Sprintf("%d/%d", wfInfo.Attempt, saaInfo.Attempt), "1/1")
		exit = 1
	}
	if wfInfo.ActivityTypeName != saaInfo.ActivityTypeName {
		mismatch("ActivityType.Name", wfInfo.ActivityTypeName, saaInfo.ActivityTypeName)
		exit = 1
	}
	if wfInfo.StartToClose != saaInfo.StartToClose {
		mismatch("StartToCloseTimeout", wfInfo.StartToClose.String(), saaInfo.StartToClose.String())
		exit = 1
	}
	if wfInfo.TaskQueue == "" || saaInfo.TaskQueue == "" {
		mismatch("TaskQueue", fmt.Sprintf("wf=%q", wfInfo.TaskQueue), fmt.Sprintf("saa=%q", saaInfo.TaskQueue))
		exit = 1
	}
	if exit != 0 {
		os.Exit(1)
	}
	fmt.Println("PASS")
}
