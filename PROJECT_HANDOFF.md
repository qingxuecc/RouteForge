# RouteForge 项目交接文档

> 交接时间：2026-09-03
> 基线提交：`51ed0b0 feat: complete M3.5 and reorganize project structure`（工作区包含尚未提交的 M3.6–M3.7 开发）
> GitHub：`git@github.com:qingxuecc/RouteForge.git`
> 当前分支：`master`
> 当前执行位置：M3.1–M3.7 已完成；下一阶段为 `M4.1` Docker 只读发现

## 1. 项目目标

RouteForge 是标准 Linux 网络组件的路由器控制平面。目标是在不替代 NetworkManager、nftables、dnsmasq 或 Docker 的前提下，安全地配置单 WAN / 单 LAN IPv4 软路由。

规划和完整设计请优先阅读：

- [项目规划](ROUTEFORGE_PROJECT_PLAN.md)
- [详细设计](ROUTEFORGE_DETAILED_DESIGN.md)

## 2. 当前实现状态

| 范围 | 状态 | 说明 |
|---|---|---|
| M1：接口发现与草稿管理 | 已实现 | Go API 使用系统接口发现；Vue 页面可纳管/解除纳管接口；以 MAC 绑定，避免 ifname 变动误绑 WAN |
| M2：配置模型与计划 | 已实现 | LAN bridge、DHCP、IPv4 forwarding、静态/DHCP WAN 草稿，校验与计划预览；阻止 WAN/LAN 重叠和 DHCP 池包含路由器地址 |
| M2：Linux 工件适配 | 已实现并接入安全事务 | NetworkManager、nftables、dnsmasq、sysctl renderer/applier 只通过 ChangeSet 执行服务调用 |
| M3：ChangeSet 基础 | 已实现 | 配置/计划冻结、快照持久化、原子状态迁移、单活互斥、应用期间草稿锁定、通用执行服务和超时回滚入口已实现 |
| M3：Linux 事务参与者 | 已实现并通过隔离集成测试 | 四类参与者均实现快照、应用、端到端本机健康检查和恢复；工厂按 NetworkManager → sysctl → nftables → dnsmasq 组装，事务失败时逆序恢复 |
| M3：安全应用闭环 | 已完成 | 守护进程接线真实参与者，提供 apply/confirm/rollback API、重启恢复、哈希令牌管理会话、CSRF、Web keepalive、可信 actor、结构化脱敏审计及会话失联回滚 |
| 单二进制打包 | 已实现 | `scripts/build.sh` 构建 Vue 并通过 Go embed 生成同时提供 SPA 与 API 的二进制及 tar.gz/checksum |
| 后端框架优化 | 已实现 | HTTP 路由和中间件已迁移至 Gin；SQLite repository 已迁移至 GORM，并保留纯 Go/无 CGO 发布构建 |
| 多角色 RBAC、Docker 发现、Debian 包 | 未开始 | 保留在后续 M4/M5；MVP 固定 `admin` actor 已完成 |

草稿 API 不会修改主机；认证会话显式调用 ChangeSet `apply` API 才会通过安全事务修改 NetworkManager、nftables、dnsmasq 和 sysctl。服务默认只允许 loopback 上的非 Secure cookie；非回环监听必须由 HTTPS 反向代理保护并启用 `-secure-cookies`。

## 3. 目录与关键入口

```text
cmd/routeforged/            守护进程入口（Gin + GORM/SQLite）
internal/api/               Gin 路由、中间件、If-Match 并发控制、JSON 错误响应
internal/domain/            接口、网络配置、ChangeSet 实体
internal/service/           草稿接口、网络设置、ChangeSet 冻结服务
internal/planner/           M2 校验器与执行计划生成器
internal/backend/           NetworkManager、nftables、dnsmasq、sysctl 适配
  filetxn/                  原子文件快照、安装与恢复辅助
  linux/                    真实参与者工厂及基于 MAC 的运行态接口解析
internal/transaction/       通用快照/应用/健康/恢复协调器
internal/daemon/            启动恢复与周期性确认超时调度
internal/store/             GORM models、SQLite migration 与 repository
internal/webui/             发布构建使用的 build-tag Go embed 入口
scripts/                    单二进制发布构建脚本
web/                         Vue 3 + TypeScript（Vite）管理界面
```

关键代码：

