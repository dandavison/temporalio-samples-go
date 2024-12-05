package main

import (
	"context"
	"log"
	"time"

	"github.com/pborman/uuid"
	"github.com/temporalio/samples-go/early-return"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
)

func main() {
	c, err := client.Dial(client.Options{})
	if err != nil {
		log.Fatalln("Unable to create client", err)
	}
	defer c.Close()

	ctxWithTimeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tx := earlyreturn.Transaction{ID: uuid.New(), SourceAccount: "Bob", TargetAccount: "Alice", Amount: 100}

	workflowRun, err := c.ExecuteWorkflow(ctxWithTimeout, client.StartWorkflowOptions{
		ID:                       "early-return-workflow-ID-" + tx.ID,
		WorkflowIDConflictPolicy: enumspb.WORKFLOW_ID_CONFLICT_POLICY_FAIL,
		TaskQueue:                earlyreturn.TaskQueueName,
	}, earlyreturn.Workflow, tx)
	if err != nil {
		log.Fatalln("Error starting workflow:", err)
	}

	updateHandle, err := c.UpdateWorkflow(ctxWithTimeout, client.UpdateWorkflowOptions{
		UpdateName:   earlyreturn.UpdateName,
		WorkflowID:   workflowRun.GetID(),
		WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err != nil {
		log.Fatalln("Error issuing update:", err)
	}
	var earlyReturnResult any
	err = updateHandle.Get(ctxWithTimeout, &earlyReturnResult)
	if err != nil {
		// The workflow will continue running, cancelling the transaction.

		// NOTE: If the error is retryable, a retry attempt must use a unique workflow ID.
		log.Fatalln("Error obtaining update result:", err)
	}

	log.Println("Transaction initialized successfully, with runID:", workflowRun.GetRunID())
	// The workflow will continue running, completing the transaction.

}
