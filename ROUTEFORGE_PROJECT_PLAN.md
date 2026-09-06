# RouteForge 项目规划书

> 版本：0.1（设计基线）  
> 状态：Draft  
> 目标：将已验证的 Debian 软路由实践，沉淀为可跨发行版部署、可安全变更、可视化管理的 Linux Router 平台。

## 1. 背景与现状

Debian 可承担完整软路由职责：内核负责转发，NetworkManager 管接口与连接，nftables 管防火墙/NAT，dnsmasq 管 DHCP/DNS。平台化的难点不是“能否跑通”，而是适配不同发行版、与 Docker 等第三方网络管理者共存，以及远程变更网络时避免管理员失联。

首个真实验证环境为 Debian 13.6：

| 项目 | 当前基线 |
|---|---|
| WAN | 示例为 enp2s0；上级 DHCP；示例地址 192.168.1.2/24；网关 192.168.1.1。实际 WAN 由接口管理功能选择，不依赖固定网卡名称 |
| LAN | br-lan，10.10.1.1/24 |
| LAN 物理口 | enp3s0、enp4s0、enp5s0；作为 bridge ports，不单独配置 IP |
| 网络管理 | NetworkManager / nmcli |
| IPv4 | net.ipv4.ip_forward=1；LAN 经 WAN masquerade |
| DHCP / DNS | dnsmasq 绑定 br-lan；地址池建议 10.10.1.100–10.10.1.200 |
| 防火墙 | nftables |
| 容器 | Docker 默认 bridge docker0；示例网段 172.17.0.0/16 |

~~~text
Internet / 上级路由
        |
   WAN: 已配置的物理接口（示例 enp2s0）
        |
 +------------------+
 |  Linux Router    |
 | NetworkManager   |
 | nftables         |
 | dnsmasq          |
 | Docker (optional)|
 +--------+---------+
          |
 br-lan: 10.10.1.1/24
    +-----+-----+-----+
 enp3s0 enp4s0 enp5s0
~~~

### 已识别的实践结论

- 使用 NetworkManager 的主机，不应同时用 systemd-networkd 或 /etc/network/interfaces 管理同一接口。
- 同一安全域的多个 LAN 口应加入 br-lan；IP、DHCP、防火墙均面向 bridge，而非单个端口。
- root shell 未包含 /usr/sbin 时，sysctl、bridge 看似不存在；这是 PATH 问题，不代表组件或 bridge 失效。
- IPv4 应先验证桥接、转发和 NAT，再分别验证 DHCP/DNS，排障边界最清晰。
- WAN 有 IPv6 地址不等于获得可下发前缀；MVP 不实施 NAT66。

## 2. 产品定位

RouteForge 是管理标准 Linux 网络组件的路由器控制平面，不是另一套私有网络栈。它面向 Debian、Ubuntu、Fedora、openSUSE 等主机，提供声明式配置、后端适配、安全应用和 Web/API 管理。

核心原则：

1. 组件自治：NetworkManager、nftables、dnsmasq、Docker 仍由原生机制运行。
2. 明确所有权：RouteForge 仅维护自己命名空间内的资源。
3. 安全优先：网络变更必须校验、暂存、健康检查、确认或自动回滚。
4. 可审计、可重现：期望状态、生成工件、应用记录和快照均可追踪。
5. 后端可替换：产品模型不得泄漏某个发行版或命令行工具细节。

## 3. 目标与非目标

### 目标

- 配置 WAN、LAN bridge、IPv4、默认路由与 IPv4 forwarding。
- 用 Zone 模型表达访问策略、NAT、端口转发与服务暴露。
- 管理 dnsmasq DHCP/DNS：地址池、静态租约、本地域名、上游 DNS。
- 与 Docker 默认 bridge 及 published ports 安全共存。
- 提供 REST API、CLI 与 Web UI，支持远程安全应用及自动回滚。
- 支持可测试的 NetworkManager 与 nftables 后端，并预留其他后端。

### 非目标（MVP）

