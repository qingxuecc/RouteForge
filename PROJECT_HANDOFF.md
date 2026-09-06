# RouteForge 项目交接文档

> 交接时间：2026-09-06
> 基线提交：`33e0b79 feat: complete M5.4 signed release workflow`；工作区为尚未提交的第二阶段开发切片
> GitHub：`git@github.com:qingxuecc/RouteForge.git`
> 当前分支：`master`
> 当前执行位置：M6–M14 已完成代码与本地自动化测试闭环，等待真实网络、在线漏洞源和正式签名密钥的 RC 门禁；VM 生命周期演练不纳入当前版本验收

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
| M4：Docker 只读发现 | 已完成 | 直接通过 Docker Engine Unix Socket 发现版本、网络、容器、地址和 published ports；提供认证 API、不可用降级与 Web 风险概览，不依赖 CLI、不修改 Docker |
| M4：Zone 默认策略 | 已完成 | 内置 LAN/Docker/WAN Zone 及六向默认矩阵；发现 Docker bridge 并通过安全 ChangeSet 写入 RouteForge 专属 filter 表，拒绝 WAN→Docker/Docker→LAN，不修改 Docker 自有规则或 NAT |
| M4：显式端口转发 | 已完成 | 独立草稿 CRUD、GORM 持久化、WAN/Docker/冲突校验、高风险计划、专属 DNAT/filter 规则、Web 管理及 namespace 应用/回滚验证 |
| M4：生命周期与流量回归 | 已完成 | 稳定 WAN/LAN 安全边界、脱离运行态发现的恢复工厂；Docker 29.7.2 iptables/nftables 双后端真实 TCP/UDP 流量、重启、网络删除/重建及目标消失时回滚均通过 |
| 单二进制打包 | 已实现 | `scripts/build.sh` 构建 Vue 并通过 Go embed 生成同时提供 SPA 与 API 的二进制及 tar.gz/checksum |
| 后端框架优化 | 已实现 | HTTP 路由和中间件已迁移至 Gin；SQLite repository 已迁移至 GORM，并保留纯 Go/无 CGO 发布构建 |
| M5.1：Debian 实验包 | 已完成基础交付 | `.deb`、systemd unit、冷升级维护检查/WAL 备份、单实例锁、配置/令牌保留、dpkg-root 生命周期与 Web 冒烟通过；完整 PID 1/VM 演练不属于当前版本验收 |
| M5.2：备份恢复与迁移 | 已完成 | 私有清单/SHA-256 校验、离线恢复及安全备份、WAL 整理、旧会话/计划失效、版本化迁移、未来 schema/包降级拒绝；不恢复宿主网络 |
| M5.3：部署与兼容 | 已完成 | 只读 preflight、包安装前检查入口、NetworkManager/networkd 兼容边界和兼容矩阵；VM guest 生命周期脚本保留为可选工具，不作为验收条件 |
| M5.4 签名发布与安全审查 | 已完成 | `scripts/release.sh` 统一生成可复现二进制/tar/Deb、manifest、SPDX 2.3 SBOM、ASCII-armored 公钥和分离签名；`scripts/verify-release.sh` 独立验签，`scripts/security-check.sh` 执行质量与安全基线 |
| M6 账户认证与前端架构 | 已完成 | 唯一管理员、Argon2id、可信来源首次设置、限流/双期限会话/密码重置；Vue Router、Pinia、Naive UI、双主题、Vitest 与 Playwright |
| M7 VLAN/Guest | 主要功能完成 | NetworkSegment/schema 3、CRUD、Access/Tagged VLAN、独立 DHCP scope、Guest Zone 默认隔离与 Web 管理；待真实 namespace 流量门禁 |
| M8 WireGuard | 主要功能完成 | XChaCha20-Poly1305 SecretStore、只写秘密、客户端配置、NM/wg 参与者、加密回滚快照与 Zone 策略；待真实握手门禁 |
| M9 IPv6 PD/RA | 主要功能完成 | schema 5、双栈工件、动态 PD→稳定 /64 地址、受管 nft 集合、审计与 Web；待真实 PD/RA 回归 |
| M10 PPPoE | 主要功能完成 | schema 6、加密只写密码、uplink API/Web、NM keyfile 快照/应用/恢复和健康检查；待真实 PPPoE 回归 |
| M11 Multi-WAN/策略路由 | 主要功能完成 | schema 7、WAN group/策略、稳定路由槽、conntrack mark、主备/加权 map、3/2 健康切换及审计；待真实多出口回归 |
| M12 QoS/CAKE | 主要功能完成 | schema 8、CAKE/专属 IFB、外部 qdisc 阻断、分类、删除清理与恢复；待真实限速回归 |
| M13 性能监控 | 已完成 | 5 秒/1 分钟内存指标、64 MiB 上限、认证 REST/SSE、独立 loopback Prometheus 与 Web 面板 |
| M14 RC 加固 | 代码完成，待外部门禁 | 运行态只采信已应用 ChangeSet、秘密离线轮换、路由/QoS 所有权清理、凭据注入防护、前端空值/Proxy 兼容与路由缓存、SBOM 去重、全量文档与自动化回归 |