- `internal/transaction/transaction.go`：事务抽象；失败时按反序恢复。
- `internal/service/changeset.go`：冻结经验证的配置与计划。
- `internal/service/changeset_execution.go`、`changeset_recovery.go`、`changeset_frozen.go`：分别负责安全应用、确认/回滚和冻结数据校验，已由守护进程注入真实 Linux 参与者。
- `internal/daemon/recovery_scheduler.go`：API 启动前同步恢复已过期 ChangeSet，并在后台周期检查持久化 deadline。
- `internal/backend/*/participant.go`：参与者生命周期编排；复杂的快照、健康检查和协议校验按职责放在同包的 `snapshot.go`、`health.go` 等文件。
- `internal/backend/linux/factory.go`：按 MAC 解析当前 ifname，渲染工件并以安全顺序创建事务参与者。
- `internal/backend/filetxn/file.go`：同目录临时文件、`fsync`、原子重命名和文件模式恢复。
- `internal/store/`：SQLite 连接、迁移、配置仓储、ChangeSet 仓储和 GORM 映射按变化原因拆分。
- `internal/api/`：Gin 路由装配、资源处理器、响应映射和中间件分文件组织。
- `web/src/components/`：接口列表、网络设置表单与纳管弹窗；`App.vue` 只负责页面状态和 API 协调。
- `test/integration/m35_linux_test.go`、`m35_runner_test.go`、`m35_fixtures_test.go`：分别负责 M3.5 场景、隔离运行器和断言夹具。
- `scripts/test-m35-integration.sh`：创建一次性 user/network/mount namespace、veth、独立 D-Bus/NetworkManager 并运行 M3.5 测试。
- `scripts/build.sh`：构建 Vue、临时装载 embed 资源、编译单二进制并生成发布压缩包。

## 4. Linux 开发环境准备

首发目标是 Debian 13 + NetworkManager。建议使用 VM 或专用测试机，切勿在承载远程管理链路的生产主机上直接试验。

```bash
git clone git@github.com:qingxuecc/RouteForge.git
cd RouteForge

# 后端
go mod download
go test ./...

# 前端
cd web
npm ci
npm run build
```

运行开发服务（执行 API 已接入真实 Linux 后端，普通开发应只使用隔离 VM/namespace；不要在远程生产网络直接调用 `apply`）：

```bash
# 终端 1
umask 077
openssl rand -base64 32 > routeforge-admin.token
go run ./cmd/routeforged -listen 127.0.0.1:8080 -database routeforge.db -admin-token-file routeforge-admin.token

# 终端 2
cd web
npm run dev
```

前端开发服务器会把 `/api` 转发至 `127.0.0.1:8080`。普通 `go run` 不带 Web UI；执行 `scripts/build.sh` 生成的发布二进制会从同一监听地址提供内嵌 SPA。Web 登录页使用管理员启动令牌换取短期 HttpOnly 会话，并自动发送 keepalive。

单二进制构建和运行：

```bash
./scripts/build.sh
./build/routeforged -listen 127.0.0.1:8080 -database routeforge.db -admin-token-file routeforge-admin.token
```

Linux 上运行真实事务参与者需要：`NetworkManager`/`nmcli`、`nft`、`dnsmasq`、`systemctl`、`sysctl`，并且 RouteForge 进程必须具备相应管理权限。Docker、firewalld、ufw 的冲突检查尚未实现。

## 5. 现有 API

| 方法 | 路径 | 当前行为 |
|---|---|---|
| POST | `/api/v1/session` | 使用管理员启动令牌建立短期管理会话 |
| POST/DELETE | `/api/v1/session/keepalive`、`/api/v1/session` | 保活或注销当前会话；浏览器写请求要求 CSRF token |
| GET | `/api/v1/status` | 发现状态、配置 generation、活动 ChangeSet 摘要 |
| GET | `/api/v1/config` | 返回当前完整草稿快照与 generation |
| GET | `/api/v1/interfaces` | 操作系统发现的接口与纳管绑定状态 |
| POST | `/api/v1/interfaces/{observedID}/manage` | 写接口草稿，需 `If-Match` |
| POST | `/api/v1/interfaces/{id}/unmanage` | 解除草稿纳管，需 `If-Match` |
| GET/PUT | `/api/v1/network/settings` | 读/写 LAN、DHCP、forwarding 草稿；PUT 需 `If-Match` |
| POST | `/api/v1/changesets/validate` | 返回校验诊断和计划预览，不执行 |
| POST | `/api/v1/changesets` | 冻结有效草稿和计划，需 `If-Match`，不执行；warning 需 `{"acknowledgeWarnings":true}` |
| GET | `/api/v1/changesets/{id}` | 查询冻结 ChangeSet |
| POST | `/api/v1/changesets/{id}/apply` | 调用真实参与者执行冻结计划并进入确认窗口 |
| POST | `/api/v1/changesets/{id}/confirm` | 仅确认仍处于 `pending_confirmation` 且未过期的变更 |
| POST | `/api/v1/changesets/{id}/rollback` | 主动按反序恢复持久化快照 |
| GET | `/api/v1/audit?limit=50` | 查询最新结构化、已脱敏审计事件 |

