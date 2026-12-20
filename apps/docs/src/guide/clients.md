# Web, Desktop (Tauri 2) & Mobile Clients

All OpsDock clients consume the same OpenAPI 3.1.1 contract (`@opsdock/sdk`) and shared business logic (`@opsdock/client-core`).

## Web Workbench (`apps/web`)

- **5-Group Capability-Gated Navigation**: Core Delivery, Ops & Data, Governance & Cloud, Edge & Ecosystem, System & Audit—automatically adapting to both active edition switches and Casbin permissions.
- **Global Command Palette (`⌘K` / `Ctrl+K`)**: Instant keyboard navigation across all enabled tabs and quick actions (Seed Demo Data, Toggle Theme, Switch Language, Refresh).
- **Zero-Drift Lazy Splitting**: All extension panels load on demand in small 4–8 kB chunks (`LazyP1Panels`, `LazyEditionPanel`, `LazyRbacConsolePanel`, etc.), keeping initial load fast.
- **Bilingual UI**: Defaults to Simplified Chinese (`zh-CN`) with instant 1-click switching to English (`en-US`) and 100% key parity verified by automated unit & Playwright tests.

## Desktop Application (`apps/desktop` — Tauri 2)

- **Native Full-Platform Installers**: Built in CI for macOS (`arm64` `.app`), Linux (`amd64` `.deb`), and Windows (`amd64` `NSIS .exe`).
- **Local Sidecar vs Remote Zero-Sidecar Mode**:
  - In **Local Mode**, Tauri spawns its own owned `opsdock` sidecar over private loopback handshake and terminates only its owned process on exit (`ARC-14`).
  - In **Remote Mode**, zero local sidecar processes are spawned.
- **Cross-Instance Epoch Isolation (`ARC-15`)**: Switching between instances that share identical target IDs (e.g., `T-DEMO-A`) increments the connection epoch and drops any delayed responses from the previous instance.

## Mobile Companion (`apps/mobile` — React Native / Expo)

Focused on **on-call visibility and rapid approvals**:

- **Phone Loopback Guard (`ARC-16`)**: Blocks accidental `127.0.0.1` / `localhost` URLs on phones and guides users to team HTTPS endpoints.
- **Offline Read-Only Lockout**: Disconnecting from the network displays a persistent offline banner, disables all write/approval buttons, and maintains **zero offline auto-submit queues**.
- **Background-Resume Revocation Lock (`ARC-36`)**: Returning from background immediately re-validates session state and locks out revoked tokens.
