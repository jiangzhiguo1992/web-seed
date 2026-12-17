# ADR 0062：外部协议 wire 字段校验与华为云短信接入 verification

- 状态：已采纳（2026-12-17 已实施）
- 日期：2026-12-17
- 关联：`contracts/_meta/cap.protocols.external.yaml`、`contracts/capabilities/protocols/external/huawei_sms.yaml`、`contracts/capabilities/services/verification.yaml`、`scripts/cmd/internal/check/{external_protocol.go,services.go,external_protocol_test.go,services_chain_test.go}`

## 背景

外部协议契约加入后，第一版 checker 只校验文件 id、operation id 唯一与已声明索引；operation 的 wire 字段只依赖 `_meta` 的静态 shape，没有验证鉴权凭据/endpoint 占位符、wire name 从 camelCase 归一成 service step 字段时的冲突，也没有把 service step 的 input/output 与外部 operation 的 request/response 字段建立关系。华为云短信协议存在 `templateId` / `templateParas` 这样的 camelCase wire name，若不在契约层明确映射规则，service 实现可能与协议漂移。

## 决策

1. `cap.protocols.external` 增加语义校验：
   - `auth.credentials` 的 `secret` 默认 true，secret 凭据必须声明 `env`，env 在同一文件内唯一；
   - `transport.endpoint` 中的 `{placeholder}` 必须在 `auth.credentials` 声明（如 `{region}`）；
   - `request.fields` / `response.fields` 的 wire name 按 `contractspec.SnakeCase` 归一后在同一列表内必须唯一；归一后必须是合法 service step 字段名；
   - operation 元数据记录 request/response 字段的 wire name、snake_case 名、类型、required（默认 true），建立 `externalProtocolOps` 索引供 service 校验使用。
2. 新规则 `external-protocol-ref` 约束 service step：
   - `kind: protocol` 的 `protocol` 必须指向已声明的 `cap.protocols.external.<file>.operations.<id>`（未知引用仍走 `service-ref`）；
   - step `input` id 不得出现未声明字段，必须覆盖 operation request 中全部 required 字段；
   - step `output` id 必须来自 operation response.fields 的 snake_case 名，且 type 必须与 response 字段 type 完全一致（允许 output 标注 nullable）。
3. 将华为云短信协议接入 `cap.services.verification.services.send`：
   - `build_verification`（logic）统一构造验证返回对象，承接原 `send` 的返回职责；
   - `route_send` 按 `auth_type == 'phone'` 分支；
   - 手机号：`prepare_sms` 生成 `from/to/template_id/template_paras`，`send_sms`（`kind: protocol`，引用 `cap.protocols.external.huawei_sms.operations.send_sms`）输出 `code/description/result`，`interpret_sms_result` 计算 `delivered`，`sms_send_result` 失败跳 `status_failed`；
   - 非手机号（邮件等）：`send_email` + `send_email_result`，保持原逻辑语义；
   - 服务返回 `verification` 改由 `build_verification.output.verification` 提供，两条通道共享。
4. `_meta/cap.protocols.external.yaml` 的 `rules` 增补 `external-protocol` 文案与 `external-protocol-ref`；测试新增 `external_protocol_test.go` 的 wire/auth/step 负例与 `services_chain_test.go` 的未知 operation 覆盖。

## 否决方案

- **只靠实现约定映射 wire name**：`templateId` 与 `template_id` 的对应容易漂移，且 step 漏字段无法在契约检查阶段发现。
- **把 `send` 逻辑步骤直接替换为 protocol 步骤**：会丢失邮件通道；拆为 `route_send` + 两个通道 + 共享 `build_verification` 才保持发送行为完整。
- **允许 protocol step 输出任意翻译结果**：会把协议响应与业务判定混在一个步骤；先输出原始 response 字段，再用 `interpret_sms_result` 翻译为 `delivered`，保持边界清晰。

## 影响

- `cap.services.verification.send` 新增 8 个步骤；`used_by` 由 gen-graph 重新生成，枚举 `auth_type`/`verification_purpose` 的引用集合同步。
- 新增规则 `external-protocol-ref`，需 `gen_rule_ids` / `gen_rule_tests`。
- 未使用 `kind: protocol` 的其他 service 不受影响。
