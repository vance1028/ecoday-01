// Package errs carries the failures of the service in a machine readable form.
//
// Every failure the service reports is a *Coded: it carries a code the desk and
// the API both understand, a human readable detail, and optionally the cause it
// grew out of. Callers classify a failure with errors.Is against the package
// level failures below, never by reading the message text.
//
// A function that answers "which rule does this break?" returns *Coded so the
// caller can read the code off it directly. A function that answers "did this
// work?" returns error. The two must not be confused: a *Coded that is nil is
// not the same thing as a nil error once it has been put into an interface.
package errs

import (
	"errors"
	"fmt"
)

// Code names one kind of failure.
type Code string

// The codes the service reports.
const (
	CodeStationNotFound Code = "STATION_NOT_FOUND"
	CodeStationOffline  Code = "STATION_OFFLINE"

	CodeIndicatorUnknown Code = "INDICATOR_UNKNOWN"
	CodeLimitMissing     Code = "LIMIT_MISSING"
	CodeLimitExceeded    Code = "LIMIT_EXCEEDED"

	CodeReadingInvalid   Code = "READING_INVALID"
	CodeReadingDuplicate Code = "READING_DUPLICATE"
	CodeReadingNotFound  Code = "READING_NOT_FOUND"

	CodePermitNotFound Code = "PERMIT_NOT_FOUND"
	CodePermitExpired  Code = "PERMIT_EXPIRED"
	CodePermitOverload Code = "PERMIT_OVER_QUOTA"

	CodeTaskNotFound Code = "TASK_NOT_FOUND"
	CodeTaskClosed   Code = "TASK_CLOSED"

	CodeActivityNotFound Code = "ACTIVITY_NOT_FOUND"
	CodeActivityFull     Code = "ACTIVITY_FULL"
	CodeActivityClosed   Code = "ACTIVITY_CLOSED"

	CodeNameTooLong Code = "NAME_TOO_LONG"

	CodeBadRequest Code = "BAD_REQUEST"
	CodeDeadline   Code = "DEADLINE_REACHED"
	CodeBusy       Code = "SERVICE_BUSY"
)

// Codes returns every code the service reports, in declaration order.
func Codes() []Code {
	return []Code{
		CodeStationNotFound, CodeStationOffline,
		CodeIndicatorUnknown, CodeLimitMissing, CodeLimitExceeded,
		CodeReadingInvalid, CodeReadingDuplicate, CodeReadingNotFound,
		CodePermitNotFound, CodePermitExpired, CodePermitOverload,
		CodeTaskNotFound, CodeTaskClosed,
		CodeActivityNotFound, CodeActivityFull, CodeActivityClosed,
		CodeNameTooLong,
		CodeBadRequest, CodeDeadline, CodeBusy,
	}
}

// Known reports whether value names a code the service reports.
func Known(value Code) bool {
	for _, code := range Codes() {
		if code == value {
			return true
		}
	}
	return false
}

// Coded is a failure of the service.
type Coded struct {
	// Code says what kind of failure this is.
	Code Code
	// Detail is the human readable part of the message.
	Detail string
	// cause is the failure this one grew out of, if any.
	cause error
}

// New builds a failure without a cause.
func New(code Code, format string, args ...any) *Coded {
	return &Coded{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// Wrap builds a failure that grew out of cause.
func Wrap(code Code, cause error, format string, args ...any) *Coded {
	return &Coded{Code: code, Detail: fmt.Sprintf(format, args...), cause: cause}
}

// Error renders the failure.
func (c *Coded) Error() string {
	if c == nil {
		return "<nil>"
	}
	head := string(c.Code)
	if c.Detail != "" {
		head += ": " + c.Detail
	}
	if c.cause != nil {
		return head + ": " + c.cause.Error()
	}
	return head
}

// Unwrap returns the failure this one grew out of.
func (c *Coded) Unwrap() error {
	if c == nil {
		return nil
	}
	return c.cause
}

// Is reports whether target describes the same failure as c.
//
// Two coded failures are the same failure only when their whole codes match.
// A target that is not a coded failure is left to the error chain: returning
// false here makes errors.Is walk on into Unwrap.
func (c *Coded) Is(target error) bool {
	if c == nil {
		return false
	}
	other, ok := target.(*Coded)
	if !ok {
		return false
	}
	return c.Code == other.Code
}

// The failures callers compare against with errors.Is.
var (
	StationNotFound = &Coded{Code: CodeStationNotFound}
	StationOffline  = &Coded{Code: CodeStationOffline}

	IndicatorUnknown = &Coded{Code: CodeIndicatorUnknown}
	LimitMissing     = &Coded{Code: CodeLimitMissing}
	LimitExceeded    = &Coded{Code: CodeLimitExceeded}

	ReadingInvalid   = &Coded{Code: CodeReadingInvalid}
	ReadingDuplicate = &Coded{Code: CodeReadingDuplicate}
	ReadingNotFound  = &Coded{Code: CodeReadingNotFound}

	PermitNotFound = &Coded{Code: CodePermitNotFound}
	PermitExpired  = &Coded{Code: CodePermitExpired}
	PermitOverload = &Coded{Code: CodePermitOverload}

	TaskNotFound = &Coded{Code: CodeTaskNotFound}
	TaskClosed   = &Coded{Code: CodeTaskClosed}

	ActivityNotFound = &Coded{Code: CodeActivityNotFound}
	ActivityFull     = &Coded{Code: CodeActivityFull}
	ActivityClosed   = &Coded{Code: CodeActivityClosed}

	NameTooLong = &Coded{Code: CodeNameTooLong}

	BadRequest = &Coded{Code: CodeBadRequest}
	Deadline   = &Coded{Code: CodeDeadline}
	Busy       = &Coded{Code: CodeBusy}
)

// CodeOf returns the code of the outermost coded failure in the chain of err,
// or an empty code when there is none.
//
// It is safe against a nil *Coded that somebody put into an error interface:
// such a value carries no code, so the answer is the empty code rather than a
// panic.
func CodeOf(err error) Code {
	var coded *Coded
	if errors.As(err, &coded) && coded != nil {
		return coded.Code
	}
	return ""
}

// DetailOf returns the detail of the outermost coded failure in the chain.
func DetailOf(err error) string {
	var coded *Coded
	if errors.As(err, &coded) && coded != nil {
		return coded.Detail
	}
	return ""
}

// Retryable reports whether err is worth another attempt.
//
// Only a busy service is worth retrying; every other failure keeps failing the
// same way, and a reached deadline belongs to the caller to decide about.
func Retryable(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, Busy)
}

// NotFound reports whether err says that something does not exist.
func NotFound(err error) bool {
	if err == nil {
		return false
	}
	for _, missing := range []*Coded{
		StationNotFound, ReadingNotFound, PermitNotFound, TaskNotFound, ActivityNotFound,
	} {
		if errors.Is(err, missing) {
			return true
		}
	}
	return false
}