草稿 API 不会修改主机；认证会话显式调用 ChangeSet `apply` API 才会通过安全事务修改 NetworkManager、nftables、dnsmasq 和 sysctl。服务默认只允许 loopback 上的非 Secure cookie；非回环监听必须由 HTTPS 反向代理保护并启用 `-secure-cookies`。

## 3. 目录与关键入口

```text
cmd/routeforged/            守护进程入口（Gin + GORM/SQLite）
internal/api/               Gin 路由、中间件、If-Match 并发控制、JSON 错误响应
internal/domain/            接口、网段、WireGuard、IPv6 与 ChangeSet 实体
internal/discovery/docker/  Docker Engine HTTP/Unix Socket 只读客户端与响应映射
internal/service/           草稿接口、网络设置、ChangeSet 冻结服务
internal/planner/           M2 校验器与执行计划生成器
internal/backend/           NetworkManager、nftables、dnsmasq、sysctl 适配
  wireguard/                `wg setconf`、健康检查及加密回滚快照
  filetxn/                  原子文件快照、安装与恢复辅助
  linux/                    真实参与者工厂及基于 MAC 的运行态接口解析
internal/transaction/       通用快照/应用/健康/恢复协调器
internal/daemon/            启动恢复、确认超时、WAN 健康与 IPv6 PD 动态控制器
internal/metrics/           有界内存采样、聚合、SSE/REST 数据和 Prometheus 输出
internal/store/             GORM models、SQLite migration 与 repository
internal/maintenance/       离线检查、备份清单、校验、恢复编排及恢复后状态处理
internal/processlock/       daemon/维护共享的文件排他锁
internal/preflight/         只读部署报告、平台/依赖/服务/网络探针
internal/webui/             发布构建使用的 build-tag Go embed 入口
scripts/                    单二进制发布构建脚本
web/                         Vue 3 + Router + Pinia + Naive UI 管理界面及 Vitest/Playwright
```

关键代码：