- 不替代 Docker、Kubernetes、NetworkManager 或 nftables 的全部功能。
- 不修改 Docker 的 table ip filter、table ip nat 或其链。
- 不实现 IPv6 PD、VLAN、PPPoE、多 WAN、策略路由、QoS、UPnP、VPN、流量计费。
- 不将 Docker ports 自动视为允许公网访问；公网暴露必须显式授权。
- 不与 firewalld、ufw 等同时充当主防火墙控制面。

## 4. 架构

~~~text
Web UI / CLI / Automation
           |
       RouteForge API
           |
  Domain + Validation + Planner
           |
 Transaction / Health / Audit layer
   +-------+--------+--------+
   |                |        |
Network backend  Firewall   DHCP/DNS
 NM/networkd      nftables  dnsmasq
   |                |        |
 Linux kernel, system services, Docker-owned rules
~~~

控制面保存期望配置；规划器将其编译为变更计划；事务层按依赖顺序执行、探测健康状态、等待确认，并在失败/超时后恢复快照。运行态通过 NetworkManager D-Bus、nftables JSON、dnsmasq 租约和内核路由表读取，不把文本文件视为唯一事实来源。

### Zone 防火墙模型

| 源 Zone | 目标 Zone | 默认策略 | 说明 |
|---|---|---|---|
| LAN | WAN | allow | 客户端访问互联网 |
| Docker | WAN | allow | 容器主动访问互联网 |
| LAN | Docker | allow（受 Docker 端口规则约束） | 访问已发布服务 |
| WAN | LAN | deny | 仅显式端口转发例外 |
| WAN | Docker | deny | 避免 ports 无意公网暴露 |
| LAN | Router | allow | 管理、DHCP、DNS |
| WAN | Router | deny | 仅启用服务例外 |

一个 nftables base chain 的 accept 不会阻止其他 base chain 继续评估；drop 才是最终裁决。因此与 Docker 共存时，RouteForge forward chain 使用“补充允许、明确拒绝”策略，默认 policy accept，避免默认 drop 干扰 Docker 的独立判断。

## 5. 技术选型

| 层 | 推荐 | 理由 |
|---|---|---|
| 守护进程 | Go | 单二进制、并发与系统集成成熟、易交付 |
| API | Gin + REST + OpenAPI 3.1 | Gin 承载路由和中间件；Web、CLI、自动化共享契约 |
| 前端 | Vue 3 + TypeScript | Composition API 和类型化组件适合配置表单、实时状态、确认倒计时 |
| 数据存储 | GORM + SQLite（纯 Go dialect） | 统一模型和事务边界，保留无 CGO 单二进制与交叉编译；配置快照另存 |
| 网络后端 | NetworkManager D-Bus 优先；nmcli 兼容适配 | 避免依赖不稳定命令输出 |
| 防火墙后端 | nftables JSON / libnftables 封装 | 结构化校验与读取 |
| DHCP/DNS | dnsmasq | 轻量、成熟、DHCP/DNS 合一 |
| 服务管理 | systemd | 生命周期、状态、日志集成 |
| 认证 | 本地管理员 + 会话令牌；可选 mTLS | MVP 先保护 LAN 管理面 |

## 6. 核心数据模型

所有对象使用稳定 UUID、generation（乐观并发控制）、时间戳和来源标记（managed、observed、external）。接口的 UUID 是 RouteForge 的稳定引用；Linux ifname 仅为运行时属性，允许因硬件、驱动或发行版命名策略不同而变化。

~~~text
RouterConfig
├── interfaces[]       # 物理口、bridge、VLAN（未来）
├── zones[]            # WAN / LAN / Docker / Guest / VPN
├── addresses[]        # CIDR、网关、DHCP/static
├── firewallPolicies[] # sourceZone -> destinationZone + action
├── natRules[]         # masquerade / port-forward
├── dhcpScopes[]       # range、options、reservations
├── dnsConfig          # upstream、local domains、overrides
├── dockerPolicy       # 发现、访问 zone、默认 WAN exposure
└── management         # API listen、可信源、rollback timeout
~~~

