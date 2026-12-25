// lifecycle_account.go：biz.lifecycles.account 的状态迁移与门禁实现落点；当前账号模块只接通读取/删除/通知最小纵切。
//
// 本文件当前是契约实现落点占位，尚未接入业务逻辑；实现时按对应契约的
// services/lifecycles/queries/rules 补齐，并增加覆盖成功、失败与边界条件的测试。
package identity
