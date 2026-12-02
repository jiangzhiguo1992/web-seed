# 规则 → 测试映射

> 自动生成；运行 `make gen-rule-tests`。`asserted` 是测试里对 rule ID 的字面断言次数；`dynamic` 是表驱动测试文件中的动态断言引用（每文件计 1）；`scenario` 是 scenario 步骤引用次数；`verified` 是 `verified_by` 条目数；四者都为 0 表示没有可追溯覆盖；零覆盖门禁只统计 policy/invariant，constraint 由结构检查与 scenario 覆盖。

| type | kind | rule | implemented_by | asserted | dynamic | scenario | verified |
|---|---|---|---|---|---|---|---|
| meta.styles |  | style-registry | style-registry | 1 | 0 | 0 | 0 |
| meta.styles |  | style-primitives | style-primitives | 1 | 0 | 0 | 0 |
| meta.styles |  | style-semantics | style-semantics, style-theme | 4 | 0 | 0 | 0 |
| meta.styles |  | style-brand | style-brand | 1 | 0 | 0 | 0 |
| meta.styles |  | style-vocabularies | style-vocabularies | 4 | 0 | 0 | 0 |
| meta.styles |  | style-ref | style-ref | 5 | 0 | 0 | 0 |
| meta.styles |  | style-theme | style-theme | 3 | 0 | 0 | 0 |
| meta.styles |  | style-recipe | style-recipe | 4 | 0 | 0 | 0 |
| meta.styles |  | style-variant | style-variant | 3 | 0 | 0 | 0 |
| meta.styles |  | style-part | style-part | 1 | 0 | 0 | 0 |
| meta.styles |  | style-coverage | style-coverage | 3 | 0 | 0 | 0 |
| meta.styles |  | style-role-usage | style-role-usage | 2 | 0 | 0 | 0 |
| meta.styles |  | style-contrast | style-contrast | 2 | 0 | 0 | 0 |
| meta.styles |  | style-a11y | style-a11y | 1 | 0 | 0 | 0 |
| cap.events |  | event-structure | event-structure | 1 | 1 | 0 | 0 |
| cap.events |  | event-file-shape | event-file-shape | 2 | 1 | 0 | 0 |
| cap.events |  | async-service | async-service | 3 | 1 | 0 | 0 |
| cap.events |  | async-structure | async-structure | 1 | 1 | 0 | 0 |
| cap.events |  | event-cron-schedule | event-cron-schedule | 1 | 1 | 0 | 0 |
| cap.lifecycles |  | lifecycle-structure | lifecycle-structure | 1 | 1 | 0 | 0 |
| cap.lifecycles |  | lifecycle-exhaustive | lifecycle-exhaustive | 2 | 1 | 0 | 0 |
| cap.lifecycles |  | lifecycle-subject | lifecycle-subject | 2 | 1 | 0 | 0 |
| cap.lifecycles |  | lifecycle-dimension | lifecycle-dimension | 1 | 1 | 0 | 0 |
| cap.lifecycles |  | lifecycle-enum-coverage | lifecycle-enum-coverage | 1 | 1 | 0 | 0 |
| cap.lifecycles |  | lifecycle-requires | lifecycle-requires | 4 | 1 | 0 | 0 |
| cap.lifecycles |  | lifecycle-anchors | lifecycle-anchors | 4 | 1 | 0 | 0 |
| cap.protocols.http |  | http-file | http-file | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-status | http-status | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-shape | http-shape | 3 | 1 | 0 | 0 |
| cap.protocols.http |  | http-body-types | http-body-types | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-version | http-version | 2 | 1 | 0 | 0 |
| cap.protocols.http |  | http-app-included | http-app-included | 1 | 0 | 0 | 0 |
| cap.protocols.http |  | http-mount | http-mount | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-path-params | http-path-params | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-operation | http-operation | 2 | 1 | 0 | 0 |
| cap.protocols.http |  | http-default-errors | http-default-errors | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-audience | http-audience | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-consumer | http-consumer | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-components | http-components | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-shared | http-shared | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-security | http-security | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-headers | http-headers | 2 | 1 | 0 | 0 |
| cap.protocols.http |  | http-retry-after | http-retry-after | 1 | 1 | 0 | 0 |
| cap.protocols.http |  | http-service-type | http-service-type | 7 | 1 | 0 | 0 |
| cap.protocols.http |  | http-service-params | http-service-params | 6 | 1 | 0 | 0 |
| cap.protocols.http |  | http-service-return | http-service-return | 2 | 1 | 0 | 0 |
| cap.protocols.http |  | http-errors | http-errors | 2 | 1 | 0 | 0 |
| cap.services |  | service-used-by | service-used-by | 1 | 1 | 0 | 0 |
| cap.services |  | service-id | service-id | 1 | 1 | 0 | 0 |
| cap.services |  | service-signature | service-signature | 2 | 1 | 0 | 0 |
| cap.services |  | service-unique | service-unique | 1 | 1 | 0 | 0 |
| cap.services |  | service-schema | service-schema | 1 | 1 | 0 | 0 |
| cap.services |  | service-ref | service-ref | 3 | 1 | 0 | 0 |
| cap.services |  | service-owner-write | service-owner-write | 1 | 1 | 0 | 0 |
| cap.services |  | service-errors | service-errors | 3 | 0 | 0 | 0 |
| cap.services |  | service-visibility | service-visibility | 1 | 1 | 0 | 0 |
| cap.services |  | service-page-schema | service-page-schema | 1 | 0 | 0 | 0 |
| cap.services |  | service-step-fields | service-step-fields | 0 | 1 | 0 | 0 |
| cap.services |  | service-step-target | service-step-target | 0 | 1 | 0 | 0 |
| cap.services |  | service-state-gate | service-state-gate | 1 | 0 | 0 | 0 |
| cap.services |  | service-step-shape | service-step-shape | 0 | 1 | 0 | 0 |
| cap.services |  | service-when-shape | service-when-shape | 3 | 0 | 0 | 0 |
| cap.services |  | service-when-refs | service-when-refs | 3 | 0 | 0 | 0 |
| cap.services |  | service-when-types | service-when-types | 4 | 1 | 0 | 0 |
| cap.services |  | service-goto | service-goto | 3 | 0 | 0 | 0 |
| cap.services |  | service-cycle | service-cycle | 3 | 1 | 0 | 0 |
| cap.services |  | service-input-format | service-input-format | 2 | 0 | 0 | 0 |
| cap.services |  | service-input-ref | service-input-ref | 4 | 1 | 0 | 0 |
| cap.services |  | service-input-order | service-input-order | 2 | 1 | 0 | 0 |
| cap.services |  | service-input-type | service-input-type | 0 | 1 | 0 | 0 |
| cap.services |  | service-param-type | service-param-type | 1 | 0 | 0 | 0 |
| cap.services |  | service-input-nullable | service-input-nullable | 0 | 1 | 0 | 0 |
| cap.services |  | service-input-name | service-input-name | 0 | 1 | 0 | 0 |
| cap.services |  | service-input-required | service-input-required | 0 | 1 | 0 | 0 |
| cap.services |  | service-param-default | service-param-default | 0 | 1 | 0 | 0 |
| cap.services |  | service-output | service-output, service-output-type, service-output-nullable | 1 | 0 | 0 | 0 |
| cap.services |  | service-output-value | service-output-value | 1 | 0 | 0 | 0 |
| cap.services |  | service-chain | service-chain | 4 | 0 | 0 | 0 |
| cap.services |  | service-merge | service-merge | 12 | 0 | 0 | 0 |
| cap.services |  | service-transaction | service-transaction | 3 | 0 | 0 | 0 |
| data.entities |  | entity-base-file | entity-base-file | 1 | 1 | 0 | 0 |
| data.entities |  | entity-base-shape | entity-base-shape | 1 | 0 | 0 | 0 |
| data.entities |  | entity-base-only | entity-base-only | 0 | 1 | 0 | 0 |
| data.entities |  | entity-no-base-fields | entity-no-base-fields | 1 | 1 | 0 | 0 |
| data.entities |  | entity-base-field-first | entity-base-field-first | 1 | 0 | 0 | 0 |
| data.entities |  | entity-table-shape | entity-table-shape | 1 | 1 | 0 | 0 |
| data.entities |  | entity-table-covered | entity-table-covered | 0 | 1 | 0 | 0 |
| data.entities |  | entity-name | entity-name | 1 | 0 | 0 | 0 |
| data.entities |  | entity-field-name | entity-field-name | 1 | 0 | 0 | 0 |
| data.entities |  | entity-name-unique | entity-name-unique | 0 | 1 | 0 | 0 |
| data.entities |  | entity-owner-module | entity-owner-module | 1 | 1 | 0 | 0 |
| data.entities |  | entity-key-order | entity-key-order | 0 | 1 | 0 | 0 |
| data.entities |  | entity-model-order | entity-model-order | 0 | 1 | 0 | 0 |
| data.entities |  | entity-id | entity-id | 1 | 1 | 0 | 0 |
| data.entities |  | entity-field-variant | entity-field-variant | 2 | 0 | 0 | 0 |
| data.entities |  | entity-field-source | entity-field-source | 1 | 0 | 0 | 0 |
| data.entities |  | entity-field-type | entity-field-type | 2 | 0 | 0 | 0 |
| data.entities |  | entity-field-column | entity-field-column | 1 | 1 | 0 | 0 |
| data.entities |  | entity-field-sensitive | entity-field-sensitive | 1 | 0 | 0 | 0 |
| data.entities |  | entity-field-json-name | entity-field-json-name | 1 | 0 | 0 | 0 |
| data.entities |  | entity-relation-type | entity-relation-type | 1 | 1 | 0 | 0 |
| data.entities |  | entity-relation-target | entity-relation-target | 1 | 1 | 0 | 0 |
| data.entities |  | entity-relation-via | entity-relation-via | 1 | 0 | 0 | 0 |
| data.entities |  | entity-relation-cardinality | entity-relation-cardinality | 1 | 1 | 0 | 0 |
| data.entities |  | entity-validation | entity-validation | 1 | 0 | 0 | 0 |
| data.entities |  | entity-validation-ref | entity-validation-ref | 2 | 0 | 0 | 0 |
| data.entities |  | entity-validation-used-by | entity-validation-used-by | 1 | 0 | 0 | 0 |
| data.entities |  | entity-used-by | entity-used-by | 1 | 0 | 0 | 0 |
| data.entities |  | entity-included-by | entity-included-by | 1 | 1 | 0 | 0 |
| data.entities |  | entity-relation-arity | entity-relation-arity | 1 | 0 | 0 | 0 |
| data.entities |  | entity-do-not-specific | entity-do-not-specific | 1 | 1 | 0 | 0 |
| data.enums |  | enum-key-order | enum-key-order | 1 | 0 | 0 | 0 |
| data.enums |  | enum-id | enum-id | 0 | 1 | 0 | 0 |
| data.enums |  | enum-values-unique | enum-values-unique | 0 | 1 | 0 | 0 |
| data.enums |  | enum-code-unique | enum-code-unique | 1 | 0 | 0 | 0 |
| data.enums |  | enum-type-unique | enum-type-unique | 1 | 0 | 0 | 0 |
| data.enums |  | enum-used-by | enum-used-by | 3 | 0 | 0 | 0 |
| data.enums |  | enum-owner-module | enum-owner-module | 1 | 0 | 0 | 0 |
| data.enums |  | enum-do-not-specific | enum-do-not-specific | 3 | 0 | 0 | 0 |
| data.queries |  | query-key-order | query-key-order | 0 | 1 | 0 | 0 |
| data.queries |  | query-name-unique | query-name-unique | 1 | 1 | 0 | 0 |
| data.queries |  | query-shape | query-shape | 1 | 0 | 0 | 0 |
| data.queries |  | query-table-shape | query-table-shape | 1 | 0 | 0 | 0 |
| data.queries |  | query-params | query-params | 1 | 1 | 0 | 0 |
| data.queries |  | query-param-column | query-param-column | 1 | 0 | 0 | 0 |
| data.queries |  | query-pagination | query-pagination | 1 | 1 | 0 | 0 |
| data.queries |  | query-returns | query-returns | 1 | 0 | 0 | 0 |
| data.queries |  | query-return-columns | query-return-columns | 1 | 1 | 0 | 0 |
| data.queries |  | query-sensitive-columns | query-sensitive-columns | 5 | 0 | 0 | 0 |
| data.queries |  | query-errors | query-errors | 1 | 1 | 0 | 0 |
| data.queries |  | query-index-ref | query-index-ref | 1 | 0 | 0 | 0 |
| data.queries |  | query-index-used-by | query-index-used-by | 1 | 1 | 0 | 0 |
| data.queries |  | query-cache-ref | query-cache-ref | 1 | 0 | 0 | 0 |
| data.queries |  | query-cache-keys | query-cache-keys | 2 | 0 | 0 | 0 |
| data.queries |  | query-cache-write | query-cache-write | 1 | 0 | 0 | 0 |
| data.queries |  | query-archive-ref | query-archive-ref | 1 | 1 | 0 | 0 |
| data.queries |  | query-archive-used-by | query-archive-used-by | 1 | 1 | 0 | 0 |
| data.queries |  | query-used-by | query-used-by | 1 | 1 | 0 | 0 |
| data.queries |  | query-do-not-specific | query-do-not-specific | 1 | 1 | 0 | 0 |
| data.storage |  | storage-registry | storage-registry | 2 | 0 | 0 | 0 |
| data.storage |  | storage-entry-fields | storage-entry-fields | 1 | 1 | 0 | 0 |
| data.storage |  | storage-cache-fields | storage-cache-fields | 1 | 0 | 0 | 0 |
| data.storage |  | storage-archive-fields | storage-archive-fields | 1 | 1 | 0 | 0 |
| data.storage |  | storage-cache-prefix | storage-cache-prefix | 2 | 1 | 0 | 0 |
| data.storage |  | storage-entry-description | storage-entry-description | 1 | 0 | 0 | 0 |
| data.storage |  | storage-cache-key | storage-cache-key | 1 | 0 | 0 | 0 |
| data.storage |  | storage-cache-used-by | storage-cache-used-by | 1 | 1 | 0 | 0 |
| data.storage |  | storage-engine | storage-engine | 1 | 0 | 0 | 0 |
| data.storage |  | storage-retention | storage-retention | 1 | 0 | 0 | 0 |
| data.storage |  | storage-duration | storage-duration | 1 | 0 | 0 | 0 |
| data.storage |  | storage-ttl-bound | storage-ttl-bound | 1 | 1 | 0 | 0 |
| data.storage |  | storage-archive-source | storage-archive-source | 1 | 0 | 0 | 0 |
| data.storage |  | storage-archive-ref | storage-archive-ref | 1 | 0 | 0 | 0 |
| data.tables |  | table-key-order | table-key-order | 0 | 1 | 0 | 0 |
| data.tables |  | base-file | base-file | 2 | 0 | 0 | 0 |
| data.tables |  | base-columns | base-columns | 1 | 0 | 0 | 0 |
| data.tables |  | base-only | base-only | 2 | 0 | 0 | 0 |
| data.tables |  | extends-ref | extends-ref | 1 | 0 | 0 | 0 |
| data.tables |  | extends-conflict | extends-conflict | 3 | 0 | 0 | 0 |
| data.tables |  | no-base-columns | no-base-columns | 3 | 0 | 0 | 0 |
| data.tables |  | column-type | column-type | 1 | 0 | 0 | 0 |
| data.tables |  | family-params | family-params | 3 | 1 | 0 | 0 |
| data.tables |  | family-length | family-length | 0 | 1 | 0 | 0 |
| data.tables |  | family-range | family-range | 1 | 1 | 0 | 0 |
| data.tables |  | family-decimal | family-decimal | 1 | 1 | 0 | 0 |
| data.tables |  | column-type-supported | column-type-supported | 3 | 1 | 0 | 0 |
| data.tables |  | index-live-only | index-live-only | 1 | 0 | 0 | 0 |
| data.tables |  | constraint-fields | constraint-fields | 1 | 0 | 0 | 0 |
| data.tables |  | constraint-ref | constraint-ref | 2 | 0 | 0 | 0 |
| data.tables |  | constraint-used-by | constraint-used-by | 1 | 0 | 0 | 0 |
| data.tables |  | enum-code-literal | enum-code-literal | 1 | 1 | 0 | 0 |
| data.tables |  | table-queries-generated | table-queries-generated | 1 | 1 | 0 | 0 |
| data.tables |  | table-entities | table-entities | 1 | 0 | 0 | 0 |
| data.tables |  | table-referenced-by | table-referenced-by | 2 | 1 | 0 | 0 |
| data.tables |  | owner-write | owner-write | 1 | 0 | 0 | 0 |
| data.tables |  | physical-name-unique | physical-name-unique | 1 | 1 | 0 | 0 |
| data.tables |  | index-definition | index-definition | 1 | 0 | 0 | 0 |
| data.tables |  | index-used-by-ref | index-used-by-ref | 1 | 1 | 0 | 0 |
| data.tables |  | index-name-unique | index-name-unique | 1 | 0 | 0 | 0 |
| data.tables |  | redundant-group | redundant-group | 1 | 0 | 0 | 0 |
| data.tables |  | redundant-ref | redundant-ref | 3 | 0 | 0 | 0 |
| data.tables |  | reference-target | reference-target | 2 | 0 | 0 | 0 |
| data.tables |  | reference-on-delete | reference-on-delete | 1 | 0 | 0 | 0 |
| data.tables |  | reference-join | reference-join | 1 | 0 | 0 | 0 |
| data.tables |  | default-type | default-type | 2 | 0 | 0 | 0 |
| data.tables |  | default-vs-default-sql | default-vs-default-sql | 1 | 0 | 0 | 0 |
| data.tables |  | physical-primary-key | physical-primary-key | 1 | 0 | 0 | 0 |
| data.tables |  | do-not-specific | do-not-specific | 1 | 0 | 0 | 0 |
| feature.flows |  | flow-structure | flow-structure | 1 | 0 | 0 | 0 |
| feature.flows |  | flow-operation-steps | flow-operation-steps | 3 | 0 | 0 | 0 |
| feature.flows |  | flow-step-io | flow-step-io | 3 | 0 | 0 | 0 |
| feature.flows |  | flow-operation-io | flow-operation-io | 1 | 0 | 0 | 0 |
| feature.flows |  | flow-operation-rules | flow-operation-rules | 2 | 0 | 0 | 0 |
| feature.flows |  | flow-operation-rule-anchor | flow-operation-rule-anchor | 2 | 0 | 0 | 0 |
| feature.flows |  | flow-operation | flow-operation | 2 | 0 | 0 | 0 |
| feature.flows |  | flow-rule-usage | flow-rule-usage | 3 | 0 | 0 | 0 |
| feature.flows |  | flow-rule-anchor | flow-rule-anchor | 1 | 0 | 0 | 0 |
| feature.flows |  | flow-rule-target | flow-rule-target | 2 | 0 | 0 | 0 |
| feature.flows |  | flow-rule-verified | flow-rule-verified | 3 | 0 | 0 | 0 |
| feature.flows |  | flow-refs | flow-refs | 1 | 1 | 0 | 0 |
| feature.flows |  | flow-rule-structure | flow-rule-structure | 1 | 1 | 0 | 0 |
| feature.flows |  | flow-rule-value | flow-rule-value | 1 | 0 | 0 | 0 |
| feature.flows |  | flow-rule-dsl | flow-rule-dsl | 1 | 1 | 0 | 0 |
| feature.flows |  | policy-decision | policy-decision | 1 | 1 | 0 | 0 |
| feature.flows |  | flow-data-boundary | flow-data-boundary | 1 | 0 | 0 | 0 |
| feature.pages |  | page-structure | page-structure | 0 | 1 | 0 | 0 |
| feature.pages |  | page-presentation | page-presentation | 1 | 1 | 0 | 0 |
| feature.pages |  | page-layout | page-layout | 0 | 1 | 0 | 0 |
| feature.pages |  | page-widget-registry | page-widget-registry | 2 | 1 | 0 | 0 |
| feature.pages |  | page-renderer | page-renderer | 1 | 1 | 0 | 0 |
| feature.pages |  | page-widget-shape | page-widget-shape | 0 | 1 | 0 | 0 |
| feature.pages |  | page-widget-props | page-widget-props | 1 | 1 | 0 | 0 |
| feature.pages |  | page-widget-style | page-widget-style | 1 | 1 | 0 | 0 |
| feature.pages |  | page-widget-binding | page-widget-binding | 1 | 1 | 0 | 0 |
| feature.pages |  | page-action-flow | page-action-flow | 0 | 1 | 0 | 0 |
| feature.pages |  | page-action-effects | page-action-effects | 1 | 1 | 0 | 0 |
| feature.pages |  | page-params | page-params | 3 | 0 | 0 | 0 |
| feature.pages |  | page-protocol | page-protocol | 1 | 1 | 0 | 0 |
| feature.pages |  | page-limits | page-limits | 0 | 1 | 0 | 0 |
| feature.pages |  | page-refs | page-refs | 2 | 1 | 0 | 0 |
| feature.pages |  | page-action-lifecycle | page-action-lifecycle | 1 | 0 | 0 | 0 |
| feature.pages |  | page-field-refs | page-field-refs | 2 | 0 | 0 | 0 |
| feature.pages |  | page-field-sensitivity | page-field-sensitivity | 1 | 0 | 0 | 0 |
| feature.pages |  | page-commands | page-commands | 3 | 1 | 0 | 0 |
| feature.pages |  | page-tabs | page-tabs | 3 | 1 | 0 | 0 |
| feature.pages |  | page-steps | page-steps | 2 | 1 | 0 | 0 |
| feature.pages |  | page-menu | page-menu, page-widget-shape | 3 | 1 | 0 | 0 |
| feature.routes |  | route-structure | route-structure | 2 | 0 | 0 | 0 |
| feature.routes |  | route-redirect | route-redirect | 1 | 0 | 0 | 0 |
| platform.analytics.events |  | analytics-pii | analytics-pii | 1 | 0 | 0 | 0 |
| platform.analytics.events |  | analytics-types | analytics-types | 2 | 0 | 0 | 0 |
| platform.analytics.events |  | analytics-refs | analytics-refs, analytics-types | 1 | 0 | 0 | 0 |
| platform.architecture.go_arch |  | architecture-refs | architecture-refs | 1 | 0 | 0 | 0 |
| platform.environments |  | environment-shape | environment-shape | 1 | 0 | 0 | 0 |
| platform.errors |  | error-file-placement | error-file-placement | 1 | 0 | 0 | 0 |
| platform.errors |  | error-naming | error-naming | 1 | 0 | 0 | 0 |
| platform.errors |  | error-i18n-derivation | error-i18n-derivation | 1 | 0 | 0 | 0 |
| platform.errors |  | error-i18n-locale | error-i18n-locale | 1 | 0 | 0 | 0 |
| platform.observability.log_fields |  | log-field-refs | log-field-refs | 1 | 0 | 0 | 0 |
| platform.observability.metrics |  | metric-shape | metric-shape | 1 | 0 | 0 | 0 |
| platform.quality |  | quality-refs | quality-refs | 1 | 0 | 0 | 0 |
| platform.security.access |  | access-coverage | access-coverage | 1 | 1 | 0 | 0 |
| platform.security.access |  | access-target | access-target | 1 | 0 | 0 | 0 |
| platform.security.auth_policy |  | auth-policy-jwt | auth-policy-jwt | 1 | 0 | 0 | 0 |
| platform.security.auth_policy |  | auth-policy-audience | auth-policy-audience | 1 | 0 | 0 | 0 |
| platform.security.auth_policy |  | auth-policy-storage | auth-policy-storage | 1 | 0 | 0 | 0 |
| platform.security.auth_policy |  | auth-policy-mfa | auth-policy-mfa | 1 | 0 | 0 | 0 |
| platform.security.auth_policy |  | auth-policy-password | auth-policy-password | 1 | 0 | 0 | 0 |
| platform.security.auth_policy |  | auth-policy-hardening | auth-policy-hardening | 1 | 0 | 0 | 0 |
| platform.security.permissions |  | permission-code-shape | permission-code-shape | 1 | 0 | 0 | 0 |
| platform.security.roles |  | role-inheritance | role-inheritance | 1 | 0 | 0 | 0 |
| platform.security.roles |  | role-permissions | role-permissions | 1 | 0 | 0 | 0 |
| platform.versioning |  | versioning-refs | versioning-refs | 1 | 0 | 0 | 0 |
| scenario.pages |  | page-scenario-structure | page-scenario-structure | 2 | 0 | 0 | 0 |
| scenario.pages |  | page-scenario-refs | page-scenario-refs | 1 | 0 | 0 | 0 |
| scenario.pages |  | page-scenario-protocols | page-scenario-protocols | 1 | 0 | 0 | 0 |
| scenario.pages |  | page-scenario-db | page-scenario-db | 1 | 0 | 0 | 0 |
| scenario.pages |  | page-scenario-dimension | page-scenario-dimension | 1 | 0 | 0 | 0 |
| scenario.protocols.http |  | protocol-scenario-structure | protocol-scenario-structure | 1 | 0 | 0 | 0 |
| scenario.protocols.http |  | protocol-scenario-refs | protocol-scenario-refs | 1 | 0 | 0 | 0 |
| scenario.protocols.http |  | protocol-scenario-db | protocol-scenario-db | 1 | 0 | 0 | 0 |
| scenario.protocols.http |  | protocol-scenario-tables | protocol-scenario-tables | 1 | 0 | 0 | 0 |
| scenario.protocols.http |  | protocol-scenario-dimension | protocol-scenario-dimension | 2 | 0 | 0 | 0 |
| scenario.tables |  | table-scenario-structure | table-scenario-structure | 1 | 0 | 0 | 0 |
| scenario.tables |  | table-scenario-refs | table-scenario-refs | 1 | 0 | 0 | 0 |
| scenario.tables |  | table-scenario-db | table-scenario-db | 1 | 0 | 0 | 0 |
| scenario.tables |  | table-scenario-dimension | table-scenario-dimension | 2 | 0 | 0 | 0 |
| scenario.tables |  | table-scenario-returns | table-scenario-returns | 2 | 0 | 0 | 0 |
| feature.flows | constraint | feature.flows.account.rules.number_format | cap.services.account.services.create | 0 | 0 | 3 | 0 |
| feature.flows | policy | feature.flows.account.rules.number_unique | cap.services.account.services.create | 0 | 0 | 2 | 1 |
| feature.flows | invariant | feature.flows.account.rules.nickname_length | cap.services.account.services.create, cap.services.account.services.update | 0 | 0 | 5 | 1 |
| feature.flows | policy | feature.flows.account.rules.self_only | cap.services.account.services.get, cap.services.account.services.update | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.account.rules.deleted_cannot_modify | cap.services.account.services.delete, cap.services.account.services.update | 0 | 0 | 5 | 1 |
| feature.flows | policy | feature.flows.account.rules.delete_revokes_auth | cap.services.account.services.delete | 0 | 0 | 3 | 1 |
| feature.flows | invariant | feature.flows.account.rules.deleted_status_consistent | cap.services.account.services.delete | 0 | 0 | 3 | 1 |
| feature.flows | policy | feature.flows.account.rules.activate_requires_pending_or_suspended | cap.services.account.services.activate | 0 | 0 | 3 | 1 |
| feature.flows | policy | feature.flows.account.rules.suspend_requires_active | cap.services.account.services.suspend | 0 | 0 | 3 | 1 |
| feature.flows | invariant | feature.flows.account.rules.visible_only | cap.services.account.services.list | 0 | 0 | 0 | 1 |
| feature.flows | constraint | feature.flows.attachment.rules.owner_table_format | cap.services.attachment.services.create_upload | 0 | 0 | 0 | 0 |
| feature.flows | constraint | feature.flows.attachment.rules.purpose_format | cap.services.attachment.services.create_upload | 0 | 0 | 0 | 0 |
| feature.flows | constraint | feature.flows.attachment.rules.size_non_negative | cap.services.attachment.services.create_upload | 0 | 0 | 0 | 0 |
| feature.flows | constraint | feature.flows.attachment.rules.sha256_format | cap.services.attachment.services.create_upload | 0 | 0 | 0 | 0 |
| feature.flows | invariant | feature.flows.attachment.rules.visible_only | cap.services.attachment.services.delete, cap.services.attachment.services.get, cap.services.attachment.services.list | 0 | 0 | 0 | 1 |
| feature.flows | invariant | feature.flows.attachment.rules.complete_requires_uploading | cap.services.attachment.services.complete_upload | 0 | 0 | 0 | 1 |
| feature.flows | invariant | feature.flows.attachment.rules.download_requires_available | cap.services.attachment.services.get_download_url | 0 | 0 | 0 | 1 |
| feature.flows | invariant | feature.flows.attachment.rules.fail_requires_uploading | cap.services.attachment.services.fail_upload | 0 | 0 | 0 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_one_time | cap.services.verification.services.verify | 0 | 0 | 2 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_expiry | cap.services.verification.services.verify | 0 | 0 | 2 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_attempts | cap.services.verification.services.verify | 0 | 0 | 3 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_auth_binding | cap.services.verification.services.send, cap.services.verification.services.verify | 0 | 0 | 2 | 1 |
| feature.flows | policy | feature.flows.auth.rules.auth_login_requires_verified | cap.services.auth.services.login | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.auth_login_rejects_pending_account | cap.services.auth.services.login | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.auth_login_rejects_suspended_account | cap.services.auth.services.login | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.auth_login_rejects_deleted_account | cap.services.auth.services.login | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.auth_binding_rejects_suspended_account | cap.services.auth.services.bind_email, cap.services.auth.services.bind_password, cap.services.auth.services.bind_phone | 0 | 0 | 12 | 1 |
| feature.flows | policy | feature.flows.auth.rules.auth_binding_rejects_deleted_account | cap.services.auth.services.bind_email, cap.services.auth.services.bind_password, cap.services.auth.services.bind_phone | 0 | 0 | 11 | 1 |
| feature.flows | policy | feature.flows.auth.rules.auth_token_requires_active_account | cap.services.token.services.issue, cap.services.token.services.refresh, cap.services.token.services.verify | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.refresh_reuse_detection | cap.services.token.services.refresh | 0 | 0 | 0 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_purpose_status | cap.services.verification.services.send, cap.services.verification.services.verify | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_auth_change | cap.services.verification.services.revoke_by_auth | 0 | 0 | 4 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_resend | cap.services.verification.services.send | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_target_normalization | cap.services.verification.services.send, cap.services.verification.services.verify | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_no_enumeration | cap.services.verification.services.send, cap.services.verification.services.verify | 0 | 0 | 3 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_account_active | cap.services.verification.services.send, cap.services.verification.services.verify | 0 | 0 | 2 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_register_account | cap.services.verification.services.send, cap.services.verification.services.verify | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_success_sets_verified | cap.services.verification.services.verify | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_action_recorded | cap.services.verification.services.verify | 0 | 0 | 4 | 1 |
| feature.flows | policy | feature.flows.auth.rules.verification_action_append_only | cap.services.verification.services.verify | 0 | 0 | 2 | 1 |
| feature.flows | invariant | feature.flows.auth.rules.verification_consumed_consistent | cap.services.verification.services.verify | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.login_lockout | cap.services.auth.services.login, cap.services.auth.services.record_login_failure | 0 | 0 | 1 | 1 |
| feature.flows | policy | feature.flows.auth.rules.password_strength | cap.services.auth.services.bind_password | 0 | 0 | 4 | 1 |
| feature.flows | invariant | feature.flows.auth.rules.logout_revokes_refresh | cap.services.token.services.logout | 0 | 0 | 0 | 1 |
| feature.flows | constraint | feature.flows.dictionary.rules.code_format | cap.services.dictionary.services.create | 0 | 0 | 0 | 0 |
| feature.flows | invariant | feature.flows.dictionary.rules.name_length | cap.services.dictionary.services.create, cap.services.dictionary.services.update | 0 | 0 | 0 | 1 |
| feature.flows | constraint | feature.flows.dictionary.rules.color_format | cap.services.dictionary.services.create, cap.services.dictionary.services.update | 0 | 0 | 0 | 0 |
| feature.flows | invariant | feature.flows.dictionary.rules.visible_only | cap.services.dictionary.services.get, cap.services.dictionary.services.get_by_id, cap.services.dictionary.services.list_children, cap.services.dictionary.services.list_roots | 0 | 0 | 0 | 1 |
| feature.flows | invariant | feature.flows.dictionary.rules.move_acyclic | cap.services.dictionary.services.move | 0 | 0 | 0 | 1 |
| feature.flows | invariant | feature.flows.dictionary.rules.status_transition | cap.services.dictionary.services.set_status | 0 | 0 | 0 | 1 |
| feature.flows | invariant | feature.flows.dictionary.rules.delete_has_children | cap.services.dictionary.services.delete | 0 | 0 | 0 | 1 |
| feature.flows | invariant | feature.flows.dictionary.rules.import_codes_unique | cap.services.dictionary.services.import | 0 | 0 | 0 | 1 |
