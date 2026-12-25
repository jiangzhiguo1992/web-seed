// Package apperr 是业务包共用的契约错误载体：只携带 plug.errors.* 错误码，
// 不依赖 HTTP、数据库或具体业务域，供 service / verification 等包共享。
package apperr

// Error 携带 plug.errors.* 错误码。
type Error struct {
	Code string
}

func (e *Error) Error() string     { return e.Code }
func (e *Error) ErrorCode() string { return e.Code }
