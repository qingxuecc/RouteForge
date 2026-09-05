# RouteForge 详细设计（MVP）

> 版本：0.1  
> 依据：`ROUTEFORGE_PROJECT_PLAN.md`  
> 范围：Debian 13 + NetworkManager 的单 WAN、单 LAN IPv4 路由器；Vue 3 + TypeScript Web UI。

## 1. 设计目标与边界

RouteForge 是 Linux 原生网络组件的控制平面。它保存期望状态、生成变更计划，并以可确认、可回滚的事务安全地调用 NetworkManager、nftables、dnsmasq 和 systemd。它不替换这些组件，也不接管 Docker 的规则表。

MVP 只有一个生效 WAN，但可以发现并纳管多个物理接口。WAN 的持久化引用是 RouteForge 的接口 UUID，绝不以 `enp2s0` 一类易变的 Linux 接口名称为主键。

### 1.1 运行前提

- 主机由 NetworkManager 管理网络；RouteForge 启动前检测并拒绝与 systemd-networkd、ifupdown 对同一接口的冲突管理。
- nftables 可用，且不存在 firewalld/ufw 作为活跃主防火墙控制面。
- dnsmasq 和 systemd 可用；Docker 可选。
- API 默认监听 Unix socket 与 LAN 地址，WAN 监听需独立、显式配置。

### 1.2 资源所有权

| 资源 | RouteForge 行为 | 禁止行为 |
|---|---|---|
| NetworkManager profile | 仅创建/修改带 `routeforge:` 标记的 profile | 修改外部 profile 或以接口名猜测其归属 |
| nftables | 仅原子替换 `routeforge_filter` 与 `routeforge_nat` 表 | `flush ruleset`、删除 Docker 表或链 |
| dnsmasq | 仅写入独立 include 文件 | 覆盖主配置或其他 include |
| sysctl | 仅管理 `net.ipv4.ip_forward` 的专属 drop-in | 覆盖无关内核参数 |
| Docker | 只读发现网络、容器和 published ports | 重建 Docker 网络、重写 Docker 规则 |

## 2. 组件与调用关系

~~~text
Vue 3 SPA / CLI
       │ HTTPS 或 Unix socket
       ▼
HTTP API ── Auth / RBAC / If-Match
       ▼
Application service
 ├─ Config repository (SQLite)
 ├─ Discovery service
 ├─ Validator ── Planner
 └─ ChangeSet transaction
       ├─ NetworkBackend      → NetworkManager D-Bus
       ├─ FirewallBackend     → nft JSON / nft
       ├─ DHCPBackend         → dnsmasq + systemd
       └─ Health checker      → kernel/NM/dnsmasq/API session
~~~

守护进程将运行态与期望状态分离。发现服务周期性刷新运行态；写请求只改草稿；只有 ChangeSet 事务可以改动操作系统。

## 3. Go 模块设计

~~~text
cmd/
  routeforged/             # 配置装载、依赖注入、HTTP 与后台任务
  routeforgectl/           # API 客户端 CLI
internal/
  api/                     # Gin/OpenAPI handler、认证、中间件、DTO
  domain/                  # 实体、枚举、不变量、领域错误
  service/                 # 草稿、接口管理、ChangeSet 编排
  discovery/               # 聚合观察态与 drift 检测
  planner/                 # desired config -> 有序 PlanStep
  transaction/             # snapshot、apply、health、confirm、rollback
  backend/
    networkmanager/        # D-Bus 优先，nmcli 兼容实现
    nftables/              # 专属表渲染、校验、加载、恢复
    dnsmasq/               # include 渲染、测试、重载、租约读取
    docker/                # 只读 Docker API / CLI 发现
    systemd/               # 服务状态、重载、sysctl
  store/                   # GORM models、SQLite repository 和 migrations
  audit/                   # 结构化审计写入与查询
  security/                # 密钥脱敏、令牌会话、权限
web/                       # Vue 3 SPA
~~~

后端适配均实现接口，业务层不可依赖 nmcli 文本输出：

~~~go
type NetworkBackend interface {
    Discover(ctx context.Context) ([]ObservedInterface, error)
    Validate(ctx context.Context, target NetworkSpec) ([]Diagnostic, error)
    Snapshot(ctx context.Context) (NetworkSnapshot, error)
    Apply(ctx context.Context, changes []NetworkChange) error
    Restore(ctx context.Context, snapshot NetworkSnapshot) error
}

