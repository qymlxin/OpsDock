# Web、桌面端（Tauri 2）与移动端指南

OpsDock 全部客户端共享同一份 OpenAPI 3.1.1 生成的 `@opsdock/sdk` 与 `@opsdock/client-core`，确保状态与权限语义完全同构。

## Web 工作台（`apps/web`）

- **五大分组能力门控导航**：核心交付、主机与数据、治理与多云、边缘与全生态、系统与审计，实时响应分级开关与 Casbin 权限变化。
- **全局命令面板（`⌘K` / `Ctrl+K`）**：键盘瞬时搜索并跳转任意模块或执行演示数据填充、主题切换、中英切换等动作。
- **独立按需懒加载分包**：扩展面板均拆分至 4–8 kB 独立 chunk（`LazyP1Panels`、`LazyEditionPanel`、`LazyRbacConsolePanel` 等），首屏轻量流畅。
- **中英双语零残留**：默认简体中文（`zh-CN`），一键切换英文（`en-US`），单测与 Chrome E2E 持续验证 100% 词典对齐与零中文残留。

## 桌面客户端（`apps/desktop` — Tauri 2）

- **全平台原生安装包**：CI 自动构建 macOS（`arm64` `.app`）、Linux（`amd64` `.deb`）与 Windows（`amd64` `NSIS .exe`）。
- **本机 Sidecar 与远端零进程分离（`ARC-14`）**：本地模式仅管理自身拉起的 Go sidecar 并在退出时安全清理；远端模式零本机进程启动。
- **同名目标跨实例 Epoch 隔离（`ARC-15`）**：跨实例切换时递增连接 `epoch`，自动丢弃旧实例迟到响应，杜绝 `T-DEMO-A` 等同名目标串扰。

## 移动端伴侣（`apps/mobile` — React Native / Expo）

聚焦**值班查看与安全审批**：

- **手机回环地址守卫（`ARC-16`）**：拦截误填 `127.0.0.1` / `localhost`，引导输入团队 HTTPS 地址。
- **断网只读锁止**：离线时展示醒目只读横幅、禁用所有审批/写入按钮，且**零离线自动提交队列**。
- **后台切回撤权锁屏（`ARC-36`）**：应用从后台恢复前台时立即复核令牌有效性，撤权后秒级清会话锁定。
