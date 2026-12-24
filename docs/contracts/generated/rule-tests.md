# 规则 → 测试映射

> 自动生成；运行 `make gen-rule-tests`。`asserted` 是测试里对 rule ID 的字面断言次数；`dynamic` 是表驱动测试文件中的动态断言引用（每文件计 1）；两者都为 0 表示没有可追溯覆盖。view.flows 规则是软约束索引，`links` 列是引用它的 operation；其他规则的 `links` 列是 checker rule ID。view.flows 不参与零覆盖门禁。

| type | rule | links | asserted | dynamic |
|---|---|---|---|---|
| meta.styles | style-registry | style-registry | 1 | 0 |
| meta.styles | style-primitives | style-primitives | 1 | 0 |
| meta.styles | style-semantics | style-semantics, style-theme | 4 | 0 |
| meta.styles | style-brand | style-brand | 1 | 0 |
| meta.styles | style-vocabularies | style-vocabularies | 4 | 0 |
| meta.styles | style-ref | style-ref | 5 | 0 |
| meta.styles | style-theme | style-theme | 3 | 0 |
| meta.styles | style-recipe | style-recipe | 4 | 0 |
| meta.styles | style-variant | style-variant | 3 | 0 |
| meta.styles | style-part | style-part | 1 | 0 |
| meta.styles | style-coverage | style-coverage | 1 | 0 |
| meta.styles | style-role-usage | style-role-usage | 2 | 0 |
| meta.styles | style-contrast | style-contrast | 2 | 0 |
| meta.styles | style-a11y | style-a11y | 1 | 0 |
| biz.crons | cron-structure | cron-structure | 2 | 2 |
| biz.crons | cron-service | cron-service, cron-structure, service-ref | 1 | 1 |
| biz.crons | cron-marker | cron-marker | 2 | 1 |
| biz.crons | cron-schedule | cron-schedule | 2 | 1 |
| biz.crons | cron-concurrency | cron-concurrency | 4 | 0 |
| biz.lifecycles | lifecycle-structure | lifecycle-structure | 1 | 1 |
| biz.lifecycles | lifecycle-exhaustive | lifecycle-exhaustive | 2 | 1 |
| biz.lifecycles | lifecycle-subject | lifecycle-subject | 2 | 1 |
| biz.lifecycles | lifecycle-enum-ref | lifecycle-enum-ref | 2 | 0 |
| biz.lifecycles | lifecycle-dimension | lifecycle-dimension | 1 | 1 |
| biz.lifecycles | lifecycle-enum-coverage | lifecycle-enum-coverage | 1 | 1 |
| biz.lifecycles | lifecycle-generated | lifecycle-generated | 2 | 0 |
| biz.lifecycles | lifecycle-requires | lifecycle-requires | 4 | 1 |
| biz.lifecycles | lifecycle-gates | lifecycle-gates | 2 | 1 |
| biz.lifecycles | lifecycle-anchors | lifecycle-anchors | 4 | 1 |
| biz.protocols.external | external-protocol | external-protocol | 5 | 0 |
| biz.protocols.external | external-protocol-ref | external-protocol-ref | 2 | 0 |
| biz.protocols.http | http-file | http-file | 1 | 1 |
| biz.protocols.http | http-status | http-status | 1 | 1 |
| biz.protocols.http | http-shape | http-shape | 3 | 1 |
| biz.protocols.http | http-body-types | http-body-types, http-headers | 1 | 1 |
| biz.protocols.http | http-version | http-version | 3 | 1 |
| biz.protocols.http | http-app-included | http-app-included | 1 | 0 |
| biz.protocols.http | http-mount | http-mount | 1 | 1 |
| biz.protocols.http | http-module | http-module | 1 | 1 |
| biz.protocols.http | http-path-params | http-path-params | 1 | 1 |
| biz.protocols.http | http-operation | http-operation, http-module | 2 | 1 |
| biz.protocols.http | http-client | http-client, owner-client | 2 | 1 |
| biz.protocols.http | http-consumer | http-consumer | 1 | 1 |
| biz.protocols.http | http-components | http-components | 1 | 1 |
| biz.protocols.http | http-security | http-security | 1 | 0 |
| biz.protocols.http | http-source-headers | http-source-headers, http-shape, routes-auth-header | 1 | 1 |
| biz.protocols.http | http-routing | http-routing | 2 | 0 |
| biz.protocols.http | http-service-type | http-service-type | 7 | 1 |
| biz.protocols.http | http-service-params | http-service-params | 5 | 1 |
| biz.protocols.http | http-service-return | http-service-return | 3 | 1 |
| biz.protocols.http | http-errors | http-errors | 2 | 2 |
| biz.queues | queue-payload-id | queue-payload-id | 3 | 1 |
| biz.queues | queue-ordering | queue-ordering | 3 | 1 |
| biz.queues | queue-concurrency | queue-concurrency | 1 | 1 |
| biz.queues | queue-structure | queue-structure | 6 | 1 |
| biz.queues | queue-service | queue-service | 3 | 2 |
| biz.queues | queue-timing | queue-timing | 2 | 1 |
| biz.queues | async-service | async-service | 1 | 1 |
| biz.routes | routes-coverage | routes-coverage | 2 | 0 |
| biz.routes | routes-version | routes-version | 1 | 0 |
| biz.routes | routes-access | routes-access | 1 | 1 |
| biz.routes | routes-auth-header | routes-auth-header | 1 | 0 |
| biz.routes | routes-deprecated | routes-deprecated | 3 | 0 |
| biz.services | service-used-by | service-used-by | 1 | 1 |
| biz.services | service-id | service-id | 1 | 1 |
| biz.services | service-signature | service-signature, service-output-value | 2 | 1 |
| biz.services | service-param-validation | service-param-validation | 3 | 0 |
| biz.services | service-schema | service-schema | 1 | 1 |
| biz.services | service-ref | service-ref, entity-validation-ref | 8 | 1 |
| biz.services | service-owner-write | service-owner-write | 1 | 1 |
| biz.services | service-query-module | service-query-module | 1 | 0 |
| biz.services | service-errors | service-errors | 3 | 0 |
| biz.services | service-query-lifecycle | service-query-lifecycle | 4 | 0 |
| biz.services | service-rule-ref | service-rule-ref | 1 | 0 |
| biz.services | service-rule-anchor | service-rule-anchor | 1 | 0 |
| biz.services | service-kind | service-kind | 7 | 2 |
| biz.services | service-page-schema | service-page-schema | 1 | 0 |
| biz.services | service-step-fields | service-step-fields | 0 | 1 |
| biz.services | service-step-target | service-step-target | 4 | 1 |
| biz.services | service-step-shape | service-step-shape | 0 | 1 |
| biz.services | service-when-shape | service-when-shape | 1 | 0 |
| biz.services | service-when-refs | service-when-refs | 1 | 0 |
| biz.services | service-goto | service-goto | 3 | 0 |
| biz.services | service-async | service-async | 3 | 1 |
| biz.services | service-cycle | service-cycle | 3 | 1 |
| biz.services | service-input-format | service-input-format | 2 | 0 |
| biz.services | service-input-ref | service-input-ref | 4 | 1 |
| biz.services | service-input-order | service-input-order | 2 | 1 |
| biz.services | service-input-type | service-input-type | 0 | 1 |
| biz.services | service-param-type | service-param-type | 1 | 0 |
| biz.services | service-input-nullable | service-input-nullable | 0 | 1 |
| biz.services | service-input-name | service-input-name | 0 | 1 |
| biz.services | service-input-required | service-input-required | 0 | 1 |
| biz.services | service-param-default | service-param-default | 0 | 1 |
| biz.services | service-output | service-output, service-output-type, service-output-nullable | 1 | 0 |
| biz.services | service-output-value | service-output-value | 1 | 0 |
| biz.services | service-chain | service-chain, service-merge | 4 | 0 |
| biz.services | service-merge | service-merge | 12 | 0 |
| biz.services | service-transaction | service-transaction | 1 | 1 |
| biz.services | service-mount | service-mount | 1 | 1 |
| data.entities | entity-base-file | entity-base-file | 1 | 1 |
| data.entities | entity-base-shape | entity-base-shape | 1 | 0 |
| data.entities | entity-base-only | entity-base-only | 0 | 1 |
| data.entities | entity-no-base-fields | entity-no-base-fields | 1 | 1 |
| data.entities | entity-base-field-first | entity-base-field-first | 1 | 0 |
| data.entities | entity-table-shape | entity-table-shape | 1 | 1 |
| data.entities | entity-table-covered | entity-table-covered | 0 | 1 |
| data.entities | entity-name | entity-name | 1 | 0 |
| data.entities | entity-field-name | entity-field-name | 1 | 0 |
| data.entities | entity-field-export | entity-field-export | 1 | 0 |
| data.entities | entity-name-unique | entity-name-unique | 0 | 1 |
| data.entities | entity-owner-module | entity-owner-module | 1 | 1 |
| data.entities | entity-key-order | entity-key-order | 0 | 1 |
| data.entities | entity-model-order | entity-model-order | 0 | 1 |
| data.entities | entity-id | entity-id | 1 | 1 |
| data.entities | entity-field-variant | entity-field-variant | 3 | 0 |
| data.entities | entity-field-source | entity-field-source | 1 | 0 |
| data.entities | entity-field-type | entity-field-type | 2 | 0 |
| data.entities | entity-field-column | entity-field-column | 1 | 1 |
| data.entities | entity-field-sensitive | entity-field-sensitive | 2 | 0 |
| data.entities | entity-field-json-name | entity-field-json-name | 1 | 0 |
| data.entities | entity-relation-type | entity-relation-type | 1 | 1 |
| data.entities | entity-relation-target | entity-relation-target | 1 | 1 |
| data.entities | entity-relation-via | entity-relation-via | 1 | 0 |
| data.entities | entity-relation-cardinality | entity-relation-cardinality | 1 | 1 |
| data.entities | entity-validation | entity-validation | 1 | 0 |
| data.entities | entity-error-owner | entity-error-owner | 1 | 0 |
| data.entities | entity-validation-ref | entity-validation-ref | 2 | 0 |
| data.entities | entity-validation-used-by | entity-validation-used-by | 2 | 0 |
| data.entities | entity-used-by | entity-used-by | 2 | 0 |
| data.entities | entity-included-by | entity-included-by | 1 | 1 |
| data.entities | entity-relation-arity | entity-relation-arity | 1 | 0 |
| data.entities | entity-do-not-specific | entity-do-not-specific | 1 | 1 |
| data.enums | enum-key-order | enum-key-order | 1 | 0 |
| data.enums | enum-id | enum-id | 0 | 1 |
| data.enums | enum-values-unique | enum-values-unique | 0 | 1 |
| data.enums | enum-code-unique | enum-code-unique | 1 | 0 |
| data.enums | enum-used-by | enum-used-by | 3 | 0 |
| data.enums | enum-owner-module | enum-owner-module | 1 | 0 |
| data.enums | enum-do-not-specific | enum-do-not-specific | 3 | 0 |
| data.enums | enum-error-owner | enum-error-owner | 1 | 0 |
| data.queries | query-key-order | query-key-order | 0 | 1 |
| data.queries | query-name-unique | query-name-unique | 1 | 1 |
| data.queries | query-shape | query-shape | 1 | 0 |
| data.queries | query-table-shape | query-table-shape | 1 | 0 |
| data.queries | query-table-kind | query-table-kind | 2 | 0 |
| data.queries | query-table-derived | query-table-derived | 1 | 0 |
| data.queries | query-crud-scope | query-crud-scope | 5 | 0 |
| data.queries | query-crud-storage | query-crud-storage | 2 | 0 |
| data.queries | query-crud-services | query-crud-services | 2 | 0 |
| data.queries | query-crud-coverage | query-crud-coverage | 2 | 0 |
| data.queries | query-params | query-params | 1 | 1 |
| data.queries | query-pagination | query-pagination | 1 | 1 |
| data.queries | query-returns | query-returns | 1 | 0 |
| data.queries | query-return-columns | query-return-columns | 1 | 1 |
| data.queries | query-sensitive-columns | query-sensitive-columns | 5 | 0 |
| data.queries | query-errors | query-errors | 1 | 1 |
| data.queries | query-error-sources | query-error-sources | 2 | 0 |
| data.queries | query-error-owner | query-error-owner | 1 | 0 |
| data.queries | query-table-references | query-table-references | 1 | 0 |
| data.queries | query-table-redundancy | query-table-redundancy | 1 | 0 |
| data.queries | query-index-ref | query-index-ref | 1 | 0 |
| data.queries | query-index-used-by | query-index-used-by | 1 | 1 |
| data.queries | query-cache-ref | query-cache-ref | 1 | 0 |
| data.queries | query-cache-keys | query-cache-keys | 1 | 0 |
| data.queries | query-cache-coverage | query-cache-coverage | 2 | 0 |
| data.queries | query-archive-ref | query-archive-ref | 1 | 1 |
| data.queries | query-archive-used-by | query-archive-used-by | 1 | 1 |
| data.queries | query-archive-read-coverage | query-archive-read-coverage | 1 | 0 |
| data.queries | query-constraint-coverage | query-constraint-coverage | 1 | 0 |
| data.queries | query-used-by | query-used-by | 1 | 1 |
| data.queries | query-entity-ref | query-entity-ref | 1 | 0 |
| data.queries | query-do-not-specific | query-do-not-specific | 1 | 1 |
| data.storage | storage-registry | storage-registry | 2 | 0 |
| data.storage | storage-id-generation | storage-id-generation | 1 | 0 |
| data.storage | storage-entry-fields | storage-entry-fields | 1 | 1 |
| data.storage | storage-cache-fields | storage-cache-fields | 1 | 0 |
| data.storage | storage-archive-fields | storage-archive-fields | 2 | 1 |
| data.storage | storage-cache-prefix | storage-cache-prefix | 2 | 1 |
| data.storage | storage-entry-description | storage-entry-description | 1 | 0 |
| data.storage | storage-cache-key | storage-cache-key | 1 | 0 |
| data.storage | storage-cache-used-by | storage-cache-used-by | 1 | 1 |
| data.storage | storage-engine | storage-engine | 1 | 0 |
| data.storage | storage-object-engine | storage-object-engine | 2 | 1 |
| data.storage | storage-object-fields | storage-object-fields | 1 | 0 |
| data.storage | storage-object-registry | storage-object-registry | 1 | 0 |
| data.storage | storage-object-policy | storage-object-policy | 1 | 0 |
| data.storage | storage-retention | storage-retention | 1 | 0 |
| data.storage | storage-duration | storage-duration | 1 | 0 |
| data.storage | storage-ttl-bound | storage-ttl-bound | 1 | 1 |
| data.storage | storage-archive-source | storage-archive-source | 1 | 0 |
| data.storage | storage-archive-ref | storage-archive-ref | 1 | 0 |
| data.tables | table-key-order | table-key-order | 0 | 1 |
| data.tables | base-file | base-file | 2 | 0 |
| data.tables | base-columns | base-columns | 1 | 0 |
| data.tables | base-only | base-only | 2 | 0 |
| data.tables | extends-ref | extends-ref | 1 | 0 |
| data.tables | extends-conflict | extends-conflict | 3 | 0 |
| data.tables | no-base-columns | no-base-columns | 3 | 0 |
| data.tables | column-type | column-type | 1 | 0 |
| data.tables | family-params | family-params | 3 | 1 |
| data.tables | family-length | family-length | 0 | 1 |
| data.tables | family-range | family-range | 1 | 1 |
| data.tables | family-decimal | family-decimal | 1 | 1 |
| data.tables | column-type-supported | column-type-supported | 3 | 1 |
| data.tables | index-live-only | index-live-only | 1 | 0 |
| data.tables | constraint-fields | constraint-fields | 1 | 0 |
| data.tables | constraint-columns | constraint-columns | 1 | 0 |
| data.tables | index-on-violation | index-on-violation | 1 | 0 |
| data.tables | table-error-owner | table-error-owner | 1 | 0 |
| data.tables | constraint-ref | constraint-ref | 2 | 0 |
| data.tables | constraint-used-by | constraint-used-by | 1 | 0 |
| data.tables | table-queries-generated | table-queries-generated | 1 | 1 |
| data.tables | table-queries-single-file | table-queries-single-file | 1 | 0 |
| data.tables | table-entities | table-entities | 1 | 0 |
| data.tables | table-referenced-by | table-referenced-by | 2 | 1 |
| data.tables | owner-write | owner-write | 1 | 0 |
| data.tables | physical-name-unique | physical-name-unique | 1 | 1 |
| data.tables | index-definition | index-definition | 1 | 0 |
| data.tables | index-used-by-ref | index-used-by-ref | 1 | 1 |
| data.tables | index-name-unique | index-name-unique | 1 | 0 |
| data.tables | redundant-group | redundant-group | 2 | 0 |
| data.tables | redundant-ref | redundant-ref | 3 | 0 |
| data.tables | reference-target | reference-target | 3 | 0 |
| data.tables | reference-group | reference-group | 1 | 0 |
| data.tables | reference-on-delete | reference-on-delete | 1 | 0 |
| data.tables | reference-join | reference-join | 1 | 0 |
| data.tables | default-type | default-type | 2 | 0 |
| data.tables | default-vs-default-sql | default-vs-default-sql | 1 | 0 |
| data.tables | physical-primary-key | physical-primary-key | 1 | 0 |
| data.tables | do-not-specific | do-not-specific | 1 | 0 |
| plug.access | access-audit | access-audit | 6 | 2 |
| plug.access | access-coverage | access-coverage | 3 | 1 |
| plug.access | access-audit-policy | access-audit-policy | 4 | 1 |
| plug.access | access-audit-storage | access-audit-storage | 2 | 2 |
| plug.access | audit-policy | audit-policy | 1 | 2 |
| plug.access | access-record-wiring | access-record-wiring | 1 | 0 |
| plug.access | access-limit | access-limit | 0 | 1 |
| plug.access | access-auth | access-auth | 3 | 1 |
| plug.access | access-rate-limit-policy | access-rate-limit-policy | 2 | 1 |
| plug.architecture | architecture-tree | architecture-tree | 9 | 0 |
| plug.architecture | architecture-ignore | architecture-ignore | 1 | 0 |
| plug.architecture | architecture-growth | architecture-growth | 5 | 0 |
| plug.architecture | architecture-derived | architecture-derived | 2 | 0 |
| plug.architecture | architecture-public | architecture-public | 3 | 0 |
| plug.architecture | architecture-relation | architecture-relation | 2 | 0 |
| plug.architecture | architecture-dependency | architecture-dependency | 2 | 0 |
| plug.architecture | architecture-boundary | architecture-boundary | 3 | 0 |
| plug.configs | config-unique | config-unique | 1 | 0 |
| plug.configs | config-single-source | config-single-source | 1 | 0 |
| plug.configs | config-secret | config-secret | 3 | 0 |
| plug.configs | config-cross | config-cross | 4 | 1 |
| plug.configs | config-value | config-value | 1 | 0 |
| plug.configs | config-env-enums | config-env-enums | 2 | 0 |
| plug.configs | config-refs | config-refs | 1 | 0 |
| plug.env | environment-shape | environment-shape | 1 | 0 |
| plug.errors | error-file-placement | error-file-placement | 2 | 0 |
| plug.errors | error-file-registry | error-file-registry | 1 | 0 |
| plug.errors | error-owner-module | error-owner-module | 1 | 0 |
| plug.errors | error-entry-variant | error-entry-variant | 3 | 0 |
| plug.errors | error-i18n-derivation | error-i18n-derivation | 1 | 0 |
| plug.errors | error-i18n-catalog | error-i18n-catalog | 2 | 0 |
| plug.errors | error-entry-no-cjk | error-entry-no-cjk | 3 | 1 |
| plug.errors | error-i18n-locale | error-i18n-locale | 1 | 0 |
| plug.errors | error-used-by | error-used-by | 1 | 0 |
| plug.errors | error-kind | error-kind | 2 | 1 |
| plug.errors | error-ref-owner | error-ref-owner | 1 | 1 |
| plug.i18n | i18n-file-placement | i18n-file-placement | 1 | 1 |
| plug.i18n | i18n-file-registry | i18n-file-registry | 1 | 1 |
| plug.i18n | i18n-owner-module | i18n-owner-module | 1 | 1 |
| plug.i18n | i18n-refs | i18n-refs | 4 | 2 |
| plug.i18n | i18n-catalog | i18n-catalog | 0 | 1 |
| plug.i18n | i18n-used-by | i18n-used-by | 2 | 1 |
| plug.i18n | i18n-ref-owner | i18n-ref-owner | 1 | 1 |
| plug.i18n | i18n-formats | i18n-formats | 3 | 1 |
| plug.inits | inits-structure | inits-structure | 5 | 1 |
| plug.inits | inits-refs | inits-refs | 3 | 0 |
| plug.inits | inits-client | inits-client | 2 | 0 |
| plug.inits | inits-params | inits-params | 7 | 1 |
| plug.logs | log-field-groups | log-field-groups | 1 | 0 |
| plug.protocol.http.request | http-headers | http-headers, http-shape, routes-auth-header | 9 | 2 |
| plug.protocol.http.response | http-response-statuses | http-response-statuses | 1 | 0 |
| plug.protocol.http.response | http-error-codes | http-error-codes | 1 | 1 |
| plug.protocol.http.response | http-pagination | http-pagination | 1 | 0 |
| plug.quality | quality-refs | quality-refs | 1 | 0 |
| plug.quality | quality-ci | quality-ci | 1 | 0 |
| plug.rbac | permission-code-shape | permission-code-shape | 1 | 0 |
| plug.rbac | permission-used-count | permission-used-count | 1 | 1 |
| plug.rbac | permission-catalog | permission-catalog | 3 | 0 |
| plug.rbac | permission-requirement-sync | permission-requirement-sync | 9 | 1 |
| plug.rbac | permission-middleware | permission-middleware | 2 | 0 |
| plug.registry | client-module-binding | client-module-binding | 5 | 0 |
| plug.registry | client-binding | client-binding | 1 | 0 |
| plug.registry | client-inventory | client-inventory | 1 | 0 |
| plug.registry | module-inventory | module-inventory | 1 | 0 |
| plug.registry | owner-client | owner-client | 1 | 0 |
| plug.versions | versions-toolchain | versions-toolchain | 5 | 0 |
| plug.versions | versions-tool | versions-tool | 5 | 0 |
| plug.versions | versions-image | versions-image | 6 | 0 |
| plug.versions | versions-service | versions-service | 4 | 0 |
| plug.versions | versions-third-party | versions-third-party | 4 | 0 |
| plug.versions | versions-spec | versions-spec | 2 | 0 |
| plug.versions | versions-library | versions-library | 2 | 0 |
| view.flows | flow-structure | flow-structure, schema.unique, schema.range | 0 | 0 |
| view.flows | flow-param-validation | flow-param-validation | 1 | 0 |
| view.flows | flow-info | flow-info | 6 | 0 |
| view.flows | flow-operation-steps | flow-operation-steps | 0 | 0 |
| view.flows | flow-step-io | flow-step-io, flow-step-protocol | 0 | 0 |
| view.flows | flow-step-protocol | flow-step-protocol | 0 | 1 |
| view.flows | flow-step-operation | flow-step-operation | 3 | 0 |
| view.flows | flow-step-when | flow-step-when | 0 | 0 |
| view.flows | flow-step-goto | flow-step-goto | 1 | 0 |
| view.flows | flow-operation-io | flow-operation-io, schema.type | 1 | 0 |
| view.flows | flow-operation-rules | flow-operation-rules | 1 | 0 |
| view.flows | flow-rule-usage | flow-rule-usage | 0 | 0 |
| view.flows | flow-rule-anchor | flow-rule-anchor | 0 | 0 |
| view.flows | flow-operation-used-by | flow-operation-used-by | 1 | 0 |
| view.flows | flow-step-errors | flow-step-errors | 5 | 0 |
| view.flows | flow-refs | flow-refs | 0 | 0 |
| view.flows | flow-data-boundary | flow-data-boundary | 0 | 0 |
| view.iframes | iframe-structure | iframe-structure | 2 | 1 |
| view.pages | page-structure | page-structure, schema.unique, schema.range | 2 | 2 |
| view.pages | page-copy | page-copy | 0 | 1 |
| view.pages | page-widget-registry | page-widget-registry | 1 | 0 |
| view.pages | page-widget-renderer | page-widget-renderer | 1 | 0 |
| view.pages | widget-render-interface | widget-render-interface | 3 | 0 |
| view.pages | page-widget-ref | page-widget-ref | 2 | 1 |
| view.pages | page-widget-binds | page-widget-binds | 9 | 1 |
| view.pages | page-widget-binding | page-widget-binding | 2 | 1 |
| view.pages | page-field-binding | page-field-binding | 0 | 1 |
| view.pages | page-action-steps | page-action-steps | 2 | 0 |
| view.pages | page-action-call | page-action-call | 0 | 1 |
| view.pages | page-returns | page-returns | 0 | 1 |
| view.pages | page-topics | page-topics, schema.unique | 0 | 1 |
| view.pages | page-action-effects | page-action-effects | 1 | 0 |
| view.pages | page-params | page-params | 0 | 1 |
| view.pages | page-protocol | page-protocol | 1 | 0 |
| view.pages | page-refs | page-refs | 3 | 2 |
| view.pages | page-lifecycle | page-lifecycle | 4 | 2 |
| view.pages | page-field-refs | page-field-refs | 0 | 1 |
| view.pages | page-field-sensitivity | page-field-sensitivity | 2 | 0 |
| view.popups | popup-structure | popup-structure | 2 | 0 |
| view.routes | route-structure | route-structure, schema.range | 6 | 2 |
| view.routes | route-redirect | route-redirect, route-structure | 1 | 0 |
| view.topics | topic-structure | topic-structure, schema.range, schema.pattern | 2 | 2 |
| view.widgets | widget-usage-coverage | widget-usage-coverage | 2 | 0 |
| view.flows | view.flows.account.rules.number_format | view.flows.account.operations.create.steps.create, view.flows.account.operations.create.steps.validateForm | 0 | 0 |
| view.flows | view.flows.account.rules.number_unique | view.flows.account.operations.create.steps.validate | 0 | 0 |
| view.flows | view.flows.account.rules.nickname_length | view.flows.account.operations.create.steps.validate, view.flows.account.operations.create.steps.validateForm, view.flows.account.operations.update.steps.validate, view.flows.account.operations.update.steps.validateForm | 0 | 0 |
| view.flows | view.flows.account.rules.self_only | view.flows.account.operations.update.steps.authorize, view.flows.account.operations.update.steps.update, view.flows.account.operations.view.steps.authorize, view.flows.account.operations.view.steps.read | 0 | 0 |
| view.flows | view.flows.account.rules.deleted_cannot_modify | view.flows.account.operations.delete.steps.delete, view.flows.account.operations.update.steps.authorize | 0 | 0 |
| view.flows | view.flows.account.rules.delete_revokes_auth | view.flows.account.operations.delete.steps.delete | 0 | 0 |
| view.flows | view.flows.account.rules.deleted_status_consistent | view.flows.account.operations.delete.steps.delete | 0 | 0 |
| view.flows | view.flows.account.rules.activate_requires_pending_or_suspended | view.flows.account.operations.activate.steps.activate, view.flows.account.operations.activate.steps.guard | 0 | 0 |
| view.flows | view.flows.account.rules.suspend_requires_active | view.flows.account.operations.suspend.steps.guard, view.flows.account.operations.suspend.steps.suspend | 0 | 0 |
| view.flows | view.flows.account.rules.visible_only | view.flows.account.operations.browse.steps.list | 0 | 0 |
| view.flows | view.flows.account.rules.filter_format | view.flows.account.operations.browse.steps.validateFilters | 0 | 0 |
| view.flows | view.flows.account.rules.user_id_optional | view.flows.account.operations.create.steps.chooseUser | 0 | 0 |
| view.flows | view.flows.account.rules.account_id_format | view.flows.account.operations.activate.steps.validateAccountId, view.flows.account.operations.create.steps.validateUser, view.flows.account.operations.delete.steps.validateAccountId, view.flows.account.operations.suspend.steps.validateAccountId, view.flows.account.operations.update.steps.validateForm, view.flows.account.operations.view.steps.validateId | 0 | 0 |
| view.flows | view.flows.attachment.rules.owner_table_format | view.flows.attachment.operations.createUpload.steps.create, view.flows.attachment.operations.createUpload.steps.validate | 0 | 0 |
| view.flows | view.flows.attachment.rules.purpose_format | view.flows.attachment.operations.createUpload.steps.validate | 0 | 0 |
| view.flows | view.flows.attachment.rules.size_non_negative | view.flows.attachment.operations.createUpload.steps.validate | 0 | 0 |
| view.flows | view.flows.attachment.rules.sha256_format | view.flows.attachment.operations.createUpload.steps.validate | 0 | 0 |
| view.flows | view.flows.attachment.rules.visible_only | view.flows.attachment.operations.complete.steps.load, view.flows.attachment.operations.delete.steps.delete, view.flows.attachment.operations.download.steps.download, view.flows.attachment.operations.fail.steps.fail, view.flows.attachment.operations.get.steps.get, view.flows.attachment.operations.list.steps.list | 0 | 0 |
| view.flows | view.flows.attachment.rules.complete_requires_uploading | view.flows.attachment.operations.complete.steps.complete | 0 | 0 |
| view.flows | view.flows.attachment.rules.download_requires_available | view.flows.attachment.operations.download.steps.download | 0 | 0 |
| view.flows | view.flows.attachment.rules.fail_requires_uploading | view.flows.attachment.operations.fail.steps.fail | 0 | 0 |
| view.flows | view.flows.attachment.rules.attachment_filter_format | view.flows.attachment.operations.list.steps.validateAttachmentFilter | 0 | 0 |
| view.flows | view.flows.attachment.rules.attachment_id_format | view.flows.attachment.operations.complete.steps.load, view.flows.attachment.operations.complete.steps.validateAttachmentId, view.flows.attachment.operations.delete.steps.validateAttachmentId, view.flows.attachment.operations.download.steps.validateAttachmentId, view.flows.attachment.operations.fail.steps.validateAttachmentId, view.flows.attachment.operations.get.steps.validateAttachmentId | 0 | 0 |
| view.flows | view.flows.attachment.rules.upload_metadata_format | view.flows.attachment.operations.complete.steps.complete, view.flows.attachment.operations.createUpload.steps.validateUploadMetadata | 0 | 0 |
| view.flows | view.flows.auth.rules.session_token_from_local | view.flows.auth.operations.profile.steps.readAccessToken | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_one_time | view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_expiry | view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_attempts | view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_auth_binding | view.flows.auth.operations.sendCode.steps.validate, view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.auth_login_requires_verified | view.flows.auth.operations.login.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.auth_login_rejects_pending_account | view.flows.auth.operations.login.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.auth_login_rejects_suspended_account | view.flows.auth.operations.login.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.auth_login_rejects_deleted_account | view.flows.auth.operations.login.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.auth_binding_rejects_suspended_account | view.flows.auth.operations.bindEmail.steps.bind, view.flows.auth.operations.bindEmail.steps.validate, view.flows.auth.operations.bindPassword.steps.validate, view.flows.auth.operations.bindPhone.steps.bind, view.flows.auth.operations.bindPhone.steps.validate, view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.auth_binding_rejects_deleted_account | view.flows.account.operations.delete.steps.delete, view.flows.auth.operations.bindEmail.steps.validate, view.flows.auth.operations.bindPassword.steps.validate, view.flows.auth.operations.bindPhone.steps.validate, view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.auth_token_requires_active_account | view.flows.auth.operations.login.steps.login, view.flows.auth.operations.profile.steps.verify, view.flows.auth.operations.refresh.steps.guard | 0 | 0 |
| view.flows | view.flows.auth.rules.refresh_reuse_detection | view.flows.auth.operations.refresh.steps.refresh | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_purpose_status | view.flows.auth.operations.sendCode.steps.validate, view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_auth_change | view.flows.auth.operations.bindEmail.steps.validate, view.flows.auth.operations.bindPassword.steps.bind, view.flows.auth.operations.bindPhone.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_resend | view.flows.auth.operations.sendCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_target_normalization | view.flows.auth.operations.sendCode.steps.normalize, view.flows.auth.operations.sendCode.steps.send, view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_no_enumeration | view.flows.auth.operations.sendCode.steps.validate, view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_account_active | view.flows.auth.operations.sendCode.steps.validate, view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_register_account | view.flows.auth.operations.sendCode.steps.validate, view.flows.auth.operations.verifyCode.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_success_sets_verified | view.flows.auth.operations.verifyCode.steps.verify | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_action_recorded | view.flows.auth.operations.verifyCode.steps.verify | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_action_append_only | view.flows.auth.operations.verifyCode.steps.verify | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_consumed_consistent | view.flows.auth.operations.verifyCode.steps.verify | 0 | 0 |
| view.flows | view.flows.auth.rules.login_lockout | view.flows.auth.operations.login.steps.validate | 0 | 0 |
| view.flows | view.flows.auth.rules.password_strength | view.flows.auth.operations.bindPassword.steps.validate, view.flows.auth.operations.bindPassword.steps.validatePassword | 0 | 0 |
| view.flows | view.flows.auth.rules.logout_revokes_refresh | view.flows.auth.operations.logout.steps.logout | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_target_format | view.flows.auth.operations.sendCode.steps.validateTarget | 0 | 0 |
| view.flows | view.flows.auth.rules.verification_code_format | view.flows.auth.operations.verifyCode.steps.validateCode | 0 | 0 |
| view.flows | view.flows.auth.rules.login_form_required | view.flows.auth.operations.login.steps.validateLoginForm | 0 | 0 |
| view.flows | view.flows.auth.rules.phone_format | view.flows.auth.operations.bindPhone.steps.validatePhone | 0 | 0 |
| view.flows | view.flows.auth.rules.email_format | view.flows.auth.operations.bindEmail.steps.validateEmail, view.flows.auth.operations.login.steps.login | 0 | 0 |
| view.flows | view.flows.dictionary.rules.code_format | view.flows.dictionary.operations.create.steps.create, view.flows.dictionary.operations.create.steps.validate | 0 | 0 |
| view.flows | view.flows.dictionary.rules.name_length | view.flows.dictionary.operations.create.steps.validate, view.flows.dictionary.operations.update.steps.update, view.flows.dictionary.operations.update.steps.validate | 0 | 0 |
| view.flows | view.flows.dictionary.rules.color_format | view.flows.dictionary.operations.create.steps.validate, view.flows.dictionary.operations.update.steps.validate | 0 | 0 |
| view.flows | view.flows.dictionary.rules.visible_only | view.flows.dictionary.operations.children.steps.children, view.flows.dictionary.operations.delete.steps.delete, view.flows.dictionary.operations.get.steps.get, view.flows.dictionary.operations.getByCode.steps.get, view.flows.dictionary.operations.list.steps.list, view.flows.dictionary.operations.move.steps.move, view.flows.dictionary.operations.setStatus.steps.setStatus, view.flows.dictionary.operations.update.steps.validate | 0 | 0 |
| view.flows | view.flows.dictionary.rules.move_acyclic | view.flows.dictionary.operations.move.steps.move | 0 | 0 |
| view.flows | view.flows.dictionary.rules.status_transition | view.flows.dictionary.operations.setStatus.steps.setStatus | 0 | 0 |
| view.flows | view.flows.dictionary.rules.delete_has_children | view.flows.dictionary.operations.delete.steps.delete | 0 | 0 |
| view.flows | view.flows.dictionary.rules.import_codes_unique | view.flows.dictionary.operations.import.steps.import | 0 | 0 |
| view.flows | view.flows.dictionary.rules.paging_format | view.flows.dictionary.operations.list.steps.validatePaging | 0 | 0 |
| view.flows | view.flows.dictionary.rules.children_input_format | view.flows.dictionary.operations.children.steps.validateChildrenInput | 0 | 0 |
| view.flows | view.flows.dictionary.rules.dictionary_id_format | view.flows.dictionary.operations.delete.steps.validateDictionaryId, view.flows.dictionary.operations.get.steps.validateDictionaryId, view.flows.dictionary.operations.update.steps.validateDictionaryInput | 0 | 0 |
| view.flows | view.flows.dictionary.rules.dictionary_code_format | view.flows.dictionary.operations.getByCode.steps.validateDictionaryCode | 0 | 0 |
| view.flows | view.flows.dictionary.rules.dictionary_input_format | view.flows.dictionary.operations.create.steps.validateDictionaryInput | 0 | 0 |
| view.flows | view.flows.dictionary.rules.dictionary_update_format | view.flows.dictionary.operations.update.steps.validateDictionaryInput | 0 | 0 |
| view.flows | view.flows.dictionary.rules.status_input_format | view.flows.dictionary.operations.setStatus.steps.validateStatus | 0 | 0 |
| view.flows | view.flows.dictionary.rules.move_target_format | view.flows.dictionary.operations.move.steps.validateMoveTarget | 0 | 0 |
| view.flows | view.flows.dictionary.rules.import_input_format | view.flows.dictionary.operations.import.steps.validateImportInput | 0 | 0 |
