package admin

// 本文件是 plug.registry 的装配落点：按注册表的 client/module 声明选择真实模块。
// 当前 admin 只接通 service/account 的账号最小纵切；auth/token/verification、dictionary/unit、
// attachment、audit 的域边界已按契约域拆分在 internal/service/<domain> 与 internal/data/<domain>，
// 未完成实现前不得伪造成功路由。接入模块时保持显式构造，不使用 init() 自注册。