- `internal/transaction/transaction.go`：事务抽象；失败时按反序恢复。
- `internal/service/changeset.go`：冻结经验证的配置与计划。
- `internal/service/changeset_execution.go`、`changeset_recovery.go`、`changeset_frozen.go`：分别负责安全应用、确认/回滚和冻结数据校验，已由守护进程注入真实 Linux 参与者。
- `internal/daemon/recovery_scheduler.go`：API 启动前同步恢复已过期 ChangeSet，并在后台周期检查持久化 deadline。
- `internal/daemon/wan_controller.go`、`ipv6_controller.go`：只读取等待确认或最近确认的冻结配置，切换预建 WAN map，并维护协议标记的委派 IPv6 地址。
- `internal/metrics/`：5 秒采样、分钟聚合、内存上限、认证历史/SSE 与 loopback Prometheus。
- `internal/backend/*/participant.go`：参与者生命周期编排；复杂的快照、健康检查和协议校验按职责放在同包的 `snapshot.go`、`health.go` 等文件。
- `internal/backend/linux/factory.go`：按 MAC 解析当前 ifname，渲染工件并以安全顺序创建事务参与者。
- `internal/backend/linux/recovery.go`：仅按后端路径构造恢复参与者，不重新发现 Docker/接口或校验已消失的 desired target。
- `internal/domain/zone.go`、`internal/service/zones.go`：内置 Zone、默认转发矩阵、Docker bridge 运行态成员和所有权声明。
- `internal/domain/port_forward.go`、`internal/service/port_forwards.go`、`internal/store/port_forward_repository.go`：PortForward 模型、业务校验、审计及 generation 事务持久化。
- `internal/backend/nftables/port_forward.go`：将冻结的显式 WAN 入站编译为 RouteForge 专属 DNAT 和 filter 例外。
- `internal/backend/filetxn/file.go`：同目录临时文件、`fsync`、原子重命名和文件模式恢复。
- `internal/store/`：SQLite 连接、迁移、配置仓储、ChangeSet 仓储和 GORM 映射按变化原因拆分。
- `internal/api/`：Gin 路由装配、资源处理器、响应映射和中间件分文件组织。
- `web/src/components/`：接口列表、网络设置表单与纳管弹窗；`App.vue` 只负责页面状态和 API 协调。
- `test/integration/m35_linux_test.go`、`m35_runner_test.go`、`m35_fixtures_test.go`：分别负责 M3.5 场景、隔离运行器和断言夹具。
- `scripts/test-m35-integration.sh`：创建一次性 user/network/mount namespace、veth、独立 D-Bus/NetworkManager 并运行 M3.5 测试。
- `scripts/test-m44-integration.sh`、`test/integration/m44_*`：隔离私有 dockerd，按环境、流量、ChangeSet 和生命周期场景拆分双后端回归；`test/fixtures/netprobe` 提供离线静态探针镜像。
- `scripts/build.sh`：构建 Vue、临时装载 embed 资源、编译单二进制并生成发布压缩包。
- `scripts/build-deb.sh`、`packaging/`：Debian 包、共享 maintainer-script 片段、systemd unit、管理员 conffile 和安装/冷升级说明；实验包默认不启动或 enable。
- `internal/processlock/`、`internal/maintenance/`：daemon 与维护排他锁；`database.go` 检查/备份，`manifest.go` 清单，`verify.go` 校验暂存副本，`restore.go` 编排，`restore_state.go` 迁移/会话撤销/审计，`files.go` 文件辅助；`cmd/routeforged/maintenance.go` 暴露离线子命令。
- `internal/store/migration.go`、`migration_v1.go`…`migration_v8.go`：按 schema 账本调度事务迁移、拒绝未来版本；版本 0/1 可直接升级到当前结构。
- `packaging/BACKUP_RESTORE.md`：完整恢复命令、备份范围、失败语义、旧包兼容限制和测试入口。
- `scripts/test-m51-packaging.sh`、`test/packaging/`：非 root 临时 dpkg 根目录的生命周期/维护阻断/备份/配置保留/内嵌 Web/unit 语法测试，不操作宿主服务。

## 4. Linux 开发环境准备

首发目标是 Debian 13 + NetworkManager。建议使用隔离测试环境或专用测试机，切勿在承载远程管理链路的生产主机上直接试验。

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

运行开发服务（执行 API 已接入真实 Linux 后端，普通开发应只使用隔离 namespace/专用测试机；不要在远程生产网络直接调用 `apply`）：

```bash
# 终端 1
go run ./cmd/routeforged -listen 127.0.0.1:8080 -database routeforge.db -secret-key ./routeforge-secret.key

# 终端 2
cd web
npm run dev
```

前端开发服务器会把 `/api` 转发至 `127.0.0.1:8080`。普通 `go run` 不带 Web UI；发布二进制提供内嵌 SPA。首次从可信 CIDR 创建唯一管理员，之后以用户名/密码建立 HttpOnly 会话并自动 keepalive。

