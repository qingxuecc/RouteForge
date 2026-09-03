# RouteForge 项目交接文档

> 交接时间：2026-09-03
> 基线提交：`2ad3d0d docs: add Linux development handoff`（工作区包含后续 M3 开发）
> GitHub：`git@github.com:qingxuecc/RouteForge.git`
> 当前分支：`master`
> 当前执行位置：`M3.5`，端到端本机健康检查代码已完成，下一步进行 Debian 集成与故障注入；M3.1–M3.4 已完成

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
| M2：Linux 工件适配 | 已实现但未接入 HTTP | 已有 NetworkManager、nftables、dnsmasq、sysctl 渲染器与 applier |
| M3：ChangeSet 基础 | 已实现 | 配置/计划冻结、快照持久化、原子状态迁移、单活互斥、应用期间草稿锁定、通用执行服务和超时回滚入口已实现 |
| M3：Linux 事务参与者 | 已实现但未接入守护进程 | 四类参与者均实现快照、应用、端到端本机健康检查和恢复；工厂按 NetworkManager → sysctl → nftables → dnsmasq 组装，事务失败时逆序恢复 |
| M3：安全应用闭环 | 未完成 | 仍缺执行服务接线、Debian 故障注入、HTTP 执行端点、守护进程超时调度和审计 |
| 单二进制打包 | 已实现 | `scripts/build.sh` 构建 Vue 并通过 Go embed 生成同时提供 SPA 与 API 的二进制及 tar.gz/checksum |
| 后端框架优化 | 已实现 | HTTP 路由和中间件已迁移至 Gin；SQLite repository 已迁移至 GORM，并保留纯 Go/无 CGO 发布构建 |
| 认证/RBAC、Docker 发现、Debian 包 | 未开始 | 保留在后续 M3/M4/M5 |

