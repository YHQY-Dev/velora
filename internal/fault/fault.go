// Package fault classifies format-specific sentinel errors without wrapping I/O.
package fault

import "errors"

var Corrupt = errors.New("velora: corrupt stream")
var Unsupported = errors.New("velora: unsupported feature")

type detail struct {
	text string
	kind error
}

func (e *detail) Error() string { return e.text }
func (e *detail) Unwrap() error { return e.kind }
func Invalid(text string) error { return &detail{text, Corrupt} }
func Feature(text string) error { return &detail{text, Unsupported} }