单二进制构建和运行：

```bash
./scripts/build.sh
./build/routeforged -listen 127.0.0.1:8080 -database routeforge.db -secret-key ./routeforge-secret.key
```

Linux 上运行真实事务参与者需要：`NetworkManager`/`nmcli`、`nft`、`dnsmasq`、`systemctl`、`sysctl`，并且 RouteForge 进程必须具备相应管理权限。已实现端口转发与 Docker published host-port 的冲突检查；完整的 Docker、firewalld、ufw 防火墙共存检查尚未实现。

## 5. 现有 API

| 方法 | 路径 | 当前行为 |
|---|---|---|
| GET/POST | `/api/v1/setup/status`、`/api/v1/setup` | 查询初始化状态/可信来源原子创建唯一管理员 |
| POST | `/api/v1/session` | 用户名/密码建立管理会话，带组合失败限流 |
| POST/DELETE | `/api/v1/session/keepalive`、`/api/v1/session` | 保活或注销当前会话；浏览器写请求要求 CSRF token |
| GET | `/api/v1/status` | 发现状态、配置 generation、活动 ChangeSet 摘要 |
| GET | `/api/v1/config` | 返回当前完整草稿快照与 generation |
| GET | `/api/v1/interfaces` | 操作系统发现的接口与纳管绑定状态 |
| GET | `/api/v1/docker/services` | 只读发现 Docker Engine、网络、容器和 published ports；Engine 不可用时仍返回 200 状态模型 |
| GET | `/api/v1/zones` | 返回 LAN/Docker/WAN Zone 成员、默认转发矩阵和 RouteForge/Docker 所有权边界 |
| GET/POST | `/api/v1/port-forwards` | 列出或创建显式 WAN 入站草稿；POST 需 `If-Match` |
| PUT/DELETE | `/api/v1/port-forwards/{id}` | 更新或删除端口转发草稿；需 `If-Match` |
| GET/POST | `/api/v1/firewall/rules` | 列出或创建按区域、地址、协议及端口匹配的通信规则；POST 需 `If-Match` |
| PUT/DELETE | `/api/v1/firewall/rules/{id}` | 更新或删除通信规则草稿；需 `If-Match` |
| POST | `/api/v1/interfaces/{observedID}/manage` | 写接口草稿，需 `If-Match` |
| POST | `/api/v1/interfaces/{id}/unmanage` | 解除草稿纳管，需 `If-Match` |
| GET/PUT | `/api/v1/network/settings` | 读/写 LAN、DHCP、forwarding 草稿；PUT 需 `If-Match` |
| GET/POST/PUT/DELETE | `/api/v1/network/segments...` | LAN/VLAN/Guest 草稿与默认 LAN 适配 |
| GET/POST/PUT/DELETE | `/api/v1/wireguard/tunnels...` | WireGuard 隧道、对端和单次客户端配置 |
| GET/PUT | `/api/v1/network/ipv6` | IPv6 PD/静态前缀、网段 RA/DHCPv6 草稿 |
| GET/POST/PUT/DELETE | `/api/v1/uplinks...` | Ethernet/PPPoE uplink；密码只写不读 |
| GET/POST/PUT/DELETE | `/api/v1/routing/wan-groups...`、`/routing/policies...` | 主备/加权组与策略路由草稿 |
| GET/POST/PUT/DELETE | `/api/v1/qos/policies...` | 每 WAN CAKE/IFB 策略草稿 |
| GET | `/api/v1/metrics/history`、`/metrics/stream` | 认证历史与 SSE 实时指标 |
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

## 7. 推荐的下一步：M14 收口

M3、M4、M5.1、M5.2、M5.3、M5.4 已完成。下一批保持每一步可测试，优先处理：

1. 在具备 NetworkManager/nftables/dnsmasq/WireGuard/PPPoE/tc 的专用 Debian 13 namespace 环境执行 M7–M12 真实流量门禁；不改为完整 VM/PID 1 验证。
2. 在可联网发布机执行真实 `govulncheck`、npm 高危审计和 M5.4 签名/可复现发布门禁。
3. 完成故障注入与恢复证据复核后生成 `1.0.0-rc.1`，不要把组件测试结果表述为真实多出口/限速验证。