关键对象：

- **Interface**：UUID、当前 ifname、显示名称、类型、MAC/永久 MAC、父接口、成员、MTU、链路状态、地址分配、默认路由资格、所属 Zone 与所有权。物理接口可被新增纳管、编辑或移除管理；bridge 及其成员由 RouteForge 创建和维护。
- **Zone**：接口集合、输入策略、转发策略、服务例外。
- **FirewallPolicy**：源/目的 Zone、协议、端口、动作、日志、优先级。
- **PortForward**：WAN 端口、协议、目标 IP/端口、目标 Zone；这是允许 WAN 入站 DNAT 的唯一对象。
- **DHCPReservation**：MAC/DUID、固定地址、主机名、标签。
- **ChangeSet**：目标版本、校验、执行计划、快照、操作者、确认截止时间、结果。

## 7. 后端设计

### 接口管理与 WAN 选择

接口页面以发现列表展示所有可见网卡及其当前名称、MAC、驱动、链路状态、NetworkManager 连接、IP/路由和所有权。管理员可将未纳管的物理接口添加到 RouteForge 配置，并设置显示名称、用途（WAN、LAN bridge 端口或未分配）、MTU、地址方式和默认路由资格；删除仅解除 RouteForge 管理，不删除外部拥有的连接。

- WAN 配置引用 `Interface.id`，不以 `enp2s0` 等 ifname 作为持久化主键；应用时后端将 UUID 映射到发现到的设备与 NetworkManager profile。
- 新增 WAN 时可选择 DHCP 或静态 IPv4；静态模式配置地址、前缀、网关和 DNS，DHCP 模式可配置路由/DNS 覆盖策略。
- 接口重命名、设备缺失、MAC 与已记录身份不匹配时，系统应标记为“需要处理”，禁止静默绑定到另一张网卡，并提供重新绑定操作。
- 变更接口用途前必须检查它不是 bridge 成员、活动管理路径或被外部 NetworkManager profile 占用；涉及当前 WAN 或管理 LAN 的操作仍走 ChangeSet 的确认与自动回滚流程。
- MVP 支持一个已纳管 WAN；界面可管理多个候选物理接口，但不提供同时生效的多 WAN、负载均衡或策略路由。

### NetworkManager

职责是发现设备/连接，创建或更新 profile，管理 bridge 和 bridge port，设置 IPv4/IPv6 与默认路由，并订阅状态。

~~~text
WAN DHCP       -> ethernet connection, ipv4.method=auto
br-lan         -> bridge connection, ipv4.method=manual
LAN port       -> ethernet connection, controller=br-lan, port-type=bridge
LAN non-default-> ipv4.never-default=yes
~~~

Apply 前必须验证：接口存在、WAN/LAN 地址不重叠、bridge 不包含 WAN、DHCP 池属于 LAN CIDR，并保留至少一条管理路径。未来以 NetworkBackend 支持 systemd-networkd；同一接口不得被多个后端同时拥有。

### nftables

RouteForge 只拥有专属表，例如：

~~~text
table inet routeforge_filter
table ip routeforge_nat
~~~

仅替换专属表，绝不运行 flush ruleset，也不删除通用 table ip nat。渲染后先用 nft -c 或 JSON 等效方式校验。NAT 表实现 LAN→WAN masquerade；filter 表实现 Router input、Zone forward 和端口转发许可。规则采用原子 transaction，并通过稳定 comment/handle 建立审计映射。

### dnsmasq

RouteForge 生成独立 include，例如 /etc/dnsmasq.d/routeforge.conf，不覆盖管理员其他文件。MVP 示例：

~~~ini
interface=br-lan
bind-dynamic
dhcp-range=10.10.1.100,10.10.1.200,255.255.255.0,12h
dhcp-option=option:router,10.10.1.1
dhcp-option=option:dns-server,10.10.1.1
domain=lan
local=/lan/
domain-needed
bogus-priv
~~~

