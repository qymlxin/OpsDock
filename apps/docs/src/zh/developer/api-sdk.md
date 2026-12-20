# OpenAPI 3.1.1、TypeScript SDK 与代码生成工作流

OpsDock 坚持**契约先行与零漂移（Contract-First Zero-Drift）**：`api/openapi.yaml`（OpenAPI 3.1.1）是 Web、桌面端与移动端唯一接口事实源。

## 重新生成 TypeScript SDK（`@opsdock/sdk`）

每次新增或调整 HTTP 接口后，按如下顺序同步契约并校验零漂移：

```bash
# 1. 先更新 api/openapi.yaml
# 2. 生成 packages/sdk/src/schema.d.ts
pnpm sdk:generate

# 3. 一键全量校验 sqlc、OpenAPI SDK、Go、前端与 Rust 桌面壳
./scripts/check-codegen.sh
```

## 使用 `@opsdock/sdk`

```ts
import { OpsDockClient } from "@opsdock/sdk";

const client = new OpsDockClient({
  baseUrl: "https://opsdock.example.com",
  getToken: () => myToken,
});

// 解析当前分级版本与 Casbin 权限融合后的能力集合
const caps = await client.getCapabilities();
console.log(caps.edition, caps.features, caps.actions);

// 动态切换分级或覆写单个功能开关（需 admin.edition.write）
await client.switchEdition("team", "开启团队审批流");
await client.setFeatureOverride("cloudops.center", "enabled", "多云 FinOps 试点");

// 可视化 RBAC 绑定与实时权限校验
await client.createRBACBinding({
  subject: "alice",
  roleId: "release_manager",
  targetId: "T-DEMO-A",
});
const decision = await client.checkRBACPermission({
  subject: "alice",
  targetId: "T-DEMO-A",
  action: "release.submit",
});
```

## 跨端核心库（`@opsdock/client-core`）

- `ConnectionEpochGuard`：跨实例切换时自动丢弃旧实例迟到响应（`ARC-15`）。
- `parseSchemaForm` / `mergePreservingUnknown`：JSON Schema 2020-12 表单渲染与未知必填控件只读降级（`ARC-34`）。
- `t(locale, key)` 与 `MESSAGES`：中英双语词典，单元测试强制 100% 键对等。
