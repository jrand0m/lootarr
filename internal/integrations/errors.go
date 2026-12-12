// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package integrations

import (
	"errors"
	"fmt"
)

// Errors the API maps to statuses.
var (
	ErrNotFound    = errors.New("no such integration")
	ErrExists      = errors.New("an integration with this key already exists in this section")
	ErrManaged     = errors.New("this integration is defined in the config file; change it there")
	ErrNotEditable = errors.New("this section is read-only in the web UI; change it in the config file")
)

// FieldError is one refused setting.
type FieldError struct {
	Field string `json:"field"`
	Msg   string `json:"message"`
}

// InvalidError carries refused settings or a failed connection test.
type InvalidError struct {
	Fields []FieldError
	Test   *TestResult
}

func (e *InvalidError) Error() string {
	if e.Test != nil {
		return "the connection test failed: " + e.Test.Message
	}
	return e.Fields[0].Field + ": " + e.Fields[0].Msg
}

func invalid(field, msg string) *InvalidError {
	return &InvalidError{Fields: []FieldError{{Field: field, Msg: msg}}}
}

// InUseError refuses to delete a download client that still has downloads.
type InUseError struct{ Downloads int }

func (e *InUseError) Error() string {
	return fmt.Sprintf("this client still has %d live downloads. Disable it instead, or wait until its downloads finish", e.Downloads)
}
