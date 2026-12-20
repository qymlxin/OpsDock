> **语言**: [English](0002-ui-prototype-first.md) | **简体中文**

# ADR-0002：UI 原型先行与设计归档原则

- **状态**：已采纳（Accepted）
- **日期**：2026-12-20
- **关联文档**：[`docs/development-principles.md`](../development-principles.md)、[`docs/design/prototypes/README.md`](../design/prototypes/README.md)

## 背景

OpsDock 面向高安全运维场景，覆盖 Web 工作台（P0/P1）、Desktop Tauri 2 桌面端与 Mobile React Native 移动端。若直接进入编码而不先做原型推演，容易出现以下问题：

1. 高危操作（生产环境发布、单目标回退、SQL 变更、应急破窗）缺乏清晰的视觉警示与操作摩擦，增加误操作风险；
2. 能力门控（`/api/v1/capabilities`）与降级状态（未知 Schema 控件只读降级、移动端断网只读、跨实例 Epoch 隔离）容易被遗漏；
3. 三端信息架构与交互规范漂移，返工成本高。

## 决策

确立 **UI 原型先行（UI Prototype-First）** 为强制研发门禁：

1. 任何新增 UI 页面、主流程交互调整或新客户端模块，必须在编写正式前端/客户端代码前，先在 `docs/design/prototypes/` 目录产出可交互 HTML 原型并形成永久归档。
2. 原型必须经过合理性验证，并将结论记录在 `docs/design/prototypes/rationality-review.md`，至少核对 5 个维度：
   - 信息层级与运维工程密度
   - 高风险操作防误操作摩擦
   - 插件/权限能力门控显隐
   - 异常态、未知 Schema 只读降级与离线态安全
   - Web / Desktop / Mobile 三端契约一致性
3. 已完成的 Web P0/P1、Desktop、Mobile 页面已全部补齐高保真交互原型并归档至 `docs/design/prototypes/`。

## 后果

- **正面**：在编码前即可直观发现交互与安全边界缺陷；新协作者与 AI 助手可直接参照归档原型保持视觉与安全语义统一。
- **约束**：新增 UI 需求需额外投入少量原型设计与评审步骤，作为换取零返工与高安全性的必要成本。
