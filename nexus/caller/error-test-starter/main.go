package main

import (
	"context"
	"log"
	"os"
	"time"

	"go.temporal.io/sdk/client"

	"github.com/temporalio/samples-go/nexus/caller"
	"github.com/temporalio/samples-go/nexus/options"
	"github.com/temporalio/samples-go/nexus/service"
)

func main() {
	clientOptions, err := options.ParseClientOptionFlags(os.Args[1:])
	if err != nil {
		log.Fatalf("Invalid arguments: %v", err)
	}
	c, err := client.Dial(clientOptions)
	if err != nil {
		log.Fatalln("Unable to create client", err)
	}
	defer c.Close()

	// Test all error scenarios
	actions := []service.ActionInOperation{
		service.RaiseApplicationError,
		service.RaiseCustomError,
		service.RaiseCustomErrorWithCauseOfCustomError,
		service.RaiseApplicationErrorWithCauseOfCustomError,
		service.RaiseNexusHandlerError,
		service.RaiseNexusHandlerErrorWithCauseOfCustomError,
		service.RaiseNexusOperationErrorWithCauseOfCustomError,
	}

	for _, action := range actions {
		runErrorTestWorkflow(c, action)
	}
}

func runErrorTestWorkflow(c client.Client, action service.ActionInOperation) {
	ctx := context.Background()
	workflowOptions := client.StartWorkflowOptions{
		ID:        "nexus_error_test_workflow_" + string(action) + "_" + time.Now().Format("20060102150405"),
		TaskQueue: caller.TaskQueue,
	}

	log.Printf("Starting error test workflow for action: %s", action)
	wr, err := c.ExecuteWorkflow(ctx, workflowOptions, caller.ErrorTestCallerWorkflow, action)
	if err != nil {
		log.Printf("Error executing workflow for action %s: %v", action, err)
		return
	}

	// Wait for the workflow completion
	err = wr.Get(context.Background(), nil)
	if err != nil {
		log.Printf("Workflow failed for action %s: %v", action, err)
	} else {
		log.Printf("Completed error test workflow for action: %s", action)
	}
}
