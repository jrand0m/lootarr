package tv

import "testing"

func TestFieldErrorNamesTheFieldAndTheProblem(t *testing.T) {
	err := FieldError{Field: "monitor", Msg: "must be one of all, none"}
	if got := err.Error(); got != "monitor: must be one of all, none" {
		t.Fatalf("%q", got)
	}
}
