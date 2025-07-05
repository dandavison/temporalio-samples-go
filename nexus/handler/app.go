// @@@SNIPSTART samples-go-nexus-handler
package handler

import (
	"context"
	"fmt"

	"github.com/nexus-rpc/sdk-go/nexus"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/temporalnexus"
	"go.temporal.io/sdk/workflow"

	"github.com/temporalio/samples-go/nexus/service"
)

// MyCustomError is a custom error type used for testing error handling
type MyCustomError struct {
	message string
}

func (e MyCustomError) Error() string {
	return e.message
}

// NewSyncOperation is a meant for exposing simple RPC handlers.
var EchoOperation = nexus.NewSyncOperation(service.EchoOperationName, func(ctx context.Context, input service.EchoInput, options nexus.StartOperationOptions) (service.EchoOutput, error) {
	// Use temporalnexus.GetClient to get the client that the worker was initialized with to perform client calls
	// such as signaling, querying, and listing workflows. Implementations are free to make arbitrary calls to other
	// services or databases, or perform simple computations such as this one.
	return service.EchoOutput(input), nil
})

// Use the NewWorkflowRunOperation constructor, which is the easiest way to expose a workflow as an operation.
// See alternatives at https://pkg.go.dev/go.temporal.io/sdk/temporalnexus.
var HelloOperation = temporalnexus.NewWorkflowRunOperation(service.HelloOperationName, HelloHandlerWorkflow, func(ctx context.Context, input service.HelloInput, options nexus.StartOperationOptions) (client.StartWorkflowOptions, error) {
	return client.StartWorkflowOptions{
		// Workflow IDs should typically be business meaningful IDs and are used to dedupe workflow starts.
		// For this example, we're using the request ID allocated by Temporal when the caller workflow schedules
		// the operation, this ID is guaranteed to be stable across retries of this operation.
		ID: options.RequestID,
		// Task queue defaults to the task queue this operation is handled on.
	}, nil
})

// ErrorTestOperation tests various error scenarios for error handling demonstration
var ErrorTestOperation = nexus.NewSyncOperation(service.ErrorTestOperationName, func(ctx context.Context, input service.ErrorTestInput, options nexus.StartOperationOptions) (service.ErrorTestOutput, error) {
	switch input.Action {
	case service.RaiseApplicationError:
		return service.ErrorTestOutput{}, temporal.NewNonRetryableApplicationError("application error 1", "my-application-error-type", nil)

	case service.RaiseCustomError:
		return service.ErrorTestOutput{}, MyCustomError{message: "Custom error 1"}

	case service.RaiseCustomErrorWithCauseOfCustomError:
		// Create a custom error with another custom error as cause
		innerErr := MyCustomError{message: "Custom error 2"}
		// Note: Go doesn't have initCause like Java, but we can create nested errors
		return service.ErrorTestOutput{}, fmt.Errorf("Custom error 1: %w", innerErr)

	case service.RaiseApplicationErrorWithCauseOfCustomError:
		customErr := MyCustomError{message: "Custom error 2"}
		return service.ErrorTestOutput{}, temporal.NewNonRetryableApplicationError("application error 1", "my-application-error-type", customErr)

	case service.RaiseNexusHandlerError:
		return service.ErrorTestOutput{}, nexus.HandlerErrorf(nexus.HandlerErrorTypeNotFound, "Handler error 1")

	case service.RaiseNexusHandlerErrorWithCauseOfCustomError:
		// Note: HandlerError doesn't directly support causes in the same way, but we can wrap the error
		customErr := MyCustomError{message: "Custom error 2"}
		return service.ErrorTestOutput{}, &nexus.HandlerError{
			Type:  nexus.HandlerErrorTypeNotFound,
			Cause: fmt.Errorf("Handler error 1: %w", customErr),
		}

	case service.RaiseNexusOperationErrorWithCauseOfCustomError:
		customErr := MyCustomError{message: "Custom error 2"}
		appErr := temporal.NewNonRetryableApplicationError("application error 1", "my-application-error-type", customErr)
		return service.ErrorTestOutput{}, nexus.NewOperationFailedError(appErr.Error())

	default:
		return service.ErrorTestOutput{Message: "Unreachable"}, nil
	}
})

func HelloHandlerWorkflow(_ workflow.Context, input service.HelloInput) (service.HelloOutput, error) {
	switch input.Language {
	case service.EN:
		return service.HelloOutput{Message: "Hello " + input.Name + " 👋"}, nil
	case service.FR:
		return service.HelloOutput{Message: "Bonjour " + input.Name + " 👋"}, nil
	case service.DE:
		return service.HelloOutput{Message: "Hallo " + input.Name + " 👋"}, nil
	case service.ES:
		return service.HelloOutput{Message: "¡Hola! " + input.Name + " 👋"}, nil
	case service.TR:
		return service.HelloOutput{Message: "Merhaba " + input.Name + " 👋"}, nil
	}
	return service.HelloOutput{}, fmt.Errorf("unsupported language %q", input.Language)
}

// @@@SNIPEND