当前 API **不会**调用 Linux backend applier，因此不会修改 NetworkManager、nftables、dnsmasq、sysctl 或 Docker。所有 UI 写操作仅保存 SQLite 草稿或创建冻结的 ChangeSet。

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
internal/store/             GORM models、SQLite migration 与 repository
internal/webui/             发布构建使用的 build-tag Go embed 入口
scripts/                    单二进制发布构建脚本
web/                         Vue 3 + TypeScript（Vite）管理界面
```

关键代码：

- `internal/transaction/transaction.go`：事务抽象；失败时按反序恢复。
- `internal/service/changeset.go`：冻结经验证的配置与计划。
- `internal/service/changeset_execution.go`：持久化快照后执行、确认、主动/超时回滚的 M3 服务；尚未注入守护进程。
- `internal/backend/*/participant.go`：NetworkManager、nftables、dnsmasq、sysctl 的快照、应用、端到端本机健康检查和恢复。
- `internal/backend/linux/factory.go`：按 MAC 解析当前 ifname，渲染工件并以安全顺序创建事务参与者。
- `internal/backend/filetxn/file.go`：同目录临时文件、`fsync`、原子重命名和文件模式恢复。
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

运行开发服务：

```bash
# 终端 1
go run ./cmd/routeforged -listen 127.0.0.1:8080 -database routeforge.db

# 终端 2
cd web
npm run dev
```

前端开发服务器会把 `/api` 转发至 `127.0.0.1:8080`。普通 `go run` 不带 Web UI；执行 `scripts/build.sh` 生成的发布二进制会从同一监听地址提供内嵌 SPA。当前仍无认证，只应在 localhost 或隔离测试 LAN 上运行。

单二进制构建和运行：

```bash
./scripts/build.sh
./build/routeforged -listen 127.0.0.1:8080 -database routeforge.db
```

Linux 上未来运行真实事务参与者时需要：`NetworkManager`/`nmcli`、`nft`、`dnsmasq`、`systemctl`、`sysctl`，并且 RouteForge 进程必须具备相应管理权限。Docker、firewalld、ufw 的冲突检查尚未实现。

## 5. 现有 API

| 方法 | 路径 | 当前行为 |
|---|---|---|
| GET | `/api/v1/status` | 发现状态、配置 generation、活动 ChangeSet 摘要 |
| GET | `/api/v1/config` | 返回当前完整草稿快照与 generation |
| GET | `/api/v1/interfaces` | 操作系统发现的接口与纳管绑定状态 |
| POST | `/api/v1/interfaces/{observedID}/manage` | 写接口草稿，需 `If-Match` |
| POST | `/api/v1/interfaces/{id}/unmanage` | 解除草稿纳管，需 `If-Match` |
| GET/PUT | `/api/v1/network/settings` | 读/写 LAN、DHCP、forwarding 草稿；PUT 需 `If-Match` |
| POST | `/api/v1/changesets/validate` | 返回校验诊断和计划预览，不执行 |
| POST | `/api/v1/changesets` | 冻结有效草稿和计划，需 `If-Match`，不执行；warning 需 `{"acknowledgeWarnings":true}` |
| GET | `/api/v1/changesets/{id}` | 查询冻结 ChangeSet |

`If-Match` 的值为 API 返回的 `generation` 或 `ETag`。发生 `409 generation_conflict` 时，客户端必须刷新配置后重试。

## 6. 接手时最重要的安全约束

1. 不要提供绕开 ChangeSet 的“立即应用”接口或 CLI。
2. 不要运行 `nft flush ruleset`，RouteForge 仅拥有 `routeforge_filter` 和 `routeforge_nat` 两张表。
3. 不要修改 Docker 自己的 nftables/iptables 表、链或网络。
4. 不要用 ifname 作为 WAN 的持久化身份；现有模型以 RouteForge UUID + MAC 绑定。
5. 对当前 WAN、LAN bridge、API 监听地址的变更必须在快照完成后应用，并且支持远程确认超时回滚。
6. 不要把 SSH 私钥、GitHub token、PPPoE 凭据、会话 token 写入仓库、SQLite 审计或日志。

## 7. 推荐的下一步：完成 M3

当前从 **M3.5** 开始，按以下顺序继续，保持每一步可测试：

1. **M3.5（当前）**：LAN bridge 地址、WAN 默认路由、`ip_forward`、RouteForge nft 表、dnsmasq 服务/监听和 DNS 查询健康检查代码已完成；在 Debian VM/network namespace 内把真实参与者注入现有 `ChangeSetExecutionService`。
2. **M3.5 验证闸门**：覆盖应用失败、健康检查失败、进程重启和回滚失败的故障注入；验证 NetworkManager keyfile 权限、nftables 原子替换和服务恢复；闸门通过前不得开放改网 API。
3. **M3.6**：暴露 apply、confirm、rollback HTTP 端点；只有 `pending_confirmation` 可确认。
4. **M3.6**：在守护进程启动和后台 ticker 中调用现有过期回滚入口，确保重启后继续处理持久化 deadline。
5. **M3.7**：增加 `audit_events`，为每次 ChangeSet 保存操作者、结果和脱敏诊断，并实现管理会话 keepalive。

## 8. 测试与已知限制

已经验证：

```bash
go test ./...
cd web && npm run build
./scripts/build.sh
```

已有单元测试覆盖接口纳管、静态 WAN DNS 持久化、规划器、Linux 参与者的快照/应用/检查/恢复与越权快照拒绝、ChangeSet 冻结/状态迁移/快照持久化、活跃互斥、确认截止、主动与超时回滚、事务逆序恢复、SPA fallback/缓存/API 隔离。单二进制已验证首页、深链接、哈希静态资源和状态 API。

尚未做 Linux 集成验证。当前 `discovery.SystemDiscoverer` 只读取 Go 的系统接口列表，未读取 NetworkManager D-Bus/profile 所有权；这必须在 Linux M1 完善阶段补上。真实 `transaction.Participant` 和本机健康探测已实现，但尚未挂接到守护进程，也未经过 Debian VM 故障注入，因此不应将当前代码当作已可安全改网的路由器管理工具。

## 9. Git 与密钥说明

GitHub SSH 远程：`git@github.com:qingxuecc/RouteForge.git`。Windows 开发机使用了本地专用密钥 `id_ed25519_routeforge`；私钥不在仓库中。Linux 建议为该主机重新生成独立 SSH 密钥并添加 GitHub，而不是复制私钥。

若无法访问 GitHub，工作目录中曾生成离线迁移包 `RouteForge-progress.bundle`，且已由 `.gitignore` 忽略；可使用 `git clone RouteForge-progress.bundle RouteForge` 恢复。
