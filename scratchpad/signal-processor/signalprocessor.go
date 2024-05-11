package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	wf "go.temporal.io/sdk/workflow"
)

const (
	signalName = "my-signal"
	tq         = "tq"
	wfID       = "wf-id"
)

var wft = 0

func signalProcessor(ctx wf.Context) error {
	fmt.Printf("In WF (WFT = %d)\n", wft)
	wft++
	if wft < 3 {
		ch := wf.GetSignalChannel(ctx, signalName)
		actx := wf.WithActivityOptions(ctx, wf.ActivityOptions{StartToCloseTimeout: 10 * time.Second})
		for {
			var data string
			s := wf.NewSelector(ctx)
			s.AddReceive(ch, func(ch wf.ReceiveChannel, more bool) {
				ch.Receive(ctx, &data)
				fmt.Printf("In WF, scheduling activity (WFT = %d): %s\n", wft, data)
				wf.ExecuteActivity(actx, processSignal, data)
			})
			s.AddDefault(func() {})
			s.Select(ctx)
			if false {
				break // appease compiler
			}
		}
	}
	panic("deliberate fail wft")
}

func processSignal(ctx context.Context, data string) error {
	fmt.Printf("In activity (WFT = %d): %s\n", wft, data)
	return nil
}

func Starter(c client.Client) {
	ctx := context.Background()
	wfRun, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:                    wfID,
		TaskQueue:             tq,
		WorkflowIDReusePolicy: enums.WORKFLOW_ID_REUSE_POLICY_TERMINATE_IF_RUNNING,
	}, signalProcessor)
	if err != nil {
		log.Fatalln("Unable to execute workflow", err)
	}
	for i := 0; i < 3; i++ {
		c.SignalWorkflow(ctx, wfID, wfRun.GetRunID(), signalName, fmt.Sprintf("signal-arg-%d", i))
		time.Sleep(time.Second)
	}
	wfRun.Get(ctx, nil)
}

func Worker(c client.Client) worker.Worker {
	w := worker.New(c, tq, worker.Options{DisableStickyExecution: true})

	w.RegisterActivity(processSignal)
	w.RegisterWorkflow(signalProcessor)
	w.Start()
	return w
}

func main() {
	c, err := client.Dial(client.Options{Logger: noopLogger{}})
	if err != nil {
		log.Fatalln("Unable to create client", err)
	}
	worker.SetStickyWorkflowCacheSize(1)
	defer c.Close()
	worker := make(chan worker.Worker)
	go func() {
		worker <- Worker(c)
	}()
	Starter(c)
	(<-worker).Stop()
}

type noopLogger struct{}

func (l noopLogger) Debug(string, ...interface{}) {}
func (l noopLogger) Info(string, ...interface{})  {}
func (l noopLogger) Warn(s string, args ...interface{}) {
	fmt.Printf("WARNING: %s (%v)", s, args)
}
func (l noopLogger) Error(s string, args ...interface{}) {
	fmt.Printf("ERROR: %s (%v)", s, args)
}
