# 不可变物料、差异预检与安全发布回退

OpsDock 将碎片化的部署脚本统一为确定性、可审计的发布契约，已完整通过全部 **12 项官方契约向量（`D01`–`D12`）**。

## 一、统一物料抽象模型

- **MaterialType 与 JSON Schema 2020-12**：内置 `artifact.oci`、`config.yaml`、`template.kubernetes`、`template.docker`、`db.migration`、`ai.tensorrt` 等类型，支持通过插件零内核改动扩展新类型。
- **不可变版本（MaterialVersion）**：版本一经登记即锁定内容与 `sha256:` 摘要，严禁覆盖（`409 VERSION_CONFLICT`），已被发布引用的版本受 `material_version_refs` 引用保护禁止误删。
- **未知控件只读降级（`ARC-34`）**：若旧版客户端遇到未知必填 Schema 控件，表单自动降级为只读并阻断保存，同时完整保留未触碰字段。

## 二、冻结发布计划与 `planDigest`

从 `ReleaseBundle` 生成 `ReleasePlan` 时，服务端执行完整 7 步预检：

1. 为每个目标展开 `EffectiveBinding`（公共绑定 + 目标专属覆盖，如 `T-DEMO-A → prod-a-v9`、`T-DEMO-B → prod-b-v6`）。
2. 计算 `changedRoles`、依赖 DAG 执行序、跨架构兼容校验（如 ARM64/AMD64 拦截）以及不可逆步骤披露（如 `db.migration`）。
3. 冻结确定性 SHA-256 **`planDigest`**，覆盖版本、覆盖项、模板、批次顺序、目标 `bindingRevision` 与审批策略。

::: danger 审批摘要防篡改守卫
一旦修改物料版本、目标覆盖、批次顺序或目标修订，`planDigest` 立即变化；尝试使用旧审批继续发布会直接返回 `APPROVAL_STALE`，且服务端严格禁止申请人自批。
:::

## 三、分批执行、故障隔离与单目标回退

- **批次隔离**：首批（如 `T-DEMO-A`）注入失败或健康门禁不通过时立即暂停，第二批（`T-DEMO-B`）保持 `pending` 零影响。
- **精准单目标回退**：仅对受影响目标回退至基线版本，并实时记录实际生效版本与完整事件时间线。
- **`RESULT_UNKNOWN` 零自动重放**：外部非幂等调用状态未知时强暂停待人工对账，杜绝盲目重放造成数据破坏。