应用前运行 dnsmasq --test；随后重载并检查监听、租约与 DNS 探测。53 端口冲突必须显式报错。

## 8. Docker 共存策略

Docker 可能通过 iptables-nft 创建自己的 table ip filter、table ip nat 和 DOCKER* 链，并为 docker run -p / Compose ports 生成 DNAT。RouteForge 不复现这些规则，只施加 Zone 边界。

- Docker 决定容器端口是否已发布；RouteForge 决定哪个 Zone 可访问。
- 默认允许 LAN → Docker，默认拒绝 WAN → Docker。
- Docker 出网由 Docker → WAN 放行；Docker 的 SNAT/NAT 继续归 Docker。
- 公网暴露容器必须创建 RouteForge PortForward，并明确记录风险。
- Docker 网络发现仅用于展示与安全检查；不擅自重写容器网络。

Docker published-port DNAT 通常不限制入口接口；若不额外阻止 WAN → docker0，ports 可能导致意外公网暴露。回归测试必须覆盖 Docker 启动前后、重启、端口新增/删除。

## 9. 安全、事务与回滚

~~~text
Draft -> Validate -> Snapshot -> Apply -> Health check -> Pending confirmation
                              |                    |              |
                              +---- failure -------+              |
                                                   Rollback <--- timeout
                                                                    |
                                                              Confirm -> Commit
~~~

流程：

1. 校验数据模型、冲突、依赖与后端语法。
2. 保存 NetworkManager profile、RouteForge nft 表、dnsmasq include、sysctl 和运行态摘要。
3. 按网络、转发、防火墙/NAT、DHCP/DNS 的安全顺序应用。
4. 检查 br-lan 地址、默认路由、nftables 表、dnsmasq 健康。
5. 从 API 会话与可选 LAN 探针检查管理可达性。
6. 开启默认 60 秒确认窗口；确认后提交，超时或失败时逆序恢复快照。

安全要求：

- API 默认仅监听 LAN/Unix socket；WAN 必须显式开启。
- 破坏性操作需要 RBAC、审计和确认。
- 密钥、密码、PPPoE 凭据不可写入审计日志或明文导出。
- WAN input/forward 默认拒绝，按最小授权添加例外。
- 外部修改触发 drift 提示，由管理员选择导入、保留或覆盖。

## 10. MVP 功能

MVP 必须能将由 NetworkManager 管理的 Debian 主机可靠变为单 WAN / 单 LAN IPv4 路由器：

1. 发现网卡、NM profile、路由、nftables、dnsmasq、Docker 所有权，并提供接口纳管、用途分配与 WAN 选择。
2. 配置一个 DHCP WAN 与一个静态 IPv4 LAN bridge。
3. 管理 bridge ports、IPv4 forwarding、LAN→WAN masquerade。
4. 管理 dnsmasq DHCP/DNS、静态租约与本地域名。
5. 提供 LAN/WAN/Docker Zone，并实施默认策略。
6. 显示 Docker 容器、网络、published ports；默认阻断 WAN→Docker。
7. 草稿、校验、计划预览、应用、60 秒确认、自动回滚与审计。
8. 健康面板：接口、地址、路由、租约、DNS、nftables、Docker 状态。

## 11. API 建议

写操作使用 If-Match: generation 或等效字段，避免并发覆盖。

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | /api/v1/status | 聚合运行状态与健康度 |
| GET/PUT | /api/v1/config | 读取/替换草稿配置 |
| POST | /api/v1/changesets/validate | 校验并返回计划差异 |
| POST | /api/v1/changesets | 创建并应用暂存变更 |
| POST | /api/v1/changesets/{id}/confirm | 保留变更 |
| POST | /api/v1/changesets/{id}/rollback | 主动回滚 |
| GET | /api/v1/interfaces | 发现的接口与归属 |
| GET | /api/v1/zones | Zone 与有效策略 |
| GET | /api/v1/dhcp/leases | DHCP 租约 |
| GET | /api/v1/docker/services | 容器、网络、published ports |
| GET | /api/v1/audit | 配置与应用审计 |