除创建会话外，所有 API 都要求有效管理会话。`If-Match` 的值为 API 返回的 `generation` 或 `ETag`。发生 `409 generation_conflict` 时，客户端必须刷新配置后重试。

## 6. 接手时最重要的安全约束

1. 不要提供绕开 ChangeSet 的“立即应用”接口或 CLI。
2. 不要运行 `nft flush ruleset`，RouteForge 仅拥有 `routeforge_filter` 和 `routeforge_nat` 两张表。
3. 不要修改 Docker 自己的 nftables/iptables 表、链或网络。
4. 不要用 ifname 作为 WAN 的持久化身份；现有模型以 RouteForge UUID + MAC 绑定。
5. 对当前 WAN、LAN bridge、API 监听地址的变更必须在快照完成后应用，并且支持远程确认超时回滚。
6. 不要把 SSH 私钥、GitHub token、PPPoE 凭据、会话 token 写入仓库、SQLite 审计或日志。

## 7. 推荐的下一步：进入 M4

M3.7 已完成。下一批按以下顺序继续，保持每一步可测试：

1. **M4.1（下一步）**：通过 Docker Engine API 实现 networks、containers、published ports 的只读发现，不改写 Docker 资源。
2. **M4.2**：建立 LAN/Docker/WAN Zone 模型与默认拒绝策略，明确 RouteForge 和 Docker 的 nftables 所有权边界。
3. **M4.3**：实现显式端口转发计划和 ChangeSet 参与者，继续复用 M3 的认证、审计、快照和恢复闭环。
4. **M4 回归**：覆盖 Docker restart、容器出网、LAN 访问 published port、WAN 默认拒绝及显式转发。

## 8. 测试与已知限制

已经验证：

```bash
go test ./...
cd web && npm run build
./scripts/build.sh
./scripts/test-m35-integration.sh
```

已有单元测试覆盖接口纳管、静态 WAN DNS 持久化、规划器、Linux 参与者的快照/应用/检查/恢复与越权快照拒绝、ChangeSet 冻结/状态迁移/快照持久化、并发申请、客户端断开、确认截止、主动与周期超时回滚、会话绑定确认和失联回滚、认证/CSRF/cookie 刷新、审计 actor 与敏感信息脱敏、执行 API 错误映射、事务逆序恢复、SPA fallback/缓存/API 隔离。M3.5 隔离集成测试使用真实 NetworkManager、veth、nftables、namespaced sysctl 和 dnsmasq，覆盖应用失败、健康检查失败、RouteForge 进程重启、回滚失败、keyfile root/0600 及外部 Docker nft 表保持不变。

已完成隔离 Linux network namespace 集成验证，但尚未做完整 Debian VM/systemd/安装包验证；namespace 测试以受控进程模拟 `systemctl restart`，并以 `sysctl -p` 等价执行隔离 drop-in。当前 `discovery.SystemDiscoverer` 仍只读取 Go 的系统接口列表，未读取 NetworkManager D-Bus/profile 所有权。管理会话目前只有固定 `admin` actor，尚未提供多账户/RBAC、登录限流、内建 TLS 或 Unix socket；面向 LAN 部署必须使用 HTTPS 反向代理和 `-secure-cookies`。

## 9. Git 与密钥说明

GitHub SSH 远程：`git@github.com:qingxuecc/RouteForge.git`。Windows 开发机使用了本地专用密钥 `id_ed25519_routeforge`；私钥不在仓库中。Linux 建议为该主机重新生成独立 SSH 密钥并添加 GitHub，而不是复制私钥。

若无法访问 GitHub，工作目录中曾生成离线迁移包 `RouteForge-progress.bundle`，且已由 `.gitignore` 忽略；可使用 `git clone RouteForge-progress.bundle RouteForge` 恢复。
