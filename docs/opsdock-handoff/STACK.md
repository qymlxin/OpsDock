# OpsDock · 项目标识与技术基线

**AI 开发交接版 v1.2 · 2026 年 12 月 20 日**

[交接入口](START_HERE.md) · [开发阶段](MILESTONES.md#b1-分阶段开发提示词) · [进度模板](CHECKLIST.md)

[运行架构](ARCHITECTURE.md) · [统一物料](MATERIALS.md)

## A5 项目命名与技术栈

### 项目标识

**OpsDock · 运维坞**  
One Core. Endless Possibilities.  
一个内核，无限可能。

以持续交付为主的运维工作台。开发者在同一处选择目标、核对差异、提交审批，值班人员可以回看执行过程、判断影响范围并恢复服务。轻量 CI、数据库、主机、监控、OA、网关和云资源按需接入。

| 场景 | 约定 | 实现细节 |
| --- | --- | --- |
| GitHub 仓库 | `opsdock` | 新工程目录同名。已有仓库保留路径、历史和远端 |
| 产品名称 | `OpsDock`，中文名「运维坞」 | README 标题、Web 标题、桌面窗口、App 显示名、关于页保持一致 |
| Go Module | `github.com/<owner>/opsdock` | 从已确认的远端推导 owner，不能把尖括号写进 go.mod。空仓库且未确定归属时临时用 `example.com/opsdock`，公开发布前统一替换并回归 |
| CLI 与入口 | `opsdock`、`cmd/opsdock` | 本机 Web、Tauri sidecar 和团队服务使用同一 Go 入口，按角色装配 |
| 服务与执行端 | `opsdock-server`、`opsdock-agent` | 分别用作服务名和执行节点服务名。前者启动指定服务端角色，后者默认启动 `worker`。可复用同一二进制，无需维护第二个后端 |
| 配置与标识 | `~/.opsdock/`、`OPSDOCK_` | 默认配置目录和环境变量前缀。按实例隔离身份与数据，允许显式指定独立配置路径 |
| 镜像命名 | `opsdock/opsdock` | 作为仓库名示例，支持私有注册表覆盖，部署固定摘要 |
| 插件与物料 | `opsdock.plugin/v1`、`opsdock/v1` | 稳定插件 ID 如 `deploy.kubernetes`。平台内部草案与 Kubernetes 对象各自版本化 |

GitHub 描述可用 “A lightweight, extensible DevOps platform for continuous delivery, infrastructure management, and operations automation.” 项目标识仅用于开发，不表示名字、商标、域名或镜像命名空间已登记。不得据此新建远端仓库、推送镜像或发布安装包。

### 哪些必须遵守

| 等级 | 决策规则 | 交付证据 |
| --- | --- | --- |
| 架构约束 | 同一 Go 领域实现、版本化 API、三端、双模式、插件按需、按角色扩容、统一物料、授权与审计全程生效 | A1–A6、B2 的测试证据。普通依赖替换不能改变这些要求 |
| 新工程基线 | 空仓库沿用下表的基线，在对应阶段实际需要时引入。已有等价依赖先验证再决定是否保留 | 依赖清单、工具链文件、锁文件和契约测试。无法沿用时记录原因、边界、影响、测试和恢复方式 |
| 按需组件 | 表内可选组件只在业务场景出现时加载 | 标明插件归属、启用条件、关闭后的资源与回退路径 |
| 规模驱动的基础设施 | Redis、NATS、Kafka、Temporal、独立 RPC 插件进程不进入首次启动依赖 | 提供瓶颈证据、失败语义、迁移方案与关闭后的对照结果，保留原有轻量适配 |

### 新工程采用的技术栈

| 领域 | 基线 | 使用边界 |
| --- | --- | --- |
| 后端 | Go、`net/http`、Chi、显式工厂注入、`log/slog` | 入口用 Chi，领域端口不依赖路由、驱动及第三方 SDK。使用上下文取消与结构化请求编号 |
| 配置与数据 | YAML、`OPSDOCK_` 环境变量、SQLite / PostgreSQL、`database/sql`、sqlc、Goose | 启动参数覆盖环境与文件。两种方言独立查询和迁移，仓储语义共测。配置仅持有凭据引用 |
| 任务与事件 | 持久任务表、事务发件箱、租约与对账、SSE + 游标补查 | 本地单进程，服务端多副本。交互式终端按需用独立授权的 WebSocket |
| 接口与模式 | OpenAPI 3.1、生成 TypeScript SDK、JSON Schema 2020-12 | OpenAPI 管请求响应，物料模式管参数。CI 校验变更兼容性和生成产物，禁止三端各写一套请求模型 |
| 权限 | 统一授权接口，团队默认使用 Casbin 适配器加资源范围校验 | 租户、项目、目标、动作、时间、审批与任务身份都要检查。个人模式使用受限本机主体，复用决策入口 |
| 扩展 | 可信 Go 插件、版本化清单、生命周期管理 | Kubernetes 用 client-go 置于插件内。后续进程型扩展预留 gRPC。禁止在内核各处分散判断具体供应商 |
| Web | React、TypeScript 严格模式、Vite、Tailwind CSS、shadcn/ui、Radix UI、Lucide | 共用设计变量与可访问的交互组件，界面按 3.3 设计，隐藏或降级不可用能力 |
| 前端数据 | TanStack Router、TanStack Query、TanStack Table、Zustand、React Hook Form、Zod | Query 管服务端缓存，Zustand 管临时界面状态。Zod 用于客户端交互校验，物料约束以服务端 JSON Schema 为准 |
| 专用视图 | 按需加载 Monaco、React Flow、xterm.js | 用于源码与差异、工作流、受控终端。不得因首屏或禁用插件加载整个编辑器 |
| 桌面 | Tauri 2、Rust 壳、React 共用页面、Go sidecar | Rust 只处理进程、窗口、凭据与受限桥接。切远端时不得隐式同步数据 |
| 移动 | React Native，Expo 可选 | 原生导航，复用 SDK 和纯函数。Android 先实测，iOS 给出可构建工程及实际验证状态 |
| 工程与测试 | 单仓库、pnpm Workspace、Go testing、Vitest、Playwright | 现有多仓保留契约版本。Go 与前端自动化外，分别验证桌面安装包和移动端设备或模拟器 |
| 观测 | 结构化日志、OpenTelemetry 接口 | 默认关闭外部导出。通过适配器接入已有 Prometheus、Grafana 和日志平台。本地不依赖采集集群 |

### 版本、依赖和工程边界

- M0 写入 `docs/decisions/0001-stack.md`，列出已用的工具链、依赖、选择依据、版本来源及验证命令。新增客户端时再补对应工具链。不要在方案中猜测“最新版”。
- 提交已使用技术栈的 `go.mod`、`go.sum`、`pnpm-lock.yaml`、`Cargo.lock` 及生成器版本配置。通过干净环境构建和差异检查证明能复现。没有引入的生态无需预造锁文件。
- Go 内核做依赖方向测试，前端做导入边界和按需加载检查。CI 分别检测生成的 SDK、SQL 访问代码、迁移及锁文件。插件新增依赖归属于其适配器。记录实际引入的传递依赖和包体变化。
- 部署器、构建器和物料提供者按能力匹配。OpsDock 使用 Go 不限制托管业务的语言。构建 Go、Java、Node.js、Python、Rust、静态前端或模型项目时，只要求构建模板产出可识别的物料版本。运行时按能力匹配 Kubernetes、Docker、PM2、systemd、对象存储或边缘节点。
- 新增语言应优先复用现有物料类型。例如 Go 和 Java 都能产出 OCI 镜像，镜像部署器无需感知原业务使用的语言。新增 Rust 构建模板无需改写发布单或审批逻辑。