## 12. 目录建议

~~~text
routeforge/
├── cmd/
│   ├── routeforged/
│   └── routeforgectl/
├── internal/
│   ├── api/               # HTTP, OpenAPI, auth
│   ├── domain/            # 数据模型与策略
│   ├── planner/           # desired -> execution plan
│   ├── transaction/       # snapshot, health, confirm, rollback
│   ├── backend/
│   │   ├── networkmanager/
│   │   ├── nftables/
│   │   ├── dnsmasq/
│   │   ├── docker/
│   │   └── systemd/
│   ├── discovery/
│   ├── store/             # GORM models + SQLite migrations/repository
│   └── audit/
├── web/                   # Vue 3 + TypeScript
├── packaging/             # systemd, Debian package
├── configs/               # 示例声明式配置
├── test/                  # fixtures, integration, e2e
└── docs/
~~~

## 13. 里程碑

> 执行进度更新：2026-09-06。**M6–M14 已完成代码与本地自动化测试闭环，等待外部 RC 门禁**。M5.4 的签名/SBOM 发布门禁继续适用于第二阶段；按既定范围不执行完整 Debian VM 生命周期演练，新增网络能力的真实 namespace 验证、在线漏洞扫描和正式密钥签名仍是 RC 发布前门禁。

| 里程碑 | 当前状态 | 已交付 | 尚未达到的退出条件 |
|---|---|---|---|
| M0：设计与实验环境 | 部分完成 | 项目规划、详细设计、SQLite 领域模型与基础测试工具链 | 威胁模型、OpenAPI 草案、可复现 Debian 13 网络实验环境 |
| M1：只读发现与状态面 | 基础切片完成 | 系统接口发现、MAC 身份绑定、状态/API、Interfaces/Dashboard 页面 | NetworkManager profile/路由/nftables/dnsmasq/Docker 完整发现、drift 与诊断包 |
| M2：单 WAN / LAN 基础路由 | 组件级完成 | 草稿编辑、WAN/LAN/DHCP/forwarding 模型、校验器、计划预览及已纳入安全事务的 Linux 工件 renderer/applier | —（端到端行为已由隔离 namespace/真实组件回归覆盖） |
| M3：安全应用机制 | **已完成** | 冻结 ChangeSet、快照/恢复、单活互斥、真实 Linux Participant、执行 API、健康探测、重启恢复、认证会话、CSRF、结构化审计、诊断脱敏、会话失联回滚及 namespace 故障注入 | — |
| M4：Docker 感知防火墙 | **已完成** | Docker 只读发现、Zone/PortForward 全链路、安全边界、独立恢复工厂、Docker 29.7.2 iptables/nftables 双后端生命周期及真实 TCP/UDP 回归 | — |
| M5：Beta 与扩展基础 | **已完成** | Debian 实验包、冷维护保护、离线恢复/迁移/降级保护、dpkg-root 回归、只读冲突预检、兼容矩阵、Apache-2.0/第三方声明、可复现制品、GPG 签名/SBOM 验证和安全基线审查 | — |
| M6：账户认证与前端架构 | **已完成** | 首次可信来源账户设置、Argon2id、登录限流、双期限会话、离线重置；Vue Router/Pinia/Naive UI、菜单、响应式双主题、ChangeSet/审计页面、Vitest/Playwright | — |
| M7：VLAN 与有线 Guest | **主要功能完成** | 通用 NetworkSegment、schema 3 迁移、CRUD、VLAN/网桥/NM、独立 dnsmasq scope、Guest 默认隔离、Web 管理 | 真实 namespace VLAN 流量回归 |
| M8：WireGuard | **主要功能完成** | 加密 SecretStore、只写私钥/PSK、CRUD/客户端配置、Zone/AllowedIPs 校验、NM+wg 参与者、加密快照与恢复 | 真实 WireGuard namespace 握手/流量回归 |
| M9：IPv6 PD/RA | **主要功能完成** | schema 5、API/校验、NM/dnsmasq/nft 双栈工件、Web 页面、稳定 subnet ID 动态前缀控制器与受管 nft 集合 | 真实 PD/RA 回归 |
| M10：PPPoE | **主要功能完成** | schema 6、只写加密密码、Ethernet/PPPoE uplink API/Web、NM keyfile 参与者、会话/地址/路由/DNS 健康检查 | 真实 PPPoE 对端回归 |
| M11：Multi-WAN/策略路由 | **主要功能完成** | schema 7、WAN group/策略 API/Web、稳定 fwmark/路由表、conntrack 粘性、加权/主备动态 map、3/2 抖动门限与审计 | 多出口真实分布、回程与探针回归 |
| M12：QoS/CAKE | **主要功能完成** | schema 8、每 WAN CAKE/IFB、外部 qdisc 拒绝、快照恢复、DSCP/网段/主机分类与 Web | 真实限速、IFB 清理回归 |
| M13：性能监控 | **已完成** | CPU/内存/load/接口/conntrack/nft/WireGuard/CAKE/WAN/ChangeSet 指标，15 分钟原始与 24 小时聚合、SSE/REST/loopback Prometheus、64 MiB 上限和 Web 面板 | — |
| M14：全阶段加固 | **代码完成，待 RC 门禁** | schema 1→9 迁移、运行态配置权威边界、离线网络秘密轮换、受管路由/QoS 删除清理、凭据注入防护、前端空值/响应式兼容、路由数据缓存、唯一 SPDX 标识、文档与全量自动化回归 | 新网络能力真实 namespace 门禁、在线漏洞源扫描与正式密钥签名 RC |