type FirewallBackend interface { Validate(context.Context, FirewallSpec) ([]Diagnostic, error); Snapshot(context.Context) (FirewallSnapshot, error); Apply(context.Context, FirewallSpec) error; Restore(context.Context, FirewallSnapshot) error }
type DHCPBackend interface { Validate(context.Context, DHCPDNSConfig) ([]Diagnostic, error); Snapshot(context.Context) (DHCPSnapshot, error); Apply(context.Context, DHCPDNSConfig) error; Restore(context.Context, DHCPSnapshot) error }
~~~

## 4. 领域模型与持久化

### 4.1 配置文档

`router_configs` 表每次保存完整期望配置 JSON，并以 `generation` 实现乐观并发；`active=1` 是已确认版本，`draft=1` 是当前可编辑版本。配置中所有引用均为 UUID。

~~~json
{
  "id": "8a7d…", "generation": 12,
  "interfaces": [{
    "id": "c45b…", "kind": "physical", "displayName": "Primary uplink",
    "identity": {"permanentMac": "52:54:00:12:34:56"},
    "observedIfname": "enp2s0", "purpose": "wan", "managed": true,
    "mtu": 1500, "ipv4": {"method": "dhcp"}, "defaultRoute": true,
    "zoneId": "wan-zone"
  }],
  "zones": [{"id": "wan-zone", "name": "WAN", "kind": "wan"}],
  "management": {"rollbackTimeoutSeconds": 60, "listen": ["lan", "unix"]}
}
~~~

`observedIfname` 只用于展示和本次应用。`identity.permanentMac` 是物理网卡的主要匹配键；首次纳管记录它，同时记录驱动、PCI 路径和当前 MAC 作为辅助诊断信息。若发现不到永久 MAC，接口不能被用于 WAN，除非管理员完成显式重新绑定。

### 4.2 核心实体

| 实体 | 必填字段 | 关键约束 |
|---|---|---|
| Interface | id、kind、purpose、managed | MVP 的 physical/bridge；一个 WAN purpose；WAN 不得为 bridge member |
| IPv4Config | method | DHCP 或 static；static 必有 CIDR，WAN static 必有网关 |
| Zone | id、name、kind | MVP 内置 WAN/LAN/Docker；名称唯一 |
| DHCP Scope | interfaceId、range、lease | 仅关联 LAN bridge；范围完全位于 LAN CIDR 且不包含路由器地址 |
| PortForward | id、name、wanInterfaceId、protocol、externalPort、targetZone、targetIp、targetPort | WAN 使用稳定 UUID；目标属于 LAN/Docker；同 WAN 的协议/外部端口不重叠 |
| ChangeSet | id、baseGeneration、state | 只允许从已验证草稿创建；状态单向迁移 |

### 4.3 SQLite 表

| 表 | 用途 |
|---|---|
| `router_configs` | 已确认及草稿配置版本 |
| `changesets` | 校验结果、计划、状态、确认截止时间、错误摘要 |
| `snapshots` | 加密/压缩的各后端恢复材料与摘要 |
| `audit_events` | 操作者、动作、对象、前后 generation、结果、脱敏详情 |
| `interface_bindings` | RouteForge 接口 UUID 与永久 MAC/最后观察结果 |
| `port_forwards` | 显式 WAN 入站 DNAT 草稿；唯一约束为 WAN、协议和外部端口 |
| `management_sessions` | SHA-256 哈希后的会话/CSRF 令牌、来源、过期时间、最后活动时间 |

所有数据库访问经 GORM repository 完成，写入使用 SQLite transaction；为保持无 CGO 单二进制，SQLite dialect 使用 `modernc.org/sqlite`。配置内容、计划及诊断采用 JSON。密码和令牌不写入 JSON、快照或审计详情。

## 5. 接口管理设计

### 5.1 发现与身份绑定

发现任务启动时执行一次，此后每 10 秒更新链路/IP/路由状态，每 60 秒刷新完整 NM profile 与 Docker 状态。`GET /interfaces` 合并设备、NM profile、路由与 RouteForge 绑定关系，给每张卡标记：`unmanaged`、`managed`、`external`、`missing` 或 `identity_mismatch`。

