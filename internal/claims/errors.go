package claims

import "fmt"

type ErrorCode string

const (
	CodeInvalid       ErrorCode = "invalid_argument"
	CodeForbidden     ErrorCode = "forbidden"
	CodeNotFound      ErrorCode = "not_found"
	CodeConflict      ErrorCode = "conflict"
	CodeClosed        ErrorCode = "claim_closed"
	CodeInvalidState  ErrorCode = "invalid_state"
	CodeCoverageLimit ErrorCode = "coverage_limit"
)

type DomainError struct {
	Code    ErrorCode
	Message string
}

func (e *DomainError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func problem(code ErrorCode, message string) error {
	return &DomainError{Code: code, Message: message}
}