### 已完成批次：M3 安全应用闭环

- [x] M3.1：冻结配置与计划，持久化 ChangeSet、warning 确认和单活约束。
- [x] M3.2：拆分事务的快照、应用、健康检查和逆序恢复；快照在主机变更前持久化。
- [x] M3.3：实现可注入 `ChangeSetExecutionService`，支持确认、主动回滚及过期回滚入口。
- [x] M3.4：为 NetworkManager、sysctl、nftables、dnsmasq 实现 `transaction.Participant` 和 `ParticipantFactory`；回滚快照在任何主机变更前完成所有权与内容校验。
- [x] M3.5：在隔离 Debian network namespace 中将真实参与者注入执行服务；验证 LAN/WAN/forwarding/nftables/dnsmasq/DNS 健康检查、应用/健康/回滚失败、进程重启后的超时恢复、keyfile 权限及外部 nft 表所有权。
- [x] M3.6：接入守护进程并暴露 apply、confirm、rollback API；增加启动恢复、周期性超时回滚、并发申请、客户端断开及错误映射回归。
- [x] M3.7：增加 `audit_events`、可信请求操作者、诊断脱敏、哈希令牌管理会话、双提交 CSRF、Web keepalive，以及会话绑定确认与失联回滚。

M3 安全闭环已完成。所有改网入口必须继续通过 `ChangeSetExecutionService` 调用真实参与者，禁止新增绕过快照、认证、审计、确认窗口和自动回滚的路径。M4 已验证 Docker 生命周期与真实流量行为；生命周期保护使用稳定 WAN/LAN 边界，而非事件触发的后台规则写入，精确目标及成员刷新仍通过 ChangeSet。

### 已完成批次：M4 Docker 感知防火墙