## 8. 测试与已知限制

已经验证：

```bash
go test ./...
go test -race ./...
go vet ./...
cd web && npm run build
./scripts/build.sh
./scripts/test-m35-integration.sh
./scripts/test-m44-integration.sh
./scripts/test-m51-packaging.sh
./scripts/build-deb.sh
```

2026-09-04 已对 M4.3 内嵌 Web 二进制完成临时 SQLite/loopback 冒烟验证：页面及静态资源、登录、未认证拒绝、CSRF 拒绝、TCP/UDP 端口转发 CRUD、generation 冲突、重复端口拒绝、配置快照、WAN exposure warning 和审计事件。测试未对宿主机执行 ChangeSet apply；临时实例已停止，测试凭据和数据库已清理。nftables 集成验证包含 DNAT 本机目的地址限制，以及 filter 的 DNAT 状态/原始目的端口限制。

M4.4 已用 Docker 29.7.2 的 iptables、原生 nftables 两种后端完成真实 TCP/UDP 流量与生命周期回归，脚本需要 `sudo -n` 及 root namespace 权限，使用本地静态镜像，不访问宿主 Docker。防护绑定稳定 WAN/LAN 边界，因此新 bridge 无须等待发现刷新；已删除成员在下一次 ChangeSet 中清除，不自动重绑显式目标 IP。Docker unavailable/target 消失不会阻止快照回滚。既有连接仍按 conntrack established/related 处理。

已有单元测试覆盖接口纳管、静态 WAN DNS 持久化、规划器、Linux 参与者的快照/应用/检查/恢复与越权快照拒绝、ChangeSet 冻结/状态迁移/快照持久化、并发申请、客户端断开、确认截止、主动与周期超时回滚、会话绑定确认和失联回滚、认证/CSRF/cookie 刷新、审计 actor 与敏感信息脱敏、Docker Engine 响应映射/不可用降级/异常隔离、Zone 成员/默认矩阵、PortForward CRUD/generation/目标归属/端口冲突/计划风险、Docker bridge nft 渲染与注入防护、执行 API 错误映射、事务逆序恢复、SPA fallback/缓存/API 隔离。namespace 集成测试使用真实 NetworkManager、veth、nftables、namespaced sysctl 和 dnsmasq，覆盖显式 DNAT 语法/应用、应用失败、健康检查失败、RouteForge 进程重启、回滚失败、keyfile root/0600 及外部 Docker nft 表保持不变。M4.1 另已对本机 Docker Engine 29.7.2 完成真实只读冒烟验证。

已完成隔离 Linux network namespace 集成验证和临时 dpkg-root/安装包回归；完整 Debian VM/systemd 生命周期不纳入当前版本验收。M3.5 以受控进程模拟 `systemctl restart`，并以 `sysctl -p` 等价执行隔离 drop-in；M4.4 使用真实 Docker/firewall/流量但预配置 LAN/WAN fixture。当前 `discovery.SystemDiscoverer` 仍只读取 Go 的系统接口列表，未读取 NetworkManager D-Bus/profile 所有权。Docker 共存需要管理员保持兼容的全局转发策略（iptables 部署可配置 `ip-forward-no-drop`）；RouteForge 不覆盖其他防火墙的 DROP。测试中观察到 Docker 29.7.2 原生 nftables 后端对同一容器端口配置两个 host-port 会报重复 masquerade 规则，因此未授权入口测试使用独立外部 DNAT 表；此 Docker 特性不在本次兼容承诺内。管理会话只有一个管理员账户，尚未提供多账户/RBAC、内建 TLS 或 Unix socket；面向 LAN 部署必须使用 HTTPS 反向代理和 `-secure-cookies`，登录组合限流已经实现。IPv6 PD 当前从稳定排序后的首个启用 uplink 解析 DHCP 协议路由，尚未支持逐 WAN PD 选择。

