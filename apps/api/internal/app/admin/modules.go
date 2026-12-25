package admin

// 本文件是 plug.registry 的装配落点：按注册表的 client/module 声明选择真实模块。
// 当前 admin 只接通 identity 的账号最小纵切；catalog / attachment / audit 的域边界已落在
// internal/<feature>，但未完成实现前不得伪造成功路由。接入模块时保持显式构造，不使用 init() 自注册。
