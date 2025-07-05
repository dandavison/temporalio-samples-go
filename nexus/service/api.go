// @@@SNIPSTART samples-go-nexus-service
package service

const HelloServiceName = "my-hello-service"

// Echo operation
const EchoOperationName = "echo"

type EchoInput struct {
	Message string
}

type EchoOutput EchoInput

// Hello operation
const HelloOperationName = "say-hello"

type Language string

const (
	EN Language = "en"
	FR Language = "fr"
	DE Language = "de"
	ES Language = "es"
	TR Language = "tr"
)

type HelloInput struct {
	Name     string
	Language Language
}

type HelloOutput struct {
	Message string
}

// Error test operation
const ErrorTestOperationName = "test-error"

type ActionInOperation string

const (
	RaiseApplicationError                          ActionInOperation = "RAISE_APPLICATION_ERROR"
	RaiseCustomError                               ActionInOperation = "RAISE_CUSTOM_ERROR"
	RaiseCustomErrorWithCauseOfCustomError         ActionInOperation = "RAISE_CUSTOM_ERROR_WITH_CAUSE_OF_CUSTOM_ERROR"
	RaiseApplicationErrorWithCauseOfCustomError    ActionInOperation = "RAISE_APPLICATION_ERROR_WITH_CAUSE_OF_CUSTOM_ERROR"
	RaiseNexusHandlerError                         ActionInOperation = "RAISE_NEXUS_HANDLER_ERROR"
	RaiseNexusHandlerErrorWithCauseOfCustomError   ActionInOperation = "RAISE_NEXUS_HANDLER_ERROR_WITH_CAUSE_OF_CUSTOM_ERROR"
	RaiseNexusOperationErrorWithCauseOfCustomError ActionInOperation = "RAISE_NEXUS_OPERATION_ERROR_WITH_CAUSE_OF_CUSTOM_ERROR"
)

type ErrorTestInput struct {
	Action ActionInOperation
}

type ErrorTestOutput struct {
	Message string
}

// @@@SNIPEND
