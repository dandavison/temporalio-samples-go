package main

import (
	"context"
	"log"
	"time"

	"github.com/pborman/uuid"
	"github.com/temporalio/samples-go/early-return"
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

	updateHandle, err := c.UpdateWorkflow(ctxWithTimeout, client.UpdateWorkflowOptions{
		UpdateName:        earlyreturn.UpdateName,
		WaitForStage:      client.WorkflowUpdateStageCompleted,
		StartWorkflow:     earlyreturn.Workflow,
		StartWorkflowArgs: []any{tx},
		StartWorkflowOptions: &client.StartWorkflowOptions{
			ID:        "early-return-workflow-ID-" + tx.ID,
			TaskQueue: earlyreturn.TaskQueueName,
		},
	})
	if err != nil {
		log.Fatalln("Error starting workflow and waiting for update result:", err)
	}
	var earlyReturnResult any
	err = updateHandle.Get(ctxWithTimeout, &earlyReturnResult)
	if err != nil {
		// The workflow will continue running, cancelling the transaction.

		// NOTE: If the error is retryable, a retry attempt must use a unique workflow ID.
		log.Fatalln("Error obtaining update result:", err)
	}

	log.Println("Transaction initialized successfully")
	// The workflow will continue running, completing the transaction.
}
