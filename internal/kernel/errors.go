package kernel

import (
	"fmt"
	"net/http"
)

// ErrorCode is a stable machine-readable error code shared across API, CLI, and clients.
type ErrorCode string

const (
	ErrCodeTypeUnavailable    ErrorCode = "TYPE_UNAVAILABLE"
	ErrCodeSchemaInvalid      ErrorCode = "SCHEMA_INVALID"
	ErrCodeVersionConflict    ErrorCode = "VERSION_CONFLICT"
	ErrCodeDependencyCycle    ErrorCode = "DEPENDENCY_CYCLE"
	ErrCodeIncompatibleTarget ErrorCode = "INCOMPATIBLE_TARGET"
	ErrCodePlanStale          ErrorCode = "PLAN_STALE"
	ErrCodeCapabilityDisabled ErrorCode = "CAPABILITY_DISABLED"
	ErrCodeResultUnknown      ErrorCode = "RESULT_UNKNOWN"
	ErrCodeUnauthorized       ErrorCode = "UNAUTHORIZED"
	ErrCodeForbidden          ErrorCode = "FORBIDDEN"
	ErrCodeNotFound           ErrorCode = "NOT_FOUND"
	ErrCodeConflict           ErrorCode = "CONFLICT"
	ErrCodeBadRequest         ErrorCode = "BAD_REQUEST"
	ErrCodeInternal           ErrorCode = "INTERNAL_ERROR"
	ErrCodeUnavailable        ErrorCode = "UPSTREAM_UNAVAILABLE"
	ErrCodeApprovalRequired   ErrorCode = "APPROVAL_REQUIRED"
	ErrCodeApprovalStale      ErrorCode = "APPROVAL_STALE"
	ErrCodeQuotaExceeded      ErrorCode = "QUOTA_EXCEEDED"
	ErrCodeRateLimited        ErrorCode = "RATE_LIMITED"
)

// Error is a structured domain/platform error suitable for scrubbed API responses.
type Error struct {
	Code      ErrorCode `json:"code"`
	Message   string    `json:"message"`
	Field     string    `json:"field,omitempty"`
	Binding   string    `json:"binding,omitempty"`
	TargetID  string    `json:"targetId,omitempty"`
	RequestID string    `json:"requestId,omitempty"`
	Retryable bool      `json:"retryable"`
	Details   any       `json:"details,omitempty"`
	Cause     error     `json:"-"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Field != "" || e.Binding != "" || e.TargetID != "" {
		return fmt.Sprintf("%s: %s (field=%s binding=%s targetId=%s)", e.Code, e.Message, e.Field, e.Binding, e.TargetID)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func NewError(code ErrorCode, msg string) *Error {
	return &Error{Code: code, Message: msg}
}

func WrapError(code ErrorCode, msg string, cause error) *Error {
	return &Error{Code: code, Message: msg, Cause: cause}
}

func (e *Error) WithLocation(field, binding, targetID string) *Error {
	cp := *e
	cp.Field = field
	cp.Binding = binding
	cp.TargetID = targetID
	return &cp
}

func (e *Error) WithRetryable(retryable bool) *Error {
	cp := *e
	cp.Retryable = retryable
	return &cp
}

func (e *Error) WithDetails(details any) *Error {
	cp := *e
	cp.Details = details
	return &cp
}

func (e *Error) HTTPStatus() int {
	switch e.Code {
	case ErrCodeUnauthorized:
		return http.StatusUnauthorized
	case ErrCodeForbidden:
		return http.StatusForbidden
	case ErrCodeNotFound:
		return http.StatusNotFound
	case ErrCodeConflict, ErrCodeVersionConflict, ErrCodePlanStale, ErrCodeApprovalStale:
		return http.StatusConflict
	case ErrCodeSchemaInvalid, ErrCodeBadRequest, ErrCodeDependencyCycle, ErrCodeIncompatibleTarget:
		return http.StatusBadRequest
	case ErrCodeCapabilityDisabled, ErrCodeTypeUnavailable, ErrCodeUnavailable:
		return http.StatusServiceUnavailable
	case ErrCodeApprovalRequired:
		return http.StatusPreconditionRequired
	case ErrCodeQuotaExceeded:
		return http.StatusUnprocessableEntity
	case ErrCodeRateLimited:
		return http.StatusTooManyRequests
	case ErrCodeResultUnknown:
		return http.StatusAccepted
	default:
		return http.StatusInternalServerError
	}
}
