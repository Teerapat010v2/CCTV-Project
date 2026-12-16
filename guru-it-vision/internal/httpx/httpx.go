// Package httpx holds the error type every package uses to say "answer with this HTTP status".
package httpx

import "errors"

// Error is returned (not panicked) by code that wants the HTTP layer to reply with Status and {"error": Msg}.
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

// Fail builds an *Error.
func Fail(status int, msg string) *Error { return &Error{Status: status, Msg: msg} }

// StatusOf returns the HTTP status carried by err, or 500.
func StatusOf(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Status
	}
	return 500
}
