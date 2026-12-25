package verification

import (
	"errors"
	"testing"

	"github.com/yourorg/web-seed/apps/api/pkg/apperr"
	"github.com/yourorg/web-seed/apps/api/pkg/model"
)

func TestBindingStatusAllowedMatrix(t *testing.T) {
	purposes := []model.VerificationPurpose{
		model.VerificationPurposeRegister,
		model.VerificationPurposeLogin,
		model.VerificationPurposeResetPassword,
		model.VerificationPurposeBindPhone,
		model.VerificationPurposeBindEmail,
		model.VerificationPurposeUnbindPhone,
		model.VerificationPurposeUnbindEmail,
	}
	unverifiedAllowed := map[model.VerificationPurpose]bool{
		model.VerificationPurposeRegister:  true,
		model.VerificationPurposeBindPhone: true,
		model.VerificationPurposeBindEmail: true,
	}
	statuses := []model.AuthContactStatus{
		model.AuthContactStatusVerified,
		model.AuthContactStatusUnverified,
		model.AuthContactStatusDisabled,
	}
	for _, purpose := range purposes {
		for _, status := range statuses {
			want := status == model.AuthContactStatusVerified ||
				(status == model.AuthContactStatusUnverified && unverifiedAllowed[purpose])
			if got := BindingStatusAllowed(purpose, status); got != want {
				t.Errorf("BindingStatusAllowed(%v, %v) = %v, want %v", purpose, status, got, want)
			}
		}
	}
}

func TestBindingStatusRejectsUnknownStatus(t *testing.T) {
	if BindingStatusAllowed(model.VerificationPurposeRegister, model.AuthContactStatus(99)) {
		t.Fatal("unknown binding status must be rejected")
	}
}

func TestCheckBindingStatusMapsTargetInvalid(t *testing.T) {
	if err := CheckBindingStatus(model.VerificationPurposeRegister, model.AuthContactStatusUnverified); err != nil {
		t.Fatalf("register + unverified must pass: %v", err)
	}
	err := CheckBindingStatus(model.VerificationPurposeLogin, model.AuthContactStatusUnverified)
	if !errors.Is(err, ErrVerificationTargetInvalid) {
		t.Fatalf("err = %v, want ErrVerificationTargetInvalid", err)
	}
	var domainErr *apperr.Error
	if !errors.As(err, &domainErr) || domainErr.Code != ErrVerificationTargetInvalid.Code {
		t.Fatalf("err = %v, want plug error code %s", err, ErrVerificationTargetInvalid.Code)
	}
}
