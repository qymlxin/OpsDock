# OpsDock Mobile App (`@opsdock/mobile`)

共享 `@opsdock/sdk` 与 `@opsdock/client-core` 的移动端工程（Expo / React Native 规范，支持 Android 优先与 iOS 同源构建）。

## 平台验证状态（如实标注）

- **核心业务控制器与安全契约测试（Vitest + TypeScript strict）**：已验证 PASS（`pnpm --filter @opsdock/mobile typecheck && pnpm --filter @opsdock/mobile test`）。
  - 覆盖 ARC-16：禁用手机回环地址、离线只读缓存（带 `lastUpdatedAt`）、离线阻断写入且重连零自动提交、前台恢复与撤权立即清会话。
  - 覆盖 ARC-36：未知专用组件只读降级并禁用保存。
- **Android 实机/模拟器联调**：待在已启动 AVD 模拟器或真机上运行完整 React Native 原生打包验收（本机已安装 Android SDK，未启动 AVD）。
- **iOS 构建与真机验证**：宿主机仅安装 Xcode CommandLineTools（无完整 Xcode），iOS 已提供 `app.json` 与共享 TypeScript 业务层，待在完整 Xcode 环境构建验收。
