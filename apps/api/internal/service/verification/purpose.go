package verification

import (
	"github.com/yourorg/web-seed/apps/api/pkg/apperr"
	"github.com/yourorg/web-seed/apps/api/pkg/errcode"
	"github.com/yourorg/web-seed/apps/api/pkg/model"
)

// ErrVerificationTargetInvalid 表示认证绑定状态不允许当前验证用途。
var ErrVerificationTargetInvalid = &apperr.Error{Code: errcode.AuthVerificationTargetInvalid}

// BindingStatusAllowed 实现 view.flows.auth.rules.verification_purpose_status：
// verified 允许全部用途；unverified 仅允许 register/bind_phone/bind_email；
// disabled 及其他未知状态一律拒绝。
//
// 对应 biz.services.verification.services.Send.steps.resolveAuthId 与
// biz.services.verification.services.Verify.steps.resolveAuthId。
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
