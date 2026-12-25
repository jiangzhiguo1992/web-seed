package apperr

import "testing"

func TestErrorCarriesCode(t *testing.T) {
	err := &Error{Code: "plug.errors.base.errors.CommonBadRequest"}
	if err.Error() != err.Code || err.ErrorCode() != err.Code {
		t.Fatalf("Error()=%q ErrorCode()=%q, want %q", err.Error(), err.ErrorCode(), err.Code)
	}
}