纳管流程：选择发现到的物理卡 → 校验未被 bridge/外部连接占用 → 创建 Interface UUID 并记录永久 MAC → 保存草稿。尚未应用前不会创建或改动 NM profile。

匹配优先级：永久 MAC 完全匹配；若无匹配则状态为 `missing`；发现同 UUID 的当前 MAC、PCI 路径或 ifname 异常时为 `identity_mismatch`。系统绝不自动迁移到另一张同名卡。管理员必须通过重新绑定操作选择一张已发现设备，该动作创建 ChangeSet 并保留审计。

### 5.2 用途转换规则

| 目标用途 | 前置条件 | 结果 |
|---|---|---|
| WAN | 物理接口、非 bridge member、唯一 WAN、身份正常 | 创建 DHCP/static ethernet profile，加入 WAN zone |
| LAN bridge port | 物理接口、非 WAN、非外部 profile 占用 | 创建 bridge-port profile，IPv4 禁用 |
| 未分配 | 非当前管理路径 | 停用并删除 RouteForge profile；不碰外部 profile |
| bridge | RouteForge 创建 | bridge 自己持有 LAN IPv4 与 DHCP scope |

涉及当前 WAN、承载 API 的 LAN bridge 或 bridge member 的删除/转换均为高风险，必须执行完整 ChangeSet、健康检查与确认窗口。

## 6. 校验器与变更计划

校验器返回 `error`、`warning`、`info` 三个级别诊断。`error` 阻止应用，`warning` 需要前端显式确认。

必检规则：恰好一个已启用 WAN；WAN 和 LAN 子网不重叠；bridge 不包含 WAN；LAN bridge 有静态 CIDR；DHCP 池、保留地址属于 LAN CIDR 且无冲突；端口转发无重复；物理接口身份正常；53 端口可用；没有 firewall ownership 冲突；管理会话仍有预计访问路径。

Planner 只接受已经通过领域校验的草稿，输出稳定排序步骤：

1. 检查当前 generation、接口身份、依赖服务和外部所有权。
2. 取得 NetworkManager、RouteForge nft 表、dnsmasq include、sysctl 的快照。
3. 创建/更新 bridge、bridge ports、WAN profile 与地址配置。
4. 开启 IPv4 forwarding。
5. 渲染并语法检查 RouteForge nftables 表，原子加载。
6. 渲染 dnsmasq include，执行 `dnsmasq --test`，重启 dnsmasq（SIGHUP 不会重新读取主配置）。
7. 执行健康检查，进入等待确认。

计划每一步包含 `id`、`kind`、`summary`、`risk`、`resourceIds`、`reversible` 和展示用 diff。前端不得把展示用 diff 作为执行指令。

## 7. ChangeSet 事务与恢复

状态机：`draft → validated → applying → pending_confirmation → confirmed`；任何执行或健康检查错误转到 `rolling_back → rolled_back`，不可恢复错误为 `failed`。确认超时由持久化 deadline 驱动，守护进程重启后继续执行回滚。

应用互斥：同一时间仅一个 ChangeSet 可处于 `applying` 或 `pending_confirmation`。创建时 `baseGeneration` 必须等于 active generation；否则返回 `409 generation_conflict`。

恢复严格反序：停止/恢复 dnsmasq include → 恢复 RouteForge nft 表 → 恢复 sysctl → 恢复 NetworkManager profiles。每个恢复步骤单独审计；某一步失败继续尝试剩余步骤，并将系统置为 `degraded`，提示本地控制台修复。

健康检查依次验证：绑定接口身份、LAN bridge 存在且持有预期地址、WAN 默认路由、`ip_forward=1`、两张 RouteForge nft 表、dnsmasq active/监听 LAN 地址、DNS 本地查询；若本次变更会影响 API 路径，还须验证当前会话的带签名 keepalive 回调。检查只验证本机可观测事实，不把互联网 ping 作为提交条件。

## 8. 后端实现细节

### 8.1 NetworkManager

