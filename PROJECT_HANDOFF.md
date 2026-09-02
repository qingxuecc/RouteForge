# RouteForge 项目交接文档

> 交接时间：2026-09-02
> 当前提交：`208fed0 feat: initialize RouteForge M1-M3 foundation`
> GitHub：`git@github.com:qingxuecc/RouteForge.git`
> 当前分支：`master`

## 1. 项目目标

RouteForge 是标准 Linux 网络组件的路由器控制平面。目标是在不替代 NetworkManager、nftables、dnsmasq 或 Docker 的前提下，安全地配置单 WAN / 单 LAN IPv4 软路由。

规划和完整设计请优先阅读：

- [项目规划](ROUTEFORGE_PROJECT_PLAN.md)
- [详细设计](ROUTEFORGE_DETAILED_DESIGN.md)

## 2. 当前实现状态

| 范围 | 状态 | 说明 |
|---|---|---|
| M1：接口发现与草稿管理 | 已实现 | Go API 使用系统接口发现；Vue 页面可纳管/解除纳管接口；以 MAC 绑定，避免 ifname 变动误绑 WAN |
| M2：配置模型与计划 | 已实现 | LAN bridge、DHCP、IPv4 forwarding、静态/DHCP WAN 草稿，校验与计划预览 |
| M2：Linux 工件执行器 | 已实现但未接入 HTTP | 已有 NetworkManager、nftables、dnsmasq、sysctl 执行器；仅可由后续安全事务层调用 |
| M3：ChangeSet 基础 | 进行中 | 配置/计划冻结、SQLite 持久化、通用“快照→应用→健康→逆序恢复”协调器已实现 |
| M3：安全应用闭环 | 未完成 | 仍缺真实快照参与者、执行端点、确认倒计时、超时调度、健康检查和审计 |
| 认证/RBAC、Docker 发现、发布打包 | 未开始 | 保留在后续 M3/M4/M5 |

当前 API **不会**调用 M2 执行器，因此不会修改 NetworkManager、nftables、dnsmasq、sysctl 或 Docker。所有 UI 写操作仅保存 SQLite 草稿或创建冻结的 ChangeSet。

## 3. 目录与关键入口

```text
cmd/routeforged/            守护进程入口（HTTP + SQLite）
internal/api/               HTTP 路由、If-Match 并发控制、JSON 错误响应
internal/domain/            接口、网络配置、ChangeSet 实体
internal/service/           草稿接口、网络设置、ChangeSet 冻结服务
internal/planner/           M2 校验器与执行计划生成器
internal/m2/                M2 执行顺序编排（仅内部调用）
internal/backend/           NetworkManager、nftables、dnsmasq、sysctl 适配
internal/transaction/       通用快照/应用/健康/恢复协调器
internal/store/             SQLite migration 与 repository
web/                         Vue 3 + TypeScript（Vite）管理界面
```

关键代码：

- `internal/m2/apply.go`：M2 的 Linux 应用顺序。
- `internal/transaction/transaction.go`：事务抽象；失败时按反序恢复。
- `internal/service/changeset.go`：冻结经验证的配置与计划。
- `internal/backend/*/apply.go`：真实命令/文件写入逻辑，必须先被 M3 快照保护后才可暴露。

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

前端开发服务器会把 `/api` 转发至 `127.0.0.1:8080`。当前后端不提供静态前端文件托管和认证；只应在 localhost 或隔离测试 LAN 上运行。

Linux 上未来运行 M2 执行器时需要：`NetworkManager`/`nmcli`、`nft`、`dnsmasq`、`systemctl`、`sysctl`，并且 RouteForge 进程必须具备相应管理权限。Docker、firewalld、ufw 的冲突检查尚未实现。

## 5. 现有 API

| 方法 | 路径 | 当前行为 |
|---|---|---|
| GET | `/api/v1/status` | 发现状态、配置 generation、活动 ChangeSet 摘要 |
| GET | `/api/v1/interfaces` | 操作系统发现的接口与纳管绑定状态 |
| POST | `/api/v1/interfaces/{observedID}/manage` | 写接口草稿，需 `If-Match` |
| POST | `/api/v1/interfaces/{id}/unmanage` | 解除草稿纳管，需 `If-Match` |
| GET/PUT | `/api/v1/network/settings` | 读/写 LAN、DHCP、forwarding 草稿；PUT 需 `If-Match` |
| POST | `/api/v1/changesets/validate` | 返回校验诊断和计划预览，不执行 |
| POST | `/api/v1/changesets` | 冻结有效草稿和计划，需 `If-Match`，不执行 |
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

按以下顺序继续，保持每一步可测试：

1. 为 NetworkManager、nftables、dnsmasq include、sysctl drop-in 实现 `transaction.Participant`：快照、恢复、健康检查。
2. 将 M2 `Executor` 包装进 ChangeSet 应用服务；应用前锁定活跃 ChangeSet，并持久化各参与者快照。
3. 实现 `POST /api/v1/changesets/{id}/confirm` 和主动回滚；只有 `pending_confirmation` 可确认。
4. 增加默认 60 秒确认 deadline 与守护进程恢复后的过期扫描；超时必须恢复快照。
5. 增加健康检查：LAN bridge 地址、WAN 默认路由、`ip_forward`、RouteForge nft 表、dnsmasq 服务/监听、DNS 查询。
6. 增加 audit_events，并为每次 ChangeSet 保存操作者、结果和脱敏诊断。
7. 使用 Debian VM/network namespace 完成真实集成测试，再考虑启用 HTTP 应用端点。

## 8. 测试与已知限制

已经验证：

```bash
go test ./...
cd web && npm run build
```

已有单元测试覆盖接口纳管、静态 WAN DNS 持久化、规划器、NetworkManager 命令编排、ChangeSet 冻结和事务逆序恢复。

尚未做 Linux 集成验证。当前 `discovery.SystemDiscoverer` 只读取 Go 的系统接口列表，未读取 NetworkManager D-Bus/profile 所有权；这必须在 Linux M1 完善阶段补上。M2 执行器也尚未挂接到真实事务，因此不应将当前代码当作已可安全改网的路由器管理工具。

## 9. Git 与密钥说明

GitHub SSH 远程：`git@github.com:qingxuecc/RouteForge.git`。Windows 开发机使用了本地专用密钥 `id_ed25519_routeforge`；私钥不在仓库中。Linux 建议为该主机重新生成独立 SSH 密钥并添加 GitHub，而不是复制私钥。

若无法访问 GitHub，工作目录中曾生成离线迁移包 `RouteForge-progress.bundle`，且已由 `.gitignore` 忽略；可使用 `git clone RouteForge-progress.bundle RouteForge` 恢复。
