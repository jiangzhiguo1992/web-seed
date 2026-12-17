# 规则 → 测试映射

> 自动生成；运行 `make gen-rule-tests`。`asserted` 是测试里对 rule ID 的字面断言次数；`dynamic` 是表驱动测试文件中的动态断言引用（每文件计 1）；`scenario` 是 scenario 步骤引用次数；三者都为 0 表示没有可追溯覆盖。feature.flows 规则是软约束索引，`links` 列是引用它的 operation；其他规则的 `links` 列是 checker rule ID。feature.flows 不参与零覆盖门禁。

| type | rule | links | asserted | dynamic | scenario |
|---|---|---|---|---|---|
| meta.styles | style-registry | style-registry | 1 | 0 | 0 |
| meta.styles | style-primitives | style-primitives | 1 | 0 | 0 |
| meta.styles | style-semantics | style-semantics, style-theme | 4 | 0 | 0 |
| meta.styles | style-brand | style-brand | 1 | 0 | 0 |
| meta.styles | style-vocabularies | style-vocabularies | 4 | 0 | 0 |
| meta.styles | style-ref | style-ref | 5 | 0 | 0 |
| meta.styles | style-theme | style-theme | 3 | 0 | 0 |
| meta.styles | style-recipe | style-recipe | 4 | 0 | 0 |
| meta.styles | style-variant | style-variant | 3 | 0 | 0 |
| meta.styles | style-part | style-part | 1 | 0 | 0 |
| meta.styles | style-coverage | style-coverage | 1 | 0 | 0 |
| meta.styles | style-role-usage | style-role-usage | 2 | 0 | 0 |
| meta.styles | style-contrast | style-contrast | 2 | 0 | 0 |
| meta.styles | style-a11y | style-a11y | 1 | 0 | 0 |
| cap.crons | cron-structure | cron-structure | 2 | 2 | 0 |
| cap.crons | cron-service | cron-service, cron-structure, service-ref | 1 | 1 | 0 |
| cap.crons | cron-marker | cron-marker | 2 | 1 | 0 |
| cap.crons | cron-schedule | cron-schedule | 2 | 1 | 0 |
| cap.http_route | http-route | http-route | 2 | 0 | 0 |
| cap.http_route | http-route-version | http-route-version | 1 | 0 | 0 |
| cap.http_route | http-route-access | http-route-access | 1 | 1 | 0 |
| cap.http_route | http-route-auth-header | http-route-auth-header | 1 | 0 | 0 |
| cap.lifecycles | lifecycle-structure | lifecycle-structure | 1 | 1 | 0 |
| cap.lifecycles | lifecycle-exhaustive | lifecycle-exhaustive | 2 | 1 | 0 |
| cap.lifecycles | lifecycle-subject | lifecycle-subject | 2 | 1 | 0 |
| cap.lifecycles | lifecycle-enum-ref | lifecycle-enum-ref | 2 | 0 | 0 |
| cap.lifecycles | lifecycle-dimension | lifecycle-dimension | 1 | 1 | 0 |
| cap.lifecycles | lifecycle-enum-coverage | lifecycle-enum-coverage | 1 | 1 | 0 |
| cap.lifecycles | lifecycle-requires | lifecycle-requires | 4 | 1 | 0 |
| cap.lifecycles | lifecycle-gates | lifecycle-gates | 2 | 1 | 0 |
| cap.lifecycles | lifecycle-anchors | lifecycle-anchors | 3 | 1 | 0 |
| cap.protocols.external | external-protocol | external-protocol | 5 | 0 | 0 |
| cap.protocols.external | external-protocol-ref | external-protocol-ref | 2 | 0 | 0 |
| cap.protocols.http | http-file | http-file | 1 | 1 | 0 |
| cap.protocols.http | http-status | http-status | 1 | 1 | 0 |
| cap.protocols.http | http-shape | http-shape | 3 | 1 | 0 |
| cap.protocols.http | http-body-types | http-body-types, http-headers | 1 | 1 | 0 |
| cap.protocols.http | http-version | http-version | 3 | 1 | 0 |
| cap.protocols.http | http-app-included | http-app-included | 1 | 0 | 0 |
| cap.protocols.http | http-mount | http-mount | 1 | 1 | 0 |
| cap.protocols.http | http-module | http-module | 1 | 1 | 0 |
| cap.protocols.http | http-path-params | http-path-params | 1 | 1 | 0 |
| cap.protocols.http | http-operation | http-operation, http-module | 2 | 1 | 0 |
| cap.protocols.http | http-client | http-client, owner-client | 2 | 1 | 0 |
| cap.protocols.http | http-consumer | http-consumer | 1 | 1 | 0 |
| cap.protocols.http | http-components | http-components | 1 | 1 | 0 |
| cap.protocols.http | http-security | http-security | 1 | 0 | 0 |
| cap.protocols.http | http-source-headers | http-source-headers, http-shape, http-route-auth-header | 1 | 1 | 0 |
| cap.protocols.http | http-routing | http-routing | 2 | 0 | 0 |
| cap.protocols.http | http-service-type | http-service-type | 7 | 1 | 0 |
| cap.protocols.http | http-service-params | http-service-params | 6 | 1 | 0 |
| cap.protocols.http | http-service-return | http-service-return | 3 | 1 | 0 |
| cap.protocols.http | http-errors | http-errors | 2 | 2 | 0 |
| cap.queues | queue-structure | queue-structure | 7 | 1 | 0 |
| cap.queues | queue-service | queue-service | 3 | 1 | 0 |
| cap.queues | queue-timing | queue-timing | 2 | 1 | 0 |
| cap.queues | queue-concurrency | queue-concurrency | 1 | 1 | 0 |
| cap.queues | queue-ordering | queue-ordering, queue-concurrency | 1 | 1 | 0 |
| cap.queues | async-service | async-service | 1 | 1 | 0 |
| cap.services | service-used-by | service-used-by | 1 | 1 | 0 |
| cap.services | service-id | service-id | 1 | 1 | 0 |
| cap.services | service-signature | service-signature, service-output-value | 2 | 1 | 0 |
| cap.services | service-unique | service-unique | 2 | 2 | 0 |
| cap.services | service-schema | service-schema | 1 | 1 | 0 |
| cap.services | service-ref | service-ref, entity-validation-ref | 8 | 1 | 0 |
| cap.services | service-owner-write | service-owner-write | 1 | 1 | 0 |
| cap.services | service-query-module | service-query-module | 1 | 0 | 0 |
| cap.services | service-errors | service-errors | 3 | 0 | 0 |
| cap.services | service-rule-closure | service-rule-closure | 1 | 1 | 0 |
| cap.services | service-visibility | service-visibility, async-service | 1 | 1 | 0 |
| cap.services | service-page-schema | service-page-schema | 1 | 0 | 0 |
| cap.services | service-step-fields | service-step-fields | 1 | 1 | 0 |
| cap.services | service-step-target | service-step-target | 4 | 1 | 0 |
| cap.services | service-step-shape | service-step-shape | 0 | 1 | 0 |
| cap.services | service-when-shape | service-when-shape | 3 | 0 | 0 |
| cap.services | service-when-refs | service-when-refs | 4 | 0 | 0 |
| cap.services | service-when-types | service-when-types, service-when-shape | 4 | 1 | 0 |
| cap.services | service-goto | service-goto | 3 | 0 | 0 |
| cap.services | service-cycle | service-cycle | 3 | 1 | 0 |
| cap.services | service-input-format | service-input-format | 2 | 0 | 0 |
| cap.services | service-input-ref | service-input-ref | 4 | 1 | 0 |
| cap.services | service-input-order | service-input-order | 2 | 1 | 0 |
| cap.services | service-input-type | service-input-type | 0 | 1 | 0 |
| cap.services | service-param-type | service-param-type | 1 | 0 | 0 |
| cap.services | service-input-nullable | service-input-nullable | 0 | 1 | 0 |
| cap.services | service-input-name | service-input-name | 0 | 1 | 0 |
| cap.services | service-input-required | service-input-required | 0 | 1 | 0 |
| cap.services | service-param-default | service-param-default | 0 | 1 | 0 |
| cap.services | service-output | service-output, service-output-type, service-output-nullable | 1 | 0 | 0 |
| cap.services | service-output-value | service-output-value | 1 | 0 | 0 |
| cap.services | service-chain | service-chain, service-merge | 4 | 0 | 0 |
| cap.services | service-merge | service-merge | 12 | 0 | 0 |
| cap.services | service-transaction | service-transaction | 3 | 0 | 0 |
| data.entities | entity-base-file | entity-base-file | 1 | 1 | 0 |
| data.entities | entity-base-shape | entity-base-shape | 1 | 0 | 0 |
| data.entities | entity-base-only | entity-base-only | 0 | 1 | 0 |
| data.entities | entity-no-base-fields | entity-no-base-fields | 1 | 1 | 0 |
| data.entities | entity-base-field-first | entity-base-field-first | 1 | 0 | 0 |
| data.entities | entity-table-shape | entity-table-shape | 1 | 1 | 0 |
| data.entities | entity-table-covered | entity-table-covered | 0 | 1 | 0 |
| data.entities | entity-name | entity-name | 1 | 0 | 0 |
| data.entities | entity-field-name | entity-field-name | 1 | 0 | 0 |
| data.entities | entity-name-unique | entity-name-unique | 0 | 1 | 0 |
| data.entities | entity-owner-module | entity-owner-module | 1 | 1 | 0 |
| data.entities | entity-key-order | entity-key-order | 0 | 1 | 0 |
| data.entities | entity-model-order | entity-model-order | 0 | 1 | 0 |
| data.entities | entity-id | entity-id | 1 | 1 | 0 |
| data.entities | entity-field-variant | entity-field-variant | 3 | 0 | 0 |
| data.entities | entity-field-source | entity-field-source | 1 | 0 | 0 |
| data.entities | entity-field-type | entity-field-type | 2 | 0 | 0 |
| data.entities | entity-field-column | entity-field-column | 1 | 1 | 0 |
| data.entities | entity-field-sensitive | entity-field-sensitive | 2 | 0 | 0 |
| data.entities | entity-field-json-name | entity-field-json-name | 1 | 0 | 0 |
| data.entities | entity-relation-type | entity-relation-type | 1 | 1 | 0 |
| data.entities | entity-relation-target | entity-relation-target | 1 | 1 | 0 |
| data.entities | entity-relation-via | entity-relation-via | 1 | 0 | 0 |
| data.entities | entity-relation-cardinality | entity-relation-cardinality | 1 | 1 | 0 |
| data.entities | entity-validation | entity-validation | 1 | 0 | 0 |
| data.entities | entity-error-owner | entity-error-owner | 1 | 0 | 0 |
| data.entities | entity-validation-ref | entity-validation-ref | 2 | 0 | 0 |
| data.entities | entity-validation-used-by | entity-validation-used-by | 1 | 0 | 0 |
| data.entities | entity-used-by | entity-used-by | 1 | 0 | 0 |
| data.entities | entity-included-by | entity-included-by | 1 | 1 | 0 |
| data.entities | entity-relation-arity | entity-relation-arity | 1 | 0 | 0 |
| data.entities | entity-do-not-specific | entity-do-not-specific | 1 | 1 | 0 |
| data.enums | enum-key-order | enum-key-order | 1 | 0 | 0 |
| data.enums | enum-id | enum-id | 0 | 1 | 0 |
| data.enums | enum-values-unique | enum-values-unique | 0 | 1 | 0 |
| data.enums | enum-code-unique | enum-code-unique | 1 | 0 | 0 |
| data.enums | enum-used-by | enum-used-by | 3 | 0 | 0 |
| data.enums | enum-owner-module | enum-owner-module | 1 | 0 | 0 |
| data.enums | enum-do-not-specific | enum-do-not-specific | 3 | 0 | 0 |
| data.enums | enum-error-owner | enum-error-owner | 1 | 0 | 0 |
| data.queries | query-key-order | query-key-order | 0 | 1 | 0 |
| data.queries | query-name-unique | query-name-unique | 1 | 1 | 0 |
| data.queries | query-shape | query-shape | 1 | 0 | 0 |
| data.queries | query-table-shape | query-table-shape | 1 | 0 | 0 |
| data.queries | query-table-kind | query-table-kind | 2 | 0 | 0 |
| data.queries | query-table-derived | query-table-derived | 1 | 0 | 0 |
| data.queries | query-crud-scope | query-crud-scope | 5 | 0 | 0 |
| data.queries | query-crud-storage | query-crud-storage | 2 | 0 | 0 |
| data.queries | query-crud-coverage | query-crud-coverage | 2 | 0 | 0 |
| data.queries | query-params | query-params | 1 | 1 | 0 |
| data.queries | query-param-column | query-param-column | 1 | 0 | 0 |
| data.queries | query-pagination | query-pagination | 1 | 1 | 0 |
| data.queries | query-returns | query-returns | 1 | 0 | 0 |
| data.queries | query-return-columns | query-return-columns | 1 | 1 | 0 |
| data.queries | query-sensitive-columns | query-sensitive-columns | 5 | 0 | 0 |
| data.queries | query-errors | query-errors | 1 | 1 | 0 |
| data.queries | query-error-sources | query-error-sources | 2 | 0 | 0 |
| data.queries | query-error-owner | query-error-owner | 1 | 0 | 0 |
| data.queries | query-order-by | query-order-by | 2 | 0 | 0 |
| data.queries | query-table-references | query-table-references | 1 | 0 | 0 |
| data.queries | query-table-redundancy | query-table-redundancy | 1 | 0 | 0 |
| data.queries | query-index-ref | query-index-ref | 1 | 0 | 0 |
| data.queries | query-index-used-by | query-index-used-by | 1 | 1 | 0 |
| data.queries | query-cache-ref | query-cache-ref | 1 | 0 | 0 |
| data.queries | query-cache-keys | query-cache-keys | 2 | 0 | 0 |
| data.queries | query-cache-write | query-cache-write | 1 | 0 | 0 |
| data.queries | query-archive-ref | query-archive-ref | 1 | 1 | 0 |
| data.queries | query-archive-used-by | query-archive-used-by | 1 | 1 | 0 |
| data.queries | query-used-by | query-used-by | 1 | 1 | 0 |
| data.queries | query-do-not-specific | query-do-not-specific | 1 | 1 | 0 |
| data.storage | storage-registry | storage-registry | 2 | 0 | 0 |
| data.storage | storage-id-generation | storage-id-generation | 1 | 0 | 0 |
| data.storage | storage-entry-fields | storage-entry-fields | 1 | 1 | 0 |
| data.storage | storage-cache-fields | storage-cache-fields | 1 | 0 | 0 |
| data.storage | storage-archive-fields | storage-archive-fields | 2 | 1 | 0 |
| data.storage | storage-cache-prefix | storage-cache-prefix | 2 | 1 | 0 |
| data.storage | storage-entry-description | storage-entry-description | 1 | 0 | 0 |
| data.storage | storage-cache-key | storage-cache-key | 1 | 0 | 0 |
| data.storage | storage-cache-used-by | storage-cache-used-by | 1 | 1 | 0 |
| data.storage | storage-engine | storage-engine | 1 | 0 | 0 |
| data.storage | storage-object-engine | storage-object-engine | 1 | 0 | 0 |
| data.storage | storage-object-fields | storage-object-fields | 1 | 0 | 0 |
| data.storage | storage-object-registry | storage-object-registry | 1 | 0 | 0 |
| data.storage | storage-object-policy | storage-object-policy | 2 | 0 | 0 |
| data.storage | storage-retention | storage-retention | 1 | 0 | 0 |
| data.storage | storage-duration | storage-duration | 1 | 0 | 0 |
| data.storage | storage-ttl-bound | storage-ttl-bound | 1 | 1 | 0 |
| data.storage | storage-archive-source | storage-archive-source | 1 | 0 | 0 |
| data.storage | storage-archive-ref | storage-archive-ref | 1 | 0 | 0 |
| data.tables | table-key-order | table-key-order | 0 | 1 | 0 |
| data.tables | base-file | base-file | 2 | 0 | 0 |
| data.tables | base-columns | base-columns | 1 | 0 | 0 |
| data.tables | base-only | base-only | 2 | 0 | 0 |
| data.tables | extends-ref | extends-ref | 1 | 0 | 0 |
| data.tables | extends-conflict | extends-conflict | 3 | 0 | 0 |
| data.tables | no-base-columns | no-base-columns | 3 | 0 | 0 |
| data.tables | column-type | column-type | 1 | 0 | 0 |
| data.tables | family-params | family-params | 3 | 1 | 0 |
| data.tables | family-length | family-length | 0 | 1 | 0 |
| data.tables | family-range | family-range | 1 | 1 | 0 |
| data.tables | family-decimal | family-decimal | 1 | 1 | 0 |
| data.tables | column-type-supported | column-type-supported | 3 | 1 | 0 |
| data.tables | index-live-only | index-live-only | 1 | 0 | 0 |
| data.tables | constraint-fields | constraint-fields | 1 | 0 | 0 |
| data.tables | index-errors | index-errors | 1 | 0 | 0 |
| data.tables | table-error-owner | table-error-owner | 1 | 0 | 0 |
| data.tables | constraint-ref | constraint-ref | 2 | 0 | 0 |
| data.tables | constraint-used-by | constraint-used-by | 1 | 0 | 0 |
| data.tables | enum-code-literal | enum-code-literal | 1 | 1 | 0 |
| data.tables | table-queries-generated | table-queries-generated | 1 | 1 | 0 |
| data.tables | table-queries-single-file | table-queries-single-file | 1 | 0 | 0 |
| data.tables | table-entities | table-entities | 1 | 0 | 0 |
| data.tables | table-referenced-by | table-referenced-by | 2 | 1 | 0 |
| data.tables | owner-write | owner-write | 1 | 0 | 0 |
| data.tables | physical-name-unique | physical-name-unique | 1 | 1 | 0 |
| data.tables | index-definition | index-definition | 1 | 0 | 0 |
| data.tables | index-used-by-ref | index-used-by-ref | 1 | 1 | 0 |
| data.tables | index-name-unique | index-name-unique | 1 | 0 | 0 |
| data.tables | redundant-group | redundant-group | 2 | 0 | 0 |
| data.tables | redundant-ref | redundant-ref | 3 | 0 | 0 |
| data.tables | reference-target | reference-target | 3 | 0 | 0 |
| data.tables | reference-group | reference-group | 1 | 0 | 0 |
| data.tables | reference-on-delete | reference-on-delete | 1 | 0 | 0 |
| data.tables | reference-join | reference-join | 1 | 0 | 0 |
| data.tables | default-type | default-type | 2 | 0 | 0 |
| data.tables | default-vs-default-sql | default-vs-default-sql | 1 | 0 | 0 |
| data.tables | physical-primary-key | physical-primary-key | 1 | 0 | 0 |
| data.tables | do-not-specific | do-not-specific | 1 | 0 | 0 |
| feature.flows | flow-structure | flow-structure, schema.unique, schema.range | 1 | 0 | 0 |
| feature.flows | flow-info | flow-info | 3 | 0 | 0 |
| feature.flows | flow-operation-steps | flow-operation-steps | 0 | 0 | 0 |
| feature.flows | flow-step-io | flow-step-io, flow-step-protocol | 3 | 0 | 0 |
| feature.flows | flow-step-protocol | flow-step-protocol | 0 | 0 | 0 |
| feature.flows | flow-step-operation | flow-step-operation | 2 | 0 | 0 |
| feature.flows | flow-step-when | flow-step-when | 1 | 0 | 0 |
| feature.flows | flow-step-goto | flow-step-goto | 1 | 0 | 0 |
| feature.flows | flow-operation-io | flow-operation-io, schema.type | 1 | 0 | 0 |
| feature.flows | flow-operation-rules | flow-operation-rules | 0 | 0 | 0 |
| feature.flows | flow-operation-rule-anchor | flow-operation-rule-anchor | 2 | 0 | 0 |
| feature.flows | flow-rule-usage | flow-rule-usage | 1 | 0 | 0 |
| feature.flows | flow-rule-anchor | flow-rule-anchor | 1 | 0 | 0 |
| feature.flows | flow-operation-used-by | flow-operation-used-by | 1 | 0 | 0 |
| feature.flows | flow-step-errors | flow-step-errors | 4 | 0 | 0 |
| feature.flows | flow-refs | flow-refs | 0 | 0 | 0 |
| feature.flows | flow-data-boundary | flow-data-boundary | 0 | 0 | 0 |
| feature.pages | page-structure | page-structure, schema.unique, schema.range | 1 | 0 | 0 |
| feature.pages | page-copy | page-copy | 1 | 0 | 0 |
| feature.pages | page-container | page-container | 1 | 0 | 0 |
| feature.pages | page-widget-registry | page-widget-registry | 1 | 0 | 0 |
| feature.pages | page-widget-renderer | page-widget-renderer | 1 | 0 | 0 |
| feature.pages | widget-render-interface | widget-render-interface | 3 | 0 | 0 |
| feature.pages | page-renderer | page-renderer | 1 | 0 | 0 |
| feature.pages | page-widget-ref | page-widget-ref | 1 | 0 | 0 |
| feature.pages | page-widget-shape | page-widget-shape, schema.unique | 2 | 0 | 0 |
| feature.pages | page-widget-binds | page-widget-binds | 3 | 0 | 0 |
| feature.pages | page-widget-binding | page-widget-binding | 1 | 0 | 0 |
| feature.pages | page-field-binding | page-field-binding | 1 | 0 | 0 |
| feature.pages | page-action-flow | page-action-flow | 1 | 0 | 0 |
| feature.pages | page-action-steps | page-action-steps | 4 | 0 | 0 |
| feature.pages | page-action-call | page-action-call | 1 | 0 | 0 |
| feature.pages | page-returns | page-returns | 4 | 0 | 0 |
| feature.pages | page-topics | page-topics, schema.unique | 2 | 0 | 0 |
| feature.pages | page-action-effects | page-action-effects | 1 | 0 | 0 |
| feature.pages | page-params | page-params | 1 | 0 | 0 |
| feature.pages | page-protocol | page-protocol | 1 | 0 | 0 |
| feature.pages | page-refs | page-refs | 3 | 0 | 0 |
| feature.pages | page-lifecycle | page-lifecycle | 1 | 0 | 0 |
| feature.pages | page-field-refs | page-field-refs | 1 | 0 | 0 |
| feature.pages | page-field-sensitivity | page-field-sensitivity | 1 | 0 | 0 |
| feature.routes | route-structure | route-structure, schema.range | 2 | 0 | 0 |
| feature.routes | route-redirect | route-redirect | 1 | 0 | 0 |
| feature.topics | topic-structure | topic-structure, schema.range, schema.pattern | 2 | 0 | 0 |
| feature.widgets | widget-usage-coverage | widget-usage-coverage | 4 | 0 | 0 |
| platform.access | access-audit | access-audit | 5 | 2 | 0 |
| platform.access | access-coverage | access-coverage | 3 | 1 | 0 |
| platform.access | access-audit-policy | access-audit-policy | 4 | 1 | 0 |
| platform.access | access-audit-storage | access-audit-storage | 2 | 2 | 0 |
| platform.access | audit-policy | audit-policy | 1 | 2 | 0 |
| platform.access | access-record-wiring | access-record-wiring | 1 | 0 | 0 |
| platform.access | access-record-scenario | access-record-scenario | 1 | 0 | 0 |
| platform.access | access-limit | access-limit | 2 | 2 | 0 |
| platform.access | access-rate-limit-policy | access-rate-limit-policy | 2 | 1 | 0 |
| platform.architecture | architecture-tree | architecture-tree | 9 | 0 | 0 |
| platform.architecture | architecture-ignore | architecture-ignore | 1 | 0 | 0 |
| platform.architecture | architecture-growth | architecture-growth | 5 | 0 | 0 |
| platform.architecture | architecture-public | architecture-public | 3 | 0 | 0 |
| platform.architecture | architecture-relation | architecture-relation | 3 | 0 | 0 |
| platform.architecture | architecture-dependency | architecture-dependency | 2 | 0 | 0 |
| platform.architecture | architecture-boundary | architecture-boundary | 3 | 0 | 0 |
| platform.configs | config-unique | config-unique | 2 | 0 | 0 |
| platform.configs | config-single-source | config-single-source | 1 | 0 | 0 |
| platform.configs | config-secret | config-secret | 3 | 0 | 0 |
| platform.configs | config-cross | config-cross | 4 | 1 | 0 |
| platform.configs | config-value | config-value | 1 | 0 | 0 |
| platform.configs | config-env-enums | config-env-enums | 2 | 0 | 0 |
| platform.configs | config-refs | config-refs | 1 | 0 | 0 |
| platform.env | environment-shape | environment-shape | 1 | 0 | 0 |
| platform.errors | error-file-placement | error-file-placement | 2 | 0 | 0 |
| platform.errors | error-file-registry | error-file-registry | 1 | 0 | 0 |
| platform.errors | error-owner-module | error-owner-module | 1 | 0 | 0 |
| platform.errors | error-entry-variant | error-entry-variant | 3 | 0 | 0 |
| platform.errors | error-i18n-derivation | error-i18n-derivation | 1 | 0 | 0 |
| platform.errors | error-i18n-catalog | error-i18n-catalog | 2 | 0 | 0 |
| platform.errors | error-entry-no-cjk | error-entry-no-cjk | 3 | 1 | 0 |
| platform.errors | error-i18n-locale | error-i18n-locale | 1 | 0 | 0 |
| platform.errors | error-used-by | error-used-by | 1 | 0 | 0 |
| platform.errors | error-kind | error-kind | 2 | 1 | 0 |
| platform.errors | error-ref-owner | error-ref-owner | 1 | 1 | 0 |
| platform.i18n | i18n-file-placement | i18n-file-placement | 1 | 1 | 0 |
| platform.i18n | i18n-file-registry | i18n-file-registry | 1 | 1 | 0 |
| platform.i18n | i18n-owner-module | i18n-owner-module | 1 | 1 | 0 |
| platform.i18n | i18n-refs | i18n-refs | 4 | 2 | 0 |
| platform.i18n | i18n-catalog | i18n-catalog | 0 | 1 | 0 |
| platform.i18n | i18n-used-by | i18n-used-by | 1 | 1 | 0 |
| platform.i18n | i18n-ref-owner | i18n-ref-owner | 1 | 1 | 0 |
| platform.i18n | i18n-formats | i18n-formats | 1 | 1 | 0 |
| platform.inits | inits-structure | inits-structure | 5 | 1 | 0 |
| platform.inits | inits-refs | inits-refs | 3 | 0 | 0 |
| platform.inits | inits-client | inits-client | 2 | 0 | 0 |
| platform.inits | inits-params | inits-params | 7 | 1 | 0 |
| platform.logs | log-field-groups | log-field-groups | 2 | 1 | 0 |
| platform.protocol.http.request | http-headers | http-headers, http-shape, http-route-auth-header | 5 | 2 | 0 |
| platform.protocol.http.response | http-response-statuses | http-response-statuses | 1 | 0 | 0 |
| platform.protocol.http.response | http-error-codes | http-error-codes | 1 | 1 | 0 |
| platform.protocol.http.response | http-pagination | http-pagination | 1 | 0 | 0 |
| platform.quality | quality-refs | quality-refs | 1 | 0 | 0 |
| platform.quality | quality-ci | quality-ci | 1 | 0 | 0 |
| platform.rbac | permission-code-shape | permission-code-shape | 1 | 0 | 0 |
| platform.rbac | permission-used-count | permission-used-count | 1 | 1 | 0 |
| platform.rbac | permission-catalog | permission-catalog | 4 | 0 | 0 |
| platform.rbac | permission-requirement-sync | permission-requirement-sync | 7 | 1 | 0 |
| platform.rbac | permission-coverage | permission-coverage | 1 | 1 | 0 |
| platform.rbac | permission-step | permission-step | 3 | 0 | 0 |
| platform.rbac | permission-middleware | permission-middleware | 2 | 0 | 0 |
| platform.registry | client-module-binding | client-module-binding | 5 | 0 | 0 |
| platform.registry | client-binding | client-binding | 1 | 0 | 0 |
| platform.registry | client-inventory | client-inventory | 1 | 0 | 0 |
| platform.registry | module-inventory | module-inventory | 1 | 0 | 0 |
| platform.registry | owner-client | owner-client | 1 | 0 | 0 |
| platform.versions | versions-toolchain | versions-toolchain | 6 | 0 | 0 |
| platform.versions | versions-tool | versions-tool | 5 | 0 | 0 |
| platform.versions | versions-image | versions-image | 3 | 0 | 0 |
| platform.versions | versions-service | versions-service | 4 | 0 | 0 |
| platform.versions | versions-third-party | versions-third-party | 5 | 0 | 0 |
| platform.versions | versions-spec | versions-spec | 2 | 0 | 0 |
| platform.versions | versions-library | versions-library | 2 | 0 | 0 |
| scenario.pages | page-scenario-structure | page-scenario-structure | 2 | 0 | 0 |
| scenario.pages | page-scenario-refs | page-scenario-refs | 1 | 0 | 0 |
| scenario.pages | page-scenario-protocols | page-scenario-protocols | 1 | 0 | 0 |
| scenario.pages | page-scenario-db | page-scenario-db | 1 | 0 | 0 |
| scenario.pages | page-scenario-dimension | page-scenario-dimension | 1 | 0 | 0 |
| scenario.protocols.http | protocol-scenario-structure | protocol-scenario-structure | 1 | 0 | 0 |
| scenario.protocols.http | protocol-scenario-refs | protocol-scenario-refs | 1 | 0 | 0 |
| scenario.protocols.http | protocol-scenario-db | protocol-scenario-db | 1 | 0 | 0 |
| scenario.protocols.http | protocol-scenario-tables | protocol-scenario-tables | 1 | 0 | 0 |
| scenario.protocols.http | protocol-scenario-dimension | protocol-scenario-dimension | 2 | 0 | 0 |
| scenario.tables | table-scenario-structure | table-scenario-structure | 1 | 0 | 0 |
| scenario.tables | table-scenario-refs | table-scenario-refs | 1 | 0 | 0 |
| scenario.tables | table-scenario-db | table-scenario-db | 1 | 0 | 0 |
| scenario.tables | table-scenario-dimension | table-scenario-dimension | 2 | 0 | 0 |
| scenario.tables | table-scenario-returns | table-scenario-returns | 2 | 0 | 0 |
| feature.flows | feature.flows.account.rules.number_format | cap.services.account.services.create.steps.validate, feature.flows.account.operations.create.steps.create, feature.flows.account.operations.create.steps.validateForm | 0 | 0 | 3 |
| feature.flows | feature.flows.account.rules.number_unique | cap.services.account.services.create.steps.check_unique, feature.flows.account.operations.create.steps.validate | 0 | 0 | 2 |
| feature.flows | feature.flows.account.rules.nickname_length | cap.services.account.services.create.steps.validate, cap.services.account.services.update.steps.validate, feature.flows.account.operations.create.steps.validate, feature.flows.account.operations.create.steps.validateForm, feature.flows.account.operations.update.steps.validate, feature.flows.account.operations.update.steps.validateForm | 0 | 0 | 5 |
| feature.flows | feature.flows.account.rules.self_only | cap.services.account.services.get.steps.load, cap.services.account.services.update.steps.validate, feature.flows.account.operations.update.steps.authorize, feature.flows.account.operations.update.steps.update, feature.flows.account.operations.view.steps.authorize, feature.flows.account.operations.view.steps.read | 0 | 0 | 1 |
| feature.flows | feature.flows.account.rules.deleted_cannot_modify | cap.services.account.services.delete.steps.check, cap.services.account.services.update.steps.validate, feature.flows.account.operations.delete.steps.delete, feature.flows.account.operations.update.steps.authorize | 0 | 0 | 6 |
| feature.flows | feature.flows.account.rules.delete_revokes_auth | cap.services.account.services.delete.steps.check, feature.flows.account.operations.delete.steps.delete | 0 | 0 | 4 |
| feature.flows | feature.flows.account.rules.deleted_status_consistent | cap.services.account.services.delete.steps.check, feature.flows.account.operations.delete.steps.delete | 0 | 0 | 4 |
| feature.flows | feature.flows.account.rules.activate_requires_pending_or_suspended | cap.services.account.services.activate.steps.check, feature.flows.account.operations.activate.steps.activate, feature.flows.account.operations.activate.steps.guard | 0 | 0 | 3 |
| feature.flows | feature.flows.account.rules.suspend_requires_active | cap.services.account.services.suspend.steps.check, feature.flows.account.operations.suspend.steps.guard, feature.flows.account.operations.suspend.steps.suspend | 0 | 0 | 3 |
| feature.flows | feature.flows.account.rules.visible_only | cap.services.account.services.list.steps.paginate, feature.flows.account.operations.browse.steps.list | 0 | 0 | 0 |
| feature.flows | feature.flows.account.rules.filter_format | feature.flows.account.operations.browse.steps.validateFilters | 0 | 0 | 0 |
| feature.flows | feature.flows.account.rules.user_id_optional | feature.flows.account.operations.create.steps.choose_user | 0 | 0 | 0 |
| feature.flows | feature.flows.account.rules.account_id_format | feature.flows.account.operations.activate.steps.validateAccountId, feature.flows.account.operations.create.steps.validateUser, feature.flows.account.operations.delete.steps.validateAccountId, feature.flows.account.operations.suspend.steps.validateAccountId, feature.flows.account.operations.update.steps.validateForm, feature.flows.account.operations.view.steps.validateId | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.owner_table_format | cap.services.attachment.services.create_upload.steps.validate, cap.services.attachment.services.create_upload.steps.validate_owner, feature.flows.attachment.operations.create_upload.steps.create, feature.flows.attachment.operations.create_upload.steps.validate | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.purpose_format | cap.services.attachment.services.create_upload.steps.validate, feature.flows.attachment.operations.create_upload.steps.validate | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.size_non_negative | cap.services.attachment.services.create_upload.steps.validate, feature.flows.attachment.operations.create_upload.steps.validate | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.sha256_format | cap.services.attachment.services.create_upload.steps.validate, feature.flows.attachment.operations.create_upload.steps.validate | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.visible_only | cap.services.attachment.services.delete.steps.check, cap.services.attachment.services.fail_upload.steps.check, cap.services.attachment.services.get.steps.check, cap.services.attachment.services.get_download_url.steps.check, cap.services.attachment.services.list.steps.paginate, feature.flows.attachment.operations.complete.steps.load, feature.flows.attachment.operations.delete.steps.delete, feature.flows.attachment.operations.download.steps.download, feature.flows.attachment.operations.fail.steps.fail, feature.flows.attachment.operations.get.steps.get, feature.flows.attachment.operations.list.steps.list | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.complete_requires_uploading | cap.services.attachment.services.complete_upload.steps.check_status, feature.flows.attachment.operations.complete.steps.complete | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.download_requires_available | cap.services.attachment.services.get_download_url.steps.check_available, feature.flows.attachment.operations.download.steps.download | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.fail_requires_uploading | cap.services.attachment.services.fail_upload.steps.check_status, feature.flows.attachment.operations.fail.steps.fail | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.attachment_filter_format | feature.flows.attachment.operations.list.steps.validateAttachmentFilter | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.attachment_id_format | feature.flows.attachment.operations.complete.steps.load, feature.flows.attachment.operations.complete.steps.validateAttachmentId, feature.flows.attachment.operations.delete.steps.validateAttachmentId, feature.flows.attachment.operations.download.steps.validateAttachmentId, feature.flows.attachment.operations.fail.steps.validateAttachmentId, feature.flows.attachment.operations.get.steps.validateAttachmentId | 0 | 0 | 0 |
| feature.flows | feature.flows.attachment.rules.upload_metadata_format | cap.services.attachment.services.complete_upload.steps.verify_object, feature.flows.attachment.operations.complete.steps.complete, feature.flows.attachment.operations.create_upload.steps.validateUploadMetadata | 0 | 0 | 0 |
| feature.flows | feature.flows.auth.rules.session_token_from_local | feature.flows.auth.operations.profile.steps.readAccessToken | 0 | 0 | 0 |
| feature.flows | feature.flows.auth.rules.verification_one_time | cap.services.verification.services.verify.steps.check, cap.services.verification.services.verify.steps.deny_invalid, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 2 |
| feature.flows | feature.flows.auth.rules.verification_expiry | cap.services.verification.services.verify.steps.check, cap.services.verification.services.verify.steps.deny_expired, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 3 |
| feature.flows | feature.flows.auth.rules.verification_attempts | cap.services.verification.services.verify.steps.check, cap.services.verification.services.verify.steps.deny_attempts, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 3 |
| feature.flows | feature.flows.auth.rules.verification_auth_binding | cap.services.verification.services.send.steps.resolve_auth_id, cap.services.verification.services.verify.steps.check, feature.flows.auth.operations.send_code.steps.validate, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 2 |
| feature.flows | feature.flows.auth.rules.auth_login_requires_verified | cap.services.auth.services.login.steps.check, cap.services.auth.services.login.steps.load, cap.services.auth.services.login.steps.reject, feature.flows.auth.operations.login.steps.validate | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.auth_login_rejects_pending_account | cap.services.auth.services.login.steps.check, feature.flows.auth.operations.login.steps.validate | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.auth_login_rejects_suspended_account | cap.services.auth.services.login.steps.check, feature.flows.auth.operations.login.steps.validate | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.auth_login_rejects_deleted_account | cap.services.auth.services.login.steps.check, feature.flows.auth.operations.login.steps.validate | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.auth_binding_rejects_suspended_account | cap.services.auth.services.bind_email.steps.check_account, cap.services.auth.services.bind_email.steps.create_auth_email, cap.services.auth.services.bind_email.steps.disable_email_status, cap.services.auth.services.bind_email.steps.enable_email_status, cap.services.auth.services.bind_email.steps.replace_create, cap.services.auth.services.bind_password.steps.check_account, cap.services.auth.services.bind_password.steps.create_auth_pwd, cap.services.auth.services.bind_password.steps.disable_pwd_status, cap.services.auth.services.bind_password.steps.enable_pwd_status, cap.services.auth.services.bind_phone.steps.check_account, cap.services.auth.services.bind_phone.steps.create_auth_phone, cap.services.auth.services.bind_phone.steps.disable_phone_status, cap.services.auth.services.bind_phone.steps.enable_phone_status, cap.services.auth.services.bind_phone.steps.replace_create, cap.services.verification.services.verify.steps.apply_email_verified, cap.services.verification.services.verify.steps.apply_phone_verified, feature.flows.auth.operations.bind_email.steps.bind, feature.flows.auth.operations.bind_email.steps.validate, feature.flows.auth.operations.bind_password.steps.validate, feature.flows.auth.operations.bind_phone.steps.bind, feature.flows.auth.operations.bind_phone.steps.validate, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 13 |
| feature.flows | feature.flows.auth.rules.auth_binding_rejects_deleted_account | cap.services.auth.services.bind_email.steps.check_account, cap.services.auth.services.bind_email.steps.create_auth_email, cap.services.auth.services.bind_email.steps.disable_email_status, cap.services.auth.services.bind_email.steps.enable_email_status, cap.services.auth.services.bind_email.steps.replace_create, cap.services.auth.services.bind_email.steps.replace_soft_delete, cap.services.auth.services.bind_password.steps.check_account, cap.services.auth.services.bind_password.steps.create_auth_pwd, cap.services.auth.services.bind_password.steps.disable_pwd_status, cap.services.auth.services.bind_password.steps.enable_pwd_status, cap.services.auth.services.bind_phone.steps.check_account, cap.services.auth.services.bind_phone.steps.create_auth_phone, cap.services.auth.services.bind_phone.steps.disable_phone_status, cap.services.auth.services.bind_phone.steps.enable_phone_status, cap.services.auth.services.bind_phone.steps.replace_create, cap.services.auth.services.bind_phone.steps.replace_soft_delete, cap.services.auth.services.revoke_all_for_account.steps.soft_delete_auth_email_by_account, cap.services.auth.services.revoke_all_for_account.steps.soft_delete_auth_phone_by_account, cap.services.auth.services.revoke_all_for_account.steps.soft_delete_auth_pwd_by_account, cap.services.verification.services.verify.steps.apply_email_verified, cap.services.verification.services.verify.steps.apply_phone_verified, feature.flows.account.operations.delete.steps.delete, feature.flows.auth.operations.bind_email.steps.validate, feature.flows.auth.operations.bind_password.steps.validate, feature.flows.auth.operations.bind_phone.steps.validate, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 11 |
| feature.flows | feature.flows.auth.rules.auth_token_requires_active_account | cap.services.token.services.issue.steps.check_account, cap.services.token.services.issue.steps.create_token, cap.services.token.services.refresh.steps.check_account, cap.services.token.services.refresh.steps.create_token, cap.services.token.services.verify.steps.verify, feature.flows.auth.operations.login.steps.login, feature.flows.auth.operations.profile.steps.verify, feature.flows.auth.operations.refresh.steps.guard | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.refresh_reuse_detection | cap.services.token.services.refresh.steps.reject_reuse, cap.services.token.services.refresh.steps.validate, feature.flows.auth.operations.refresh.steps.refresh | 0 | 0 | 0 |
| feature.flows | feature.flows.auth.rules.verification_purpose_status | cap.services.verification.services.send.steps.deny_stale, cap.services.verification.services.send.steps.resolve_auth_id, cap.services.verification.services.verify.steps.resolve_auth_id, feature.flows.auth.operations.send_code.steps.validate, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.verification_auth_change | cap.services.verification.services.revoke_by_auth.steps.guard, feature.flows.auth.operations.bind_email.steps.validate, feature.flows.auth.operations.bind_password.steps.bind, feature.flows.auth.operations.bind_phone.steps.validate | 0 | 0 | 4 |
| feature.flows | feature.flows.auth.rules.verification_resend | cap.services.verification.services.send.steps.resolve_auth_id, feature.flows.auth.operations.send_code.steps.validate | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.verification_target_normalization | cap.services.verification.services.send.steps.normalize_target, cap.services.verification.services.send.steps.resolve_auth_id, cap.services.verification.services.verify.steps.normalize_target, cap.services.verification.services.verify.steps.resolve_auth_id, feature.flows.auth.operations.send_code.steps.normalize, feature.flows.auth.operations.send_code.steps.send, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.verification_no_enumeration | cap.services.verification.services.send.steps.deny_send_failed, cap.services.verification.services.send.steps.resolve_auth_id, cap.services.verification.services.verify.steps.check, feature.flows.auth.operations.send_code.steps.validate, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 3 |
| feature.flows | feature.flows.auth.rules.verification_account_active | cap.services.verification.services.send.steps.check_account, cap.services.verification.services.send.steps.create, cap.services.verification.services.send.steps.mark_failed, cap.services.verification.services.send.steps.mark_sent, cap.services.verification.services.verify.steps.check_account, cap.services.verification.services.verify.steps.consume, feature.flows.auth.operations.send_code.steps.validate, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 2 |
| feature.flows | feature.flows.auth.rules.verification_register_account | cap.services.verification.services.send.steps.resolve_auth_id, cap.services.verification.services.verify.steps.check, feature.flows.auth.operations.send_code.steps.validate, feature.flows.auth.operations.verify_code.steps.validate | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.verification_success_sets_verified | cap.services.verification.services.verify.steps.status_verified, feature.flows.auth.operations.verify_code.steps.verify | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.verification_action_recorded | cap.services.verification.services.verify.steps.record_done, feature.flows.auth.operations.verify_code.steps.verify | 0 | 0 | 5 |
| feature.flows | feature.flows.auth.rules.verification_action_append_only | cap.services.verification.services.verify.steps.record_done, feature.flows.auth.operations.verify_code.steps.verify | 0 | 0 | 2 |
| feature.flows | feature.flows.auth.rules.verification_consumed_consistent | cap.services.verification.services.verify.steps.record_done, feature.flows.auth.operations.verify_code.steps.verify | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.login_lockout | cap.services.auth.services.login.steps.check, cap.services.auth.services.login.steps.pwd_failure_id, cap.services.auth.services.record_login_failure.steps.lock_until, cap.services.auth.services.record_login_success.steps.reset_id, feature.flows.auth.operations.login.steps.validate | 0 | 0 | 1 |
| feature.flows | feature.flows.auth.rules.password_strength | cap.services.auth.services.bind_password.steps.check_password_create, cap.services.auth.services.bind_password.steps.check_password_update, cap.services.auth.services.bind_password.steps.create_username, feature.flows.auth.operations.bind_password.steps.validate, feature.flows.auth.operations.bind_password.steps.validatePassword | 0 | 0 | 4 |
| feature.flows | feature.flows.auth.rules.logout_revokes_refresh | cap.services.token.services.logout.steps.validate, feature.flows.auth.operations.logout.steps.logout | 0 | 0 | 0 |
| feature.flows | feature.flows.auth.rules.verification_target_format | feature.flows.auth.operations.send_code.steps.validateTarget | 0 | 0 | 0 |
| feature.flows | feature.flows.auth.rules.verification_code_format | feature.flows.auth.operations.verify_code.steps.validateCode | 0 | 0 | 0 |
| feature.flows | feature.flows.auth.rules.login_form_required | feature.flows.auth.operations.login.steps.validateLoginForm | 0 | 0 | 0 |
| feature.flows | feature.flows.auth.rules.phone_format | feature.flows.auth.operations.bind_phone.steps.validatePhone | 0 | 0 | 0 |
| feature.flows | feature.flows.auth.rules.email_format | cap.services.auth.services.login.steps.split_identifier, feature.flows.auth.operations.bind_email.steps.validateEmail, feature.flows.auth.operations.login.steps.login | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.code_format | cap.services.dictionary.services.create.steps.check_code, cap.services.dictionary.services.create.steps.validate, feature.flows.dictionary.operations.create.steps.create, feature.flows.dictionary.operations.create.steps.validate | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.name_length | cap.services.dictionary.services.create.steps.validate, cap.services.dictionary.services.update.steps.validate, feature.flows.dictionary.operations.create.steps.validate, feature.flows.dictionary.operations.update.steps.update, feature.flows.dictionary.operations.update.steps.validate | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.color_format | cap.services.dictionary.services.create.steps.validate, cap.services.dictionary.services.update.steps.validate, feature.flows.dictionary.operations.create.steps.validate, feature.flows.dictionary.operations.update.steps.validate | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.visible_only | cap.services.dictionary.services.delete.steps.check, cap.services.dictionary.services.get.steps.check, cap.services.dictionary.services.get_by_id.steps.check, cap.services.dictionary.services.list_children.steps.paginate, cap.services.dictionary.services.list_roots.steps.paginate, cap.services.dictionary.services.move.steps.check, cap.services.dictionary.services.set_status.steps.check, cap.services.dictionary.services.update.steps.check, feature.flows.dictionary.operations.children.steps.children, feature.flows.dictionary.operations.delete.steps.delete, feature.flows.dictionary.operations.get.steps.get, feature.flows.dictionary.operations.get_by_code.steps.get, feature.flows.dictionary.operations.list.steps.list, feature.flows.dictionary.operations.move.steps.move, feature.flows.dictionary.operations.set_status.steps.set_status, feature.flows.dictionary.operations.update.steps.validate | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.move_acyclic | cap.services.dictionary.services.move.steps.validate_cycle, feature.flows.dictionary.operations.move.steps.move | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.status_transition | cap.services.dictionary.services.set_status.steps.validate, feature.flows.dictionary.operations.set_status.steps.set_status | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.delete_has_children | cap.services.dictionary.services.delete.steps.check_children, feature.flows.dictionary.operations.delete.steps.delete | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.import_codes_unique | cap.services.dictionary.services.import.steps.validate_import, feature.flows.dictionary.operations.import.steps.import | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.paging_format | feature.flows.dictionary.operations.list.steps.validatePaging | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.children_input_format | feature.flows.dictionary.operations.children.steps.validateChildrenInput | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.dictionary_id_format | feature.flows.dictionary.operations.delete.steps.validateDictionaryId, feature.flows.dictionary.operations.get.steps.validateDictionaryId, feature.flows.dictionary.operations.update.steps.validateDictionaryInput | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.dictionary_code_format | feature.flows.dictionary.operations.get_by_code.steps.validateDictionaryCode | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.dictionary_input_format | feature.flows.dictionary.operations.create.steps.validateDictionaryInput | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.dictionary_update_format | feature.flows.dictionary.operations.update.steps.validateDictionaryInput | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.status_input_format | feature.flows.dictionary.operations.set_status.steps.validateStatus | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.move_target_format | feature.flows.dictionary.operations.move.steps.validateMoveTarget | 0 | 0 | 0 |
| feature.flows | feature.flows.dictionary.rules.import_input_format | feature.flows.dictionary.operations.import.steps.validateImportInput | 0 | 0 | 0 |