- [x] M4.1：通过 Docker Engine Unix Socket 只读发现版本、网络、容器和 published ports；提供认证 API、不可用降级状态、端口暴露分类和 Web 概览，不修改 Docker 资源。
- [x] M4.2：建立 LAN/Docker/WAN 内置 Zone、有效成员 API 与 Web 策略矩阵；ChangeSet 应用时将当前 Docker bridge 加入规则，允许 LAN→Docker、Docker→WAN，拒绝 Docker→LAN、WAN→LAN 和 WAN→Docker；只替换 `routeforge_filter`/`routeforge_nat`，不修改 Docker 表、链、NAT 或网络。
- [x] M4.3：实现独立 PortForward GORM repository、generation/ChangeSet 锁、认证 CRUD API 和 Web 表单；校验 WAN UUID、TCP/UDP 端口唯一性、LAN 子网、Docker bridge/published target 及 Docker host-port 冲突；生成必须确认的 WAN exposure warning、稳定计划、RouteForge 专属 prerouting DNAT 和默认拒绝前的 filter 例外，并通过真实 namespace 应用/回滚验证。
- [x] M4.4：稳定 WAN 入站/外部→LAN 边界消除新建、自定义和重建 Docker bridge 的发现窗口；恢复工厂不再依赖当前 Docker target 或接口发现。新增离线静态探针、私有 dockerd namespace 套件，验证 Docker 不可用时应用默认策略、daemon restart、网络删除/重建、失效目标拒绝及不可用时快照回滚、TCP/UDP 的 LAN/容器出网、LAN 访问、WAN 默认拒绝/显式转发、外部 DNAT 不越权、Docker/RouteForge/外部表所有权。Docker 29.7.2 的 iptables 与原生 nftables 后端均通过。

### 已完成批次：M5 Beta 与扩展基础

- [x] M5.1：Debian amd64/arm64 包构建入口（本机 amd64 已执行验证）、版本输出、root systemd unit、保留管理员 conffile/令牌、默认不启动服务；daemon/维护排他锁、只读检查和 WAL 一致的离线 SQLite 备份；运行中、活动/未知状态及持有快照的失败变更阻止维护，移除/purge 保留状态和网络工件；非特权临时 dpkg root 覆盖安装、升级保护、配置保留、启用链接、备份、卸载/purge/重装、Web 冒烟和 unit 语法。
- [x] M5.2：SQLite 备份与私有 JSON 清单（SHA-256/字节数/schema/generation/表行数/排除资源）、临时副本只读校验及显式离线 restore；恢复前安全备份、WAL 整理、同目录原子替换、会话撤销/旧计划失效/generation 提升/审计；事务化 schema 0→1 迁移和未来 schema/包降级拒绝。覆盖清单损坏、活动/失败状态、异常替换、旧库迁移、WAL、真实 dpkg 降级拒绝和已安装 CLI 恢复；只恢复 SQLite，不覆盖宿主网络工件，不提供强制降级。
- [x] M5.3：完成只读部署 preflight（平台/PID 1/依赖/服务/端口/接口/nft/forwarding）、可信包安装前检查入口和兼容矩阵（networkd 无后端、目标双重管理不支持、分离管理为明确边界）。通过全量/race/vet、dpkg-root 生命周期、备份恢复、内嵌 Web 和预检回归。完整 Debian VM/PID 1 生命周期演练经范围决策不纳入当前版本验收；`test/vm/lifecycle.sh` 仅保留为可选实验工具。
- [x] M5.4：补齐 Apache-2.0/第三方许可证、SPDX 2.3 SBOM、固定 `SOURCE_DATE_EPOCH` 的可复现构建、GPG 分离签名与独立验签；新增威胁模型、安全基线脚本和审查记录。release 模式强制依赖、密钥和制品完整性检查，正式签名密钥只从外部 keyring 注入；不要求第三方渗透测试或 VM 生命周期验收。临时 GPG 密钥双次构建、错误公钥和篡改制品测试已通过。

### M0：设计与实验环境

- 固化规划、威胁模型、配置 schema、OpenAPI 草案。
- 建立 Debian 13 + NetworkManager + Docker 可复现虚拟测试环境。
- 定义资源所有权、命名规则和 drift 策略。

### M1：只读发现与状态面

- 实现接口、NM profile、路由、nftables、dnsmasq、Docker 发现。
- Vue Web UI/CLI 展示真实拓扑，不写系统。
- 保存基线快照与诊断包。

### M2：单 WAN / LAN 基础路由

