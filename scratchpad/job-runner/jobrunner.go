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

// ------------------------------------------------------------------------------------------------
// SDK internals toy prototype

type WorkflowInterals struct {
	readyToExecuteHandler map[string]bool
}

func (w *WorkflowInterals) acceptUpdate(updateID string) {
	// This will be done by the SDK prior to invoking handler
	// By default, handlers are ready to execute immediately after the update is accepted.
	w.readyToExecuteHandler[updateID] = true
}

func (w *WorkflowInterals) waitUntilReadyToExecute(ctx workflow.Context, updateID string) {
	workflow.Await(ctx, func() bool { return w.readyToExecuteHandler[updateID] })
}

var workflowInternals = WorkflowInterals{
	readyToExecuteHandler: map[string]bool{},
}

// ------------------------------------------------------------------------------------------------

const (
	tq  = "tq"
	wid = "wid"
)

type Job struct {
	UpdateID                 string `json:"update_id"`
	DependsOn                []int  `json:"depends_on"`
	AfterTime                int    `json:"after_time,omitempty"`
	Name                     string `json:"name"`
	Run                      string `json:"run"`
	PythonInterpreterVersion string `json:"python_interpreter_version,omitempty"`
}

type JobOutput struct {
	Status int    `json:"status"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}

func jobRunner(ctx workflow.Context) error {
	workflow.SetUpdateHandlerWithOptions(ctx, "run-shell-script-job", func(ctx workflow.Context, job Job) (JobOutput, error) {
		// Please pretend that this is done automatically by the SDK
		workflowInternals.waitUntilReadyToExecute(ctx, job.UpdateID)
		// ---------------------------------------------------------

		jobOutput := JobOutput{}
		ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 10 * time.Second})

		var securityErrors string
		if err := workflow.ExecuteActivity(ctx, RunShellScriptSecurityLinter, job.Run).Get(ctx, &securityErrors); err != nil {
			return jobOutput, err
		}
		if securityErrors != "" {
			jobOutput.Status = 1
			jobOutput.Stderr = securityErrors
			return jobOutput, nil
		}

		if err := workflow.ExecuteActivity(ctx, RunJob, job).Get(ctx, &jobOutput); err != nil {
			return jobOutput, err
		}
		return jobOutput, nil
	}, workflow.UpdateHandlerOptions{Validator: func(ctx workflow.Context, job Job) error {
		// Please pretend that this is done automatically by the SDK
		workflowInternals.acceptUpdate(job.UpdateID)
		return nil
	}})
	workflow.SetUpdateHandlerWithOptions(ctx, "run-python-job", func(ctx workflow.Context, job Job) (JobOutput, error) {
		// Please pretend that this is done automatically by the SDK
		workflowInternals.waitUntilReadyToExecute(ctx, job.UpdateID)
		// ---------------------------------------------------------

		jobOutput := JobOutput{}
		ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 10 * time.Second})

		var haveVersion bool
		if err := workflow.ExecuteActivity(ctx, CheckPythonInterpreterVersion, job.Run).Get(ctx, &haveVersion); err != nil {
			return jobOutput, err
		}
		if !haveVersion {
			jobOutput.Status = 1
			jobOutput.Stderr = fmt.Sprintln("Python interpreter version", job.PythonInterpreterVersion, "is not available.")
			return jobOutput, nil
		}

		if err := workflow.ExecuteActivity(ctx, RunJob, job).Get(ctx, &jobOutput); err != nil {
			return jobOutput, err
		}
		return jobOutput, nil
	}, workflow.UpdateHandlerOptions{Validator: func(ctx workflow.Context, job Job) error {
		// Please pretend that this is done automatically by the SDK
		workflowInternals.acceptUpdate(job.UpdateID)
		return nil
	}})
	workflow.Await(ctx, func() bool { return false })
	return nil
}

func RunJob(ctx context.Context, job Job) (JobOutput, error) {
	time.Sleep(100 * time.Millisecond)
	stdout := fmt.Sprintf("Ran job %s at %s", job.Name, time.Now().Format(time.RFC3339))
	fmt.Println(stdout)
	return JobOutput{
		Status: 0,
		Stdout: stdout,
		Stderr: "",
	}, nil
}

func RunShellScriptSecurityLinter(ctx context.Context, code string) (string, error) {
	time.Sleep(100 * time.Millisecond)
	return "", nil
}

func CheckPythonInterpreterVersion(ctx context.Context, version string) (bool, error) {
	time.Sleep(100 * time.Millisecond)
	return true, nil
}

func Starter(c client.Client) {
	ctx := context.Background()
	wfRun, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:                    wid,
		TaskQueue:             tq,
		WorkflowIDReusePolicy: enums.WORKFLOW_ID_REUSE_POLICY_TERMINATE_IF_RUNNING,
	}, jobRunner)
	if err != nil {
		log.Fatalln("Unable to execute workflow", err)
	}

	job1 := Job{
		UpdateID: "1",
		Name:     "ShouldRunFirst",
		Run:      "echo 'Hello world 1!'",
	}
	job2 := Job{
		UpdateID:                 "2",
		Name:                     "ShouldRunSecond",
		Run:                      "print('Hello world 2!')",
		PythonInterpreterVersion: "3.13",
	}

	// Submit jobs out of order
	upd2, err := c.UpdateWorkflow(ctx, wid, wfRun.GetRunID(), "run-python-job", job2)
	if err != nil {
		log.Fatalln("Failed to start update", err)
	}
	job2Output := JobOutput{}
	if err := upd2.Get(ctx, &job2Output); err != nil {
		log.Fatalln("Failed to get update result", err)
	}

	upd1, err := c.UpdateWorkflow(ctx, wid, wfRun.GetRunID(), "run-shell-script-job", job1)
	if err != nil {
		log.Fatalln("Failed to start update", err)
	}
	job1Output := JobOutput{}
	if err := upd1.Get(ctx, &job1Output); err != nil {
		log.Fatalln("Failed to get update result", err)
	}

	wfRun.Get(ctx, nil)
}

func Worker(c client.Client) worker.Worker {
	w := worker.New(c, tq, worker.Options{DisableStickyExecution: true})

	w.RegisterActivity(RunJob)
	w.RegisterActivity(RunShellScriptSecurityLinter)
	w.RegisterActivity(CheckPythonInterpreterVersion)

	w.RegisterWorkflow(jobRunner)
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
