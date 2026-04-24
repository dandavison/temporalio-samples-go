# SAA parity: cancel_requires_heartbeat

## Expected (from parity brief)

- **(a) No heartbeat:** After ~500ms, request cancel. Activity should return `"normal-done"`, `nil` because cancellation does not reach the activity without heartbeats. **Parity** between workflow-executed and standalone paths.
- **(b) With heartbeat:** After ~500ms, cancel. Activity should return a cancel-family error. **Parity** between both paths.

## Observed (local run)

- **(a)** **WF path** (`client.CancelWorkflow` + `we.Get`): `workflow execution error ...: canceled` (no `"normal-done"` on the client). **SAA path** (`handle.Cancel` + `h.Get`): `nil`, out=`"normal-done"`. **No parity** for (a) on client-visible results.
- **(b)** Both paths: cancel-family errors on `we.Get` / `h.Get` — **parities** in this run.

## Reproducer

```bash
go run ./saa-parity/cancel_requires_heartbeat
```

## Hypothesized cause

`CancelWorkflow` ends the workflow run; the client observes workflow **canceled** on `we.Get` even if the in-process activity (no heartbeat) would still be allowed to run to `normal-done` in isolation. Standalone `handle.Cancel` is scoped to the activity and matches the "cancel does not propagate without heartbeat" model on the SAA result path.

## Versions

- `go.temporal.io/sdk` v1.42.0 (from samples-go go.mod)
- Server: `localhost:7233`, `default` namespace, standalone + CHASM enabled (per user)
