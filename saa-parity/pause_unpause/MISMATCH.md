# SAA parity: pause_unpause (PauseActivity / UnpauseActivity RPCs)

## Expected

- **WF path:** `PauseActivity` with `namespace`, `Execution{WorkflowId, RunId}` from the workflow run, and `Activity=Id` succeeds; `UnpauseActivity` same; activity completes with `"done"`.
- **SAA path:** The same gRPCs should be usable for standalone activities with some `Execution` form (empty `WorkflowId` + `RunId=activityRunId`, or `WorkflowId=activityId`, etc. per product behavior).

## Observed (dev server, CHASM + standalone enabled)

- **WF path:** Succeeds: pause → wait 1s → unpause → `we.Get` returns `"done"`.
- **SAA path:** `PauseActivity` returns an error, e.g. `workflow not found for ID: <activity id>` when `Execution` used `WorkflowId` set to the activity’s business id (or similar), for all three trial shapes in `main.go`. No shape succeeded in this run, so the sample exits non-zero with `MISMATCH: SAA Pause/Unpause`.

## Reproducer

```bash
go run ./saa-parity/pause_unpause
```

## Hypothesized cause

`PauseActivity` is modelled in the API as *the workflow that scheduled* the activity. Standalone activities may not have a classic `WorkflowExecution` reference in the way the first RPC implementations expect, or require a different `Execution` shape than workflow activities.

## Versions

- go.temporal.io/api v1.62.7, go.temporal.io/sdk v1.42.0
- Server: `localhost:7233` / `default`, standalone + CHASM enabled (per test setup)
