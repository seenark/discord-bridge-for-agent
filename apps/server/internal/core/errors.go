package core

import (
	"errors"
	"fmt"
)

// Error kinds. Callers match with errors.Is; the HTTP layer maps them to
// status codes (see httpapi.respondError) and MCP tools map them to tool errors.
var (
	ErrNotImplemented     = errors.New("not implemented")
	ErrNotFound           = errors.New("not found")
	ErrInvalid            = errors.New("invalid request")
	ErrConflict           = errors.New("conflicts with current state")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrForbidden          = errors.New("forbidden")
	ErrRateLimited        = errors.New("too many requests")
	ErrLeaseInvalid       = errors.New("lease_id is not the job's current live lease")
	ErrDiscordUnavailable = errors.New("discord is not available")
)

// userError carries a message safe to show the owner or agent, with a kind.
type userError struct {
	kind error
	msg  string
}

func (e *userError) Error() string { return e.msg }
func (e *userError) Unwrap() error { return e.kind }

func newUserError(kind error, format string, a ...any) error {
	return &userError{kind: kind, msg: fmt.Sprintf(format, a...)}
}

func Invalid(format string, a ...any) error  { return newUserError(ErrInvalid, format, a...) }
func NotFound(format string, a ...any) error { return newUserError(ErrNotFound, format, a...) }
func Conflict(format string, a ...any) error { return newUserError(ErrConflict, format, a...) }
func LeaseInvalid(format string, a ...any) error {
	return newUserError(ErrLeaseInvalid, format, a...)
}

// PublicMessage is the text to show a caller for err. Unclassified errors are
// hidden behind a generic message; log them instead.
func PublicMessage(err error) string {
	var ue *userError
	if errors.As(err, &ue) {
		return ue.msg
	}
	for _, kind := range []error{ErrNotImplemented, ErrNotFound, ErrInvalid, ErrConflict,
		ErrUnauthorized, ErrForbidden, ErrRateLimited, ErrLeaseInvalid, ErrDiscordUnavailable} {
		if errors.Is(err, kind) {
			return kind.Error()
		}
	}
	return "internal error"
}
