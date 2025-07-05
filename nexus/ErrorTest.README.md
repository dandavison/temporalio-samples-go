# Nexus Error Testing

This sample demonstrates how various types of errors are handled in Nexus operations. It tests different error scenarios to show how errors propagate through the Nexus call chain.

## Getting Started

### Start Temporal Server

```bash
temporal server start-dev
```

### Initialize Environment

In a separate terminal window:

#### Create caller and target namespaces

```bash
temporal operator namespace create --namespace my-target-namespace
temporal operator namespace create --namespace my-caller-namespace
```

#### Create Nexus endpoint

> NOTE: this must be run in the `nexus` sample directory.

```bash
temporal operator nexus endpoint create \
  --name my-nexus-endpoint-name \
  --target-namespace my-target-namespace \
  --target-task-queue my-handler-task-queue \
  --description-file ./service/description.md
```

## Running the Error Tests

In separate terminal windows:

### Start Nexus handler worker

```bash
cd handler
go run ./worker \
    -target-host localhost:7233 \
    -namespace my-target-namespace
```

### Start Nexus caller worker

```bash
cd caller
go run ./worker \
    -target-host localhost:7233 \
    -namespace my-caller-namespace
```

### Run error test starter

```bash
cd caller
go run ./error-test-starter \
    -target-host localhost:7233 \
    -namespace my-caller-namespace
```

## Error Scenarios Tested

The error test covers the following scenarios:

1. **RAISE_APPLICATION_ERROR** - Tests Temporal ApplicationError
2. **RAISE_CUSTOM_ERROR** - Tests custom Go error types
3. **RAISE_CUSTOM_ERROR_WITH_CAUSE_OF_CUSTOM_ERROR** - Tests nested custom errors
4. **RAISE_APPLICATION_ERROR_WITH_CAUSE_OF_CUSTOM_ERROR** - Tests ApplicationError with custom error cause
5. **RAISE_NEXUS_HANDLER_ERROR** - Tests Nexus HandlerError
6. **RAISE_NEXUS_HANDLER_ERROR_WITH_CAUSE_OF_CUSTOM_ERROR** - Tests HandlerError with custom error cause
7. **RAISE_NEXUS_OPERATION_ERROR_WITH_CAUSE_OF_CUSTOM_ERROR** - Tests Nexus OperationError with custom error cause

Each test will show how the errors are formatted and displayed, including error messages, types, and retry behavior.

## Expected Output

You should see formatted error information in the worker logs, showing how different error types are handled and propagated through the Nexus operation chain. The error information includes:

- Error type and class name
- Error messages
- Retry behavior (retryable/non-retryable)
- Nested error causes where applicable

This demonstrates the error handling capabilities of Nexus operations and how different error types behave in the Go SDK. 