M5.3 开发切片默认本地实验包为 `0.5.0~alpha3`（M5.2 为 alpha2、M5.1 为 alpha1），可由 `VERSION` 覆盖；`routeforged -version` 无需启动 daemon。包状态固定于 `/var/lib/routeforge`，启动选项为 `/etc/default/routeforge`；M6 fresh install 不再生成 `admin.token`，升级遗留文件保持原样但不参与认证。详情见 `packaging/INSTALL.md`。维护命令拒绝 SQLite URI/DSN；不要删除 `.lock` 来绕过守护进程锁，不要在包维护期间手工并发启动 daemon。卸载不撤销已应用的网络，purge 仍保留状态/备份。包装验证使用非 root dpkg `--root`（依赖由测试跳过），不是宿主安装或完整 systemd PID 1 验收；alpha 实验包未签名，不能视为生产发布；Beta 必须使用 `scripts/release.sh` 生成并先执行独立验签。

M5.2 已覆盖 schema 0→1 保留旧数据、重复迁移、迁移失败回滚和未来 schema 拒绝；清单缺失/篡改/权限/符号链接/外键/活动恢复状态拒绝；新建与覆盖恢复、WAL 安全备份、会话撤销/validated 计划失效/generation 单调提升/审计；注入 rename 失败、取消、损坏目标及排他锁拒绝时保留原库。`scripts/test-m51-packaging.sh` 另覆盖真实 dpkg 降级拒绝、清单校验与已安装 CLI 恢复。恢复只替换 SQLite，不能自动对齐实际网络；旧 M5.1 无清单备份不直接接受，历史未实现检查的旧二进制/包无法追溯提供降级保证。尚未进行真实断电故障实验。

M5.3 的 `routeforged preflight [-json] [-timeout 30s]` 不读 token/数据库、不写配置或服务，输出 pass/warning/blocked；错误或超时不能被当成无冲突。`scripts/preflight-deb.sh` 可在安装前执行可信包中的检查，不运行 maintscripts；不是自动 preinst 或 ExecStartPre 门禁，不阻断启动恢复。检查仅覆盖平台/PID 1/依赖/服务/接口状态/端口/nft 表/forwarding，未做完整规则与接口所有权证明。networkd 无执行后端，双重管理不支持，分离接口共存记录为兼容边界，不作为当前版本实测要求。见 `packaging/COMPATIBILITY.md`。VM 脚本仅为可选实验工具，不在宿主默认运行。

本批已通过全量 Go 测试、race、带 packaging tag 的 vet，以及真实临时 dpkg-root 安装/升级/恢复/降级拒绝/只读预检回归。新测试覆盖预检固定只读命令集合、状态/缺依赖/读取失败/取消/端口解析、JSON/退出码/秘密不泄漏，以及可选脚本的语法和普通宿主拒绝。VM 生命周期不属于当前版本验证项。

已构建并校验 `build/routeforge_0.5.0~alpha3_amd64.deb`；安装前解包预检在当前受限环境正确返回 blocked（PID 1 不是 systemd、服务管理器/netlink 无权限），未安装宿主包或写网络。特别覆盖 ss 在 netlink 权限错误时退出 0 的情况，不能误报没有监听冲突。

M5.3 已按当前范围完成。完整 Debian VM/systemd 生命周期不纳入当前版本验收；VM 脚本仅保留为可选实验工具，不是待办项、默认回归项或发布门禁。

## 9. Git 与密钥说明

GitHub SSH 远程：`git@github.com:qingxuecc/RouteForge.git`。Windows 开发机使用了本地专用密钥 `id_ed25519_routeforge`；私钥不在仓库中。Linux 建议为该主机重新生成独立 SSH 密钥并添加 GitHub，而不是复制私钥。

若无法访问 GitHub，工作目录中曾生成离线迁移包 `RouteForge-progress.bundle`，且已由 `.gitignore` 忽略；可使用 `git clone RouteForge-progress.bundle RouteForge` 恢复。