- 接口管理：新增/移除纳管接口、配置 WAN DHCP/静态 IPv4、选择 WAN，以及网卡身份变更告警与重新绑定。
- NetworkManager bridge 与地址配置。
- IPv4 forwarding、RouteForge 专属 nftables NAT/filter 表。
- dnsmasq DHCP/DNS 生成、校验、重载。

### M3：安全应用机制

- ChangeSet、计划预览、快照、健康检查、确认超时、回滚。
- 审计日志、配置导入/导出、管理会话保活。

### M4：Docker 感知防火墙

- Docker 网络与 published ports 只读发现。
- LAN/Docker/WAN Zone 策略，默认阻断 WAN。
- 显式端口转发与 Docker 生命周期回归测试。

### M5：Beta 与扩展基础

- Debian 包、升级/卸载、备份恢复。
- systemd-networkd 兼容边界与安装前预检。
- 文档、样例、签名发布、SBOM 和安全审查。

后续版本依次扩展 VLAN/Guest、WireGuard、IPv6 PD/RA、PPPoE、Multi-WAN/策略路由、QoS/CAKE、监控与 Prometheus。

### 第二阶段（规划）

- [x] M6：首次启动账户设置、Argon2id、会话/CSRF/限流与离线重置。
- [x] M6：Vue Router、Pinia、Naive UI、模块菜单、设计令牌和浅色/深色主题。
- [x] M7：VLAN/Guest 主要功能；待补真实 namespace 流量门禁。
- [x] M8：WireGuard 主要功能；待补真实握手/流量门禁。
- [x] M9：IPv6 PD/RA 主要功能（含动态前缀控制器）；待真实 PD/RA 门禁。
- [x] M10：PPPoE 主要功能；待真实对端门禁。
- [x] M11：Multi-WAN 与策略路由主要功能；待真实多出口门禁。
- [x] M12：QoS/CAKE 主要功能；待真实 tc/IFB 门禁。
- [x] M13：内存型性能面板、认证 REST/SSE 与 loopback Prometheus。
- [ ] M14：完成 RC 安全/迁移/恢复收口并运行专用 Linux 网络能力门禁。

## 14. 测试与发布规划

### 测试层次

- **单元测试**：CIDR 重叠、Zone 矩阵、规则编译、变更规划、回滚状态机。
- **契约测试**：NetworkBackend、FirewallBackend、DHCPBackend 使用统一 fixtures。
- **集成测试**：network namespace 与受控 Linux 组件 fixture 验证 bridge、转发、NAT、dnsmasq、nftables 原子加载；不以完整 VM 作为当前版本门槛。
- **Docker 回归**：容器出网、LAN→published port 成功、WAN→published port 失败、显式转发成功；覆盖 Docker restart。
- **故障注入**：dnsmasq/nft 语法错误、WAN 丢失、客户端断开、确认超时、部分后端失败。
- **端到端测试**：虚拟或真实 WAN、LAN client、Docker service 的全链路验证。

### 发布策略

1. 每次发布提供签名 Debian 包、SBOM、版本化数据库迁移和回滚说明。
2. 先进入 lab/canary 通道，只支持明确的 Debian 13 + NetworkManager 组合。
3. 安装前预检：网络管理者、防火墙冲突、Docker、53 端口占用、远程管理风险。
4. 升级遵循“先备份、后迁移、可回退”；安装脚本禁止执行全局 flush ruleset。
5. 稳定版必须通过 Docker 共存、断电恢复、配置回滚、远程管理恢复演练。

## 15. 成功标准

在 Debian 13 / NetworkManager 首发环境中，管理员可安全创建 br-lan、分配 10.10.1.0/24、提供 DHCP/DNS，并让 LAN 稳定访问 WAN；Docker 容器可正常出网，LAN 可访问已发布服务，而未经显式规则的 WAN 无法访问 Docker 或 LAN。任何使管理路径失效的未确认变更，都必须在规定时间内自动恢复。

RouteForge 的价值在于安全、一致、可观察的控制平面，而不是重新实现 Linux 网络本身。