RouteForge profile 的 connection id 格式为 `routeforge:<interface-uuid>`，并在 profile data 中保存 `routeforge.interface-id`。WAN DHCP profile 使用 `ipv4.method=auto`；静态 WAN 使用 `manual`、地址、网关与 DNS；LAN bridge 使用 `type=bridge`、`ipv4.method=manual`；端口 profile 设置 controller 与 bridge port-type。所有非 WAN profile 设置 `ipv4.never-default=yes`。

Apply 前后以 D-Bus 读取设备、连接与激活状态。nmcli 适配仅做兼容层，命令参数使用结构化数据构建，不解析人类可读表格。

### 8.2 nftables

RouteForge 只写：`table inet routeforge_filter` 与 `table ip routeforge_nat`。生成规则使用接口实际 ifname，但在每次配置变更和发现到接口重命名时重新渲染；每条规则有 `comment "routeforge:<resource-uuid>"`。

filter 的 forward base chain 使用 `priority filter + 10`，确保 Docker 自有 filter 链之后仍可施加 RouteForge Zone 边界；全局 `policy accept` 避免接管与 WAN/LAN 无关的未知接口流量。规则先允许已建立连接、LAN→WAN、Docker→WAN、LAN→Docker，再插入逐条 PortForward 精确例外，最后拒绝 Docker→LAN、WAN→LAN、WAN→Docker 及稳定接口边界上的未授权流量。input 链先允许 established/related 回包，再允许 LAN 的 DHCP/DNS/HTTP/HTTPS，拒绝其他 LAN 输入及 WAN 主动输入。`routeforge_nat` 的 prerouting 使用 `priority dstnat - 10`，使显式 DNAT 在 Docker dstnat 之前执行；postrouting 只实现 LAN→WAN masquerade，Docker SNAT 始终由 Docker 管理。加载前 `nft -c -f`，加载使用单一 atomic script，绝不全局 flush。

### 8.3 dnsmasq 与 sysctl

仅生成 `/etc/dnsmasq.d/routeforge.conf`，用临时文件验证后原子替换。内容绑定 LAN bridge，包含 DHCP pool、router/DNS option、本地域与上游 DNS。重启后通过 systemd active 状态、socket 监听与本地 DNS 查询验证；不能使用只发送 SIGHUP 的 reload，因为 dnsmasq 不会据此重新读取主配置。IPv4 forwarding 采用 `/etc/sysctl.d/90-routeforge.conf`；写入及 `sysctl --system` 之前均纳入快照。

### 8.4 Docker

通过 Docker API 或只读 CLI 获取 networks、containers、published ports。Docker zone 由 docker0 或发现到的 Docker bridge CIDR 表示，不能由 UI 直接改写 Docker 网络。若有 published port，WAN→Docker 仍必须被 RouteForge 显式拒绝，只有对应 PortForward 才放行。

M4.1 采用 Docker Engine HTTP API 的 Unix Socket 直连实现，不依赖或执行 Docker CLI。读取 `/version`、`/networks` 和 `/containers/json?all=1`，响应限制为 16 MiB 并使用请求超时；输出按名称和端口稳定排序。`0.0.0.0`、`::` 或空 HostIP 标记为 `all_interfaces`，loopback 与指定地址分别标记。Engine 不存在或不可访问是可观察的 unavailable 状态，不能触发 Docker 启停或任何写操作。

M4.2 将 bridge driver 网络映射为 Docker Zone 成员：优先读取 `com.docker.network.bridge.name`，默认 bridge 使用 `docker0`，其他合法 network ID 映射为 Docker 的 `br-<12位ID>` 接口名。`GET /zones` 返回三个内置 Zone、运行态成员、六条跨区默认策略和所有权声明。ChangeSet participant factory 在任何主机变更前重新读取 Docker 成员并渲染规则；异常响应会阻止应用，Engine 明确不可用则按可选组件处理为空 Zone（Docker target 的新应用仍会拒绝）。

M4.3 的 PortForward 只修改配置草稿，使用 `If-Match` generation 和 active ChangeSet 锁防止覆盖。LAN target 必须是 LAN CIDR 内且不是路由器地址；Docker target 必须精确匹配 bridge 网络上的容器 IPv4、协议和已发布 container port。Docker 已在非 loopback 地址占用相同 host protocol/port 时，除非它正是同一 Docker target，否则拒绝保存并在应用前再次拒绝。规划器为每条规则生成高风险 `wan_port_exposure` warning；冻结后 nftables participant 才会通过既有快照、原子加载、健康检查、确认和回滚闭环应用 DNAT 与 filter 例外。

