// @@@SNIPSTART samples-go-nexus-caller-workflow
package caller

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/nexus-rpc/sdk-go/nexus"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/temporalio/samples-go/nexus/service"
)

const (
	TaskQueue    = "my-caller-workflow-task-queue"
	endpointName = "my-nexus-endpoint-name"
)

func EchoCallerWorkflow(ctx workflow.Context, message string) (string, error) {
	c := workflow.NewNexusClient(endpointName, service.HelloServiceName)

	fut := c.ExecuteOperation(ctx, service.EchoOperationName, service.EchoInput{Message: message}, workflow.NexusOperationOptions{})

	var res service.EchoOutput
	if err := fut.Get(ctx, &res); err != nil {
		return "", err
	}

	return res.Message, nil
}

func HelloCallerWorkflow(ctx workflow.Context, name string, language service.Language) (string, error) {
	c := workflow.NewNexusClient(endpointName, service.HelloServiceName)

	fut := c.ExecuteOperation(ctx, service.HelloOperationName, service.HelloInput{Name: name, Language: language}, workflow.NexusOperationOptions{})
	var res service.HelloOutput

	// Optionally wait for the operation to be started. NexusOperationExecution will contain the operation token in
	// case this operation is asynchronous, which is a handle that can be used to perform additional actions like
	// cancelling an operation.
	var exec workflow.NexusOperationExecution
	if err := fut.GetNexusOperationExecution().Get(ctx, &exec); err != nil {
		return "", err
	}
	if err := fut.Get(ctx, &res); err != nil {
		return "", err
	}

	return res.Message, nil
}

func ErrorTestCallerWorkflow(ctx workflow.Context, action service.ActionInOperation) error {
	c := workflow.NewNexusClient(endpointName, service.HelloServiceName)

	fut := c.ExecuteOperation(ctx, service.ErrorTestOperationName, service.ErrorTestInput{Action: action}, workflow.NexusOperationOptions{})

	var res service.ErrorTestOutput
	if err := fut.Get(ctx, &res); err != nil {
		logger := workflow.GetLogger(ctx)
		logger.Info(fmt.Sprintf("\n🌈 %s:\n%s\n\n", action, formatError(err)))
	}
	return nil
}

func formatError(err error) string {
	var sb strings.Builder
	formatErrorRecursive(err, &sb, 0)
	return sb.String()
}

func formatErrorRecursive(err error, sb *strings.Builder, level int) {
	if err == nil {
		return
	}

	indent := strings.Repeat("    ", level)
	sb.WriteString(indent)

	switch e := err.(type) {
	case *temporal.ApplicationError:
		sb.WriteString(fmt.Sprintf(
			"%s(message=\"%s\", type=\"%s\", nonRetryable=%t)",
			reflect.TypeOf(e).String(),
			getMessageOrDefault(e.Error()),
			getTypeOrDefault(e.Type()),
			e.NonRetryable(),
		))
	case *temporal.NexusOperationError:
		sb.WriteString(fmt.Sprintf(
			"%s(message=\"%s\", scheduledEventId=\"%s\", operationToken=\"%s\")",
			reflect.TypeOf(e).String(),
			getMessageOrDefault(e.Error()),
			"scheduledEventId", // Note: these fields might not be accessible in Go SDK
			"operationToken",
		))
	case *nexus.HandlerError:
		sb.WriteString(fmt.Sprintf(
			"%s(message=\"%s\", type=\"%s\", nonRetryable=%t)",
			reflect.TypeOf(e).String(),
			getMessageOrDefault(e.Error()),
			getTypeOrDefault(string(e.Type)),
			!e.Retryable(),
		))
	default:
		// Generic error handling
		sb.WriteString(fmt.Sprintf(
			"%s(message=\"%s\")",
			reflect.TypeOf(e).String(),
			getMessageOrDefault(e.Error()),
		))
	}

	// Handle nested errors
	if unwrapped := errors.Unwrap(err); unwrapped != nil {
		sb.WriteString("\n")
		formatErrorRecursive(unwrapped, sb, level+1)
	}
}

func getMessageOrDefault(message string) string {
	if message == "" {
		return "no-message-attr"
	}
	return message
}

func getTypeOrDefault(typ string) string {
	if typ == "" {
		return "no-type-attr"
	}
	return typ
}

// @@@SNIPEND
