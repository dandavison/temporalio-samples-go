This mutex workflow demos an ability to lock/unlock a particular resource within a particular Temporal namespace
so that other workflows within the same namespace wait until the resource lock is released. This is useful
when we want to avoid race conditions or parallel mutually exclusive operations on the same resource.

One way of coordinating parallel processing is to use Temporal signals with `SignalWithStartWorkflow` and
make sure signals are getting processed sequentially, however the logic might become too complex if we
need to lock two or more resources at the same time. The mutex workflow pattern shown here can simplify that.

`SampleWorkflowWithMutex` is a workflow with a critical section that must be executed exclusively. In addition, a single instance of `MutexWorkflow` acts as a distributed lock service. This example enqueues two long-running `SampleWorkflowWithMutex` workflows that execute concurrently. On entry to the critical section, the workflow sends a `request-lock-event` signal to the `MutexWorkflow` and blocks until it receives an `acquire-lock-event` signal. On exit it sends a `releaseLock` signal to the `MutexWorkflow`. The `request-lock-event` signal is sent using `SignalWithStartWorkflow` in order to start the `MutexWorkflow` if it was not already running. This is done using a Local Activity, since SignalWithStart cannot be sent directly from a workflow.


### Steps to run this sample:
1) Run a [Temporal service](https://github.com/temporalio/samples-go/tree/main/#how-to-use).
2) Run the following command to start the worker
```
go run mutex/worker/main.go
```
3) Run the following command to start the example
```
go run mutex/starter/main.go
```

You should see that second workflow critical section is executed when first workflow
critical operation is finished.
