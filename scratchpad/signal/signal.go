package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

func Workflow(ctx workflow.Context, name string) (string, error) {
	var signalData string
	c := workflow.GetSignalChannel(ctx, "my-signal")
	s := workflow.NewSelector(ctx)
	s.AddReceive(c, func(c workflow.ReceiveChannel, more bool) {
		/* I am executing in the main workflow coroutine, right? */
		var data string
		c.Receive(ctx, &data)
		workflow.Sleep(ctx, 2*time.Second)
		signalData = data
	})
	s.Select(ctx)
	workflow.Await(ctx, func() bool { return signalData != "" })
	return "wf-result-" + signalData, nil
}

func Activity(ctx context.Context, name string) (string, error) {
	return "Hello " + name + "!", nil
}

func Starter(c client.Client) {
	wfID := "wf-id"
	workflowOptions := client.StartWorkflowOptions{
		ID:                    wfID,
		TaskQueue:             "hello-world",
		WorkflowIDReusePolicy: enums.WORKFLOW_ID_REUSE_POLICY_TERMINATE_IF_RUNNING,
	}
	ctx := context.Background()
	wfRun, err := c.ExecuteWorkflow(ctx, workflowOptions, Workflow, "wf-arg")
	if err != nil {
		log.Fatalln("Unable to execute workflow", err)
	}
	c.SignalWorkflow(ctx, wfID, wfRun.GetRunID(), "my-signal", "my-signal-arg")

	var wfResult string
	err = wfRun.Get(ctx, &wfResult)
	if err != nil {
		log.Fatalln("error getting workflow result", err)
	}
	fmt.Println("workflow result:", wfResult)
}

func Worker(c client.Client) {
	w := worker.New(c, "hello-world", worker.Options{})
	w.RegisterActivity(Activity)
	w.RegisterWorkflow(Workflow)
	if err := w.Run(worker.InterruptCh()); err != nil {
		log.Fatalln("unable to start worker", err)
	}
}

func main() {
	c, err := client.Dial(client.Options{})
	if err != nil {
		log.Fatalln("Unable to create client", err)
	}
	defer c.Close()
	go Worker(c)
	Starter(c)
}