DNAT 仅匹配从配置 WAN 进入、目的地址属于本机（`fib daddr type local`）且协议/外部端口一致的流量。filter 例外同时匹配 WAN、目标 bridge、目标 IPv4/端口、`ct status dnat` 和 conntrack 原始目的端口，避免将直接路由到目标服务的流量误认为显式端口转发。

M4.4 用两个稳定边界补齐动态拓扑安全：在显式例外之后拒绝 `iifname WAN`，以及 `iifname != LAN && oifname LAN`。新建、自定义命名或重建的 Docker bridge 从首个数据包起即受默认拒绝保护，不依赖 Engine 在线、事件到达或轮询周期。生命周期协调因此无需后台越过 ChangeSet 写规则；成员列表随发现更新，失效成员和精确转发在下一次 ChangeSet 中更新。显式目标 IP 不自动重绑；已有连接遵循 established/related 策略。

恢复路径通过 Linux `BuildForRestore` 直接构造四类快照恢复参与者，只使用固定后端路径，不重新发现接口、不重新渲染配置或验证 Docker target。所有权和快照内容校验仍由各参与者执行，Docker 不可用或目标消失时仍可恢复此前持久化快照。

`scripts/test-m44-integration.sh` 在两套独立 root network/mount/PID namespace 中验证真实 Docker iptables/nftables 后端，预配置 LAN/WAN fixture、导入本地静态 TCP/UDP 探针镜像，所有 RouteForge 规则写入经真实 ChangeSet 执行服务。覆盖出网、LAN 访问、默认拒绝、显式转发、其他 DNAT 不越权、daemon 重启、网络删除/重建、目标失效及快照恢复、Docker/外部规则所有权。部署前需由管理员处理全局 FORWARD DROP 等其他防火墙冲突；RouteForge 不修改 Docker 配置或覆盖外部 DROP。参考 [Docker 防火墙共存说明](https://docs.docker.com/engine/network/packet-filtering-firewalls/)。

## 9. REST API

所有 JSON API 位于 `/api/v1`，错误统一为：`{"code":"...","message":"...","details":[...]}`。修改草稿的请求须带 `If-Match: <generation>`；ChangeSet 执行动作通过持久化状态机的原子迁移控制并发。除登录外都要求管理员会话。`GET` 响应可使用 `ETag` 表示 generation。

| 方法 | 路径 | 行为 |
|---|---|---|
| POST | `/session` | 使用启动令牌建立短期管理员会话 |
| POST | `/session/keepalive` | 延长活动管理会话；浏览器请求须通过 CSRF 校验 |
| DELETE | `/session` | 注销管理会话；关联的未确认 ChangeSet 将被恢复调度器回滚 |
| GET | `/status` | 返回健康、活动 ChangeSet、配置 generation 与组件摘要 |
| GET | `/config` | 获取草稿；`?version=active` 获取已确认配置 |
| PUT | `/config` | 整体替换草稿，检查 If-Match |
| GET | `/interfaces` | 返回发现态、绑定态、可用操作与 ownership |
| POST | `/interfaces/{id}/manage` | 将已发现物理接口加入草稿管理 |
| PATCH | `/interfaces/{id}` | 更新显示名、用途、MTU、IPv4 和 zone |
| POST | `/interfaces/{id}/rebind` | 显式绑定到 `observedDeviceId` |
| POST | `/interfaces/{id}/unmanage` | 解除 RouteForge 管理，需 generation |
| POST | `/changesets/validate` | 校验草稿并返回诊断与 plan |
| POST | `/changesets` | 冻结已经校验的配置与计划，不修改主机 |
| GET | `/changesets/{id}` | 查询步骤、倒计时、健康和审计摘要 |
| POST | `/changesets/{id}/apply` | 快照并执行冻结的变更，返回 pending ChangeSet |
| POST | `/changesets/{id}/confirm` | 保留已应用变更 |
| POST | `/changesets/{id}/rollback` | 请求主动回滚 |
| GET | `/dhcp/leases` | dnsmasq 租约及静态保留关联 |
| GET | `/docker/services` | Docker 网络、容器和 published ports |
| GET | `/zones` | LAN/Docker/WAN 运行态成员、默认转发矩阵和 nftables 所有权 |
| GET/POST | `/port-forwards` | 列出或创建显式 WAN 入站草稿；创建检查 If-Match |
| PUT/DELETE | `/port-forwards/{id}` | 更新或删除端口转发草稿；检查 If-Match |
| GET | `/audit?limit=50` | 按时间倒序查询最新审计记录，单次最多 100 条 |

接口纳管请求示例：

~~~json
POST /api/v1/interfaces/obs-7/manage
If-Match: 12

{"displayName":"Primary uplink","purpose":"wan","ipv4":{"method":"dhcp"},"defaultRoute":true}
~~~

返回 `202` 和已更新草稿。此操作不直接改动网络；用户需验证并创建 ChangeSet。

## 10. Vue 3 + TypeScript 前端

使用 Vite、Vue 3、TypeScript、Vue Router、Pinia 与 OpenAPI 生成的类型化 API client。所有可编辑内容保存为前端草稿副本；切换页面不隐式应用。请求层统一处理 ETag、`409` 冲突、会话过期与结构化诊断。

页面：

| 路由 | 功能 |
|---|---|
| `/dashboard` | 健康概览、活动变更、接口/路由/DNS/Docker 摘要 |
| `/interfaces` | 发现接口列表、纳管、用途配置、WAN 标识与重新绑定 |
| `/network/lan` | bridge、LAN CIDR、bridge ports、IPv4 forwarding |
| `/firewall` | Zone 矩阵、NAT、端口转发与风险提示 |
| `/dhcp-dns` | DHCP 地址池、保留地址、DNS 域与上游 DNS |
| `/docker` | 只读网络、容器和 published ports，展示 WAN 暴露状态 |
| `/changesets/:id` | 执行步骤、健康详情、60 秒倒计时、确认/回滚 |
| `/audit` | 操作与系统审计 |

接口列表分“已纳管”“可纳管”“需要处理”三组。WAN 编辑器提供 DHCP/静态切换；静态字段包括地址、前缀、网关、DNS。`identity_mismatch` 禁用应用按钮，只有重新绑定完成后可继续。高风险保存显示受影响接口、预计断连风险和确认倒计时说明。

## 11. 认证、授权与审计

MVP 使用权限不高于 `0600` 的本地管理员启动令牌文件。启动令牌只在建立会话时校验，不写入数据库或日志；数据库仅保存随机会话令牌和 CSRF token 的 SHA-256 摘要。浏览器会话使用 HttpOnly、SameSite=Strict cookie，CSRF 使用双提交 token；经 HTTPS 反向代理对外监听时强制启用 Secure cookie，未启用时服务只允许监听 loopback。首次仅实现固定 `admin` actor，后续账户体系再引入 Argon2id 密码哈希和 `viewer`、`operator` 角色。

管理会话默认 20 秒失效，Web UI 按剩余 TTL 的约三分之一发送 keepalive 并刷新 cookie。ChangeSet 应用时持久化当前 session id，只有同一活动会话可以确认；会话被注销、失效或丢失时，恢复调度器不等待 60 秒确认截止，立即进入持久化回滚流程。服务端 actor、来源和 request id 全部来自认证中间件上下文，不接收客户端提交的身份字段。

审计事件含时间、actor、来源 IP/transport、request id、动作、对象、变更前后 generation、结果和 ChangeSet id；配置敏感字段仅记录 `redacted`。日志不得包含密码、会话令牌或未来的 PPPoE 凭据。

## 12. Drift、故障与可观测性

发现服务将观察态与 active config 比较。RouteForge 资源被外部修改时生成 drift：`detected`、`acknowledged`、`imported` 或 `overridden`。默认不自动覆盖；应用前若相关 drift 未处理则阻止创建 ChangeSet。

健康状态为 `healthy`、`degraded`、`failed`、`unknown`。守护进程以结构化日志输出 request id、changeset id 和 backend step；提供 `/status` 给 UI 和监控读取，MVP 不承诺 Prometheus 指标。

## 13. 测试与验收

### M5.1 交付与维护边界

Debian 构建入口 `scripts/build-deb.sh` 在普通内嵌 Web 构建之后装配二进制、systemd unit、conffile 和 maintainer scripts；共享片段在构建时写入各 script，安装时不执行任意 `/etc` shell 配置。默认只配置、不启动/重启/enable；管理员显式启动 root service，默认 loopback。unit 固定 state/token/runtime 路径，通过 `StateDirectory`、`UMask`、`NoNewPrivileges`、`PrivateTmp` 提供基础限制，保持网络后端必须的写能力。当前通过离线 unit 语法、dpkg-root 和自动化回归验证；完整 PID 1/VM 兼容性不属于当前版本验收范围。

daemon 在打开 SQLite 前获取规范化路径上的排他文件锁，离线维护使用同一锁；锁文件不 unlink，防止其他进程锁住旧 inode。启动与维护只接受文件系统路径，拒绝 SQLite URI/DSN。`maintenance check` 和 `backup` 使用只读 GORM 连接，不调用 migration；quick_check、外键、schema、活动/未知状态、持有快照的失败变更未通过则拒绝维护。`VACUUM INTO` 将 committed WAL 合并到独立 0600 备份，文件和目录同步落盘，备份目录必须私有。

包维护要求 daemon 已停机、没有待恢复变更；拒绝时不自动替用户确认、回滚、重启或改写状态。冷升级在数据库迁移前备份；配置/令牌保留，不并发启动服务。移除时离线清理 enablement 链接，保留数据库和宿主网络工件；purge 删除 conffile/生成令牌但仍保留状态/备份，避免隐式断网或不可恢复数据删除。M5.4 已补齐 Apache-2.0、第三方声明、SPDX 2.3 SBOM、可复现构建、GPG 分离签名/验签和安全审查；alpha 实验包仍未签名，Beta 必须经过 `scripts/release.sh` 门禁。维护方式及 Debian/SQLite 参考见 `packaging/INSTALL.md`。

### M5.2 备份恢复与版本化迁移

备份以 `.db` 和最后写入的 `.db.json` 组成完整集合。清单 format 1 记录 scope、时间、schema、generation、大小、SHA-256、八张应用表行数与排除资源；文件 0600、目录 0700。`verify` 在私有临时副本上进行摘要、元数据、SQLite/外键及恢复状态检查；拒绝无清单、未来格式/schema、符号链接、公开权限和任何 SQLite sidecar。摘要仅用于完整性，不承担签名或可信来源证明。

`restore` 要求共享排他锁和 `-acknowledge-state-only`。源和目标必须都可维护；临时副本在目标目录边复制边计算摘要，迁移不触碰原库。恢复状态事务注销管理会话、使 validated 计划失效并清理其快照，保留终态历史，将 generation 设为源/目标最大值加一并写入 restore 审计。存在原库时先生成带清单的安全备份，再由 SQLite checkpoint WAL、切换 DELETE journal，关闭连接与同步文件，最终同目录原子替换和同步目录。替换前失败保留原逻辑状态，替换后目录同步失败单独报告持久性不确定；真实断电测试仍未完成。

恢复只写数据库，不调用 NetworkManager/nftables/dnsmasq/sysctl/Docker/systemd，不替换 token 或 service config。数据库中的历史工件快照不会执行，启动不会重新应用历史期望配置；管理员重新登录后必须基于当前拓扑创建新 ChangeSet。恢复库与现网可能不一致，不声称全主机恢复。具体步骤与失败边界见 `packaging/BACKUP_RESTORE.md`。

`store.Migrate` 将旧版无账本数据库作为 schema 0，通过有序迁移事务导入 schema 1；DDL/种子数据/user_version 原子提交，未来或负数版本在 DDL 前拒绝。包构建注入自身版本，在 preinst、old-prerm upgrade 与 new-prerm failed-upgrade 检查降级，避免 dpkg fallback 跳过保护。仅支持当前软件导入历史数据，不支持 schema 降级；无法追溯保证未实现检查的旧二进制/包或绕过机制的 root 操作。

### M5.3 只读部署预检与兼容边界

范围决策：当前版本不要求执行完整 Debian VM/PID 1 生命周期验收。以下 VM 入口仅作为未来或管理员自愿实验工具保留，不影响 M5.3 完成状态；M5.3 的交付标准是只读预检、兼容矩阵、边界说明及现有自动化回归。

`internal/preflight` 将报告、平台/依赖、服务和网络探针分开；通过可注入 reader/runner 测试，只执行固定只读命令，每个命令有 3 秒超时，总体默认 30 秒。CLI 不需要 token、不打开数据库、不操作排他锁、不写服务或网络；输出结构化 pass/warning/blocked，无法观测时明确阻断，而不是假定无冲突。端口占用、其他 manager active 等不能证明目标重叠，只给人工复核 warning。目标接口所有权、完整 nft/iptables 规则、dnsmasq include 和 raw DHCP socket 仍是明确未覆盖项。

`scripts/preflight-deb.sh` 对可信本机构架包做安装前只读检查，不执行 maintscripts。普通 Depends 在 fresh preinst 不能假定可用，因此不将完整预检嵌入 preinst，也不设置阻断启动恢复的 ExecStartPre。原有冷维护保护独立保留；预检不是 ChangeSet 应用授权。networkd 没有实际后端，同接口双重管理不支持，分离接口共存不声称已验证。

`test/vm/lifecycle.sh`/`common.sh` 仅在 root、完整 VM、Debian 13/systemd PID 1 与私有显式授权标记全部满足时运行。该脚本是可选实验工具，不属于当前版本验收、默认回归或发布门禁；当前版本不要求执行完整 VM，M5.3 的完成依据是只读预检、兼容矩阵、隔离组件和 dpkg-root 回归。不应用 ChangeSet。

### M5.4 签名发布与安全基线

`scripts/release.sh` 固定版本、目标架构和 `SOURCE_DATE_EPOCH`，调用内嵌 Web 构建、Debian 装配、`generate-sbom.py` 和 `create-manifest.py`，最后用外部 GPG keyring 的完整指纹生成 ASCII-armored 分离签名、公钥和指纹文件。release 目录拒绝复用非空目录；`verify-release.sh` 在临时 keyring 中校验每个制品、manifest、SHA-256、SBOM、路径安全和指纹一致性。`license-check.sh` 以显式审计 override 收口 NOASSERTION；`security-check.sh` 将 Go/frontend/race/vet、漏洞审计、秘密扫描、许可证和 SBOM 完整性作为发布门禁。签名密钥、令牌、数据库内容不进入源码、日志、SBOM 或制品。

### 测试矩阵

| 层级 | 最小覆盖 |
|---|---|
| 单元 | CIDR 重叠、DHCP 范围、唯一 WAN、接口用途转换、端口冲突、状态机 |
| 契约 | Network/Firewall/DHCP backend 对成功、校验失败、恢复的统一 fixture |
| API | If-Match 冲突、鉴权、脱敏、ChangeSet 状态与 timeout 恢复 |
| 前端 | 接口纳管、WAN DHCP/静态校验、identity mismatch、计划确认流程 |
| 集成 namespace/受控 Linux 环境 | bridge、DHCP、NAT、DNS、nft 原子加载、确认与自动回滚 |
| Docker 回归 | Docker 启停及端口变化后：LAN 可访问、WAN 默认拒绝、显式转发成功 |

MVP 验收：管理员从发现列表选择任意物理网卡作为 WAN（不依赖固定 ifname），另选物理口加入 `br-lan`；经预览和确认后，LAN 客户端获取 DHCP 地址并访问 WAN，Docker 可出网，WAN 无法访问 LAN 或 Docker published port。将 WAN 网卡改名、移除或更换为 MAC 不同的设备时，系统必须进入需要处理状态且不自动改绑；未确认的破坏性变更在 60 秒内恢复。

## 14. 实施顺序

1. 建立 Go 模块、SQLite migration、领域实体、OpenAPI 与 Vue 项目骨架。
2. 完成只读发现、接口绑定、状态 API 与 Interfaces/Dashboard 页面。
3. 实现草稿编辑、校验器与 planner，先以 dry-run 展示计划。
4. 实现 NetworkManager bridge/WAN 和 sysctl，随后接入 nftables、dnsmasq。
5. 实现快照、ChangeSet、确认倒计时和自动回滚。
6. 接入 Docker 发现与 Zone 规则，完成隔离环境/Docker 端到端回归。
