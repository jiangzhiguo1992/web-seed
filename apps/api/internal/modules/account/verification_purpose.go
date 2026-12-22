package account

import (
	"github.com/yourorg/web-seed/apps/api/internal/generated"
	"github.com/yourorg/web-seed/apps/api/internal/generated/model"
)

// ErrVerificationTargetInvalid 表示认证绑定状态不允许当前验证用途。
var ErrVerificationTargetInvalid = &Error{Code: generated.AuthVerificationTargetInvalid}

// BindingStatusAllowed 实现 feature.flows.auth.rules.verification_purpose_status：
// verified 允许全部用途；unverified 仅允许 register/bind_phone/bind_email；
// disabled 及其他未知状态一律拒绝。
//
// 对应 cap.services.verification.services.Send.steps.resolve_auth_id 与
// cap.services.verification.services.Verify.steps.resolve_auth_id。
func BindingStatusAllowed(purpose model.VerificationPurpose, status model.AuthContactStatus) bool {
	if status == model.AuthContactStatusVerified {
		return true
	}
	if status != model.AuthContactStatusUnverified {
		return false
	}
	switch purpose {
	case model.VerificationPurposeRegister,
		model.VerificationPurposeBindPhone,
		model.VerificationPurposeBindEmail:
		return true
	default:
		return false
	}
}

// CheckBindingStatus 把 BindingStatusAllowed 的结果映射为平台错误；
// 供 resolve_auth_id 在发送/校验验证码前调用。
func CheckBindingStatus(purpose model.VerificationPurpose, status model.AuthContactStatus) error {
	if !BindingStatusAllowed(purpose, status) {
		return ErrVerificationTargetInvalid
	}
	return nil
}
