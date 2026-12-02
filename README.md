# RouteForge

RouteForge 是一个面向标准 Linux 网络组件的路由器控制平面。目前完成了 M1/M2 的首个可运行切片、M3 安全应用闭环，以及 M4 的 Docker 只读发现、Zone 默认策略、显式端口转发和隔离生命周期回归。

M5 已完成：M5.1、M5.2 提供 Debian 实验包、systemd unit、冷升级保护、带校验清单的离线备份恢复、版本化迁移和降级拒绝；M5.4 提供 Beta 发布所需的签名、SPDX SBOM、许可证和安全审查。

M5.3 已完成只读安装前预检、兼容矩阵和部署边界说明；完整 Debian VM 生命周期演练不作为当前版本的验收要求。第二阶段 M6–M14 已完成代码与本地自动化测试闭环：账户认证与模块化双主题前端、VLAN/Guest、WireGuard、IPv6 PD/RA、PPPoE、Multi-WAN/策略路由、QoS/CAKE，以及内存型性能监控均接入 ChangeSet、审计和恢复边界。正式 RC 仍需在具备相应内核组件的专用 Linux 环境完成真实网络 namespace 验证，并通过在线漏洞扫描和正式密钥签名。

接口纳管和网络设置仍只写入本地 SQLite 草稿；创建 ChangeSet 只冻结经验证的配置与计划。只有认证管理会话显式调用 ChangeSet `apply` 端点，才会通过安全事务修改 NetworkManager、nftables、dnsmasq 和 sysctl，并进入默认 60 秒确认窗口。确认仅能由发起应用的会话完成；会话中断、确认超时或主动回滚都会恢复持久化快照。

LAN、VLAN 与 Guest 页面支持创建和更新网桥、设置 LAN 地址、增减物理端口及配置独立 DHCP/DNS scope。现有 NetworkManager 网桥必须通过页面的“导入配置”反向生成对象；系统会先报告地址、端口用途和连接 profile 冲突。获准接管的外部 keyfile 会进入 ChangeSet 快照，失败或超时恢复原配置。详细边界见 [网桥管理](docs/BRIDGE_MANAGEMENT.md)。

后端使用 Gin 提供 HTTP API，数据访问统一通过 GORM；SQLite dialect 基于 `modernc.org/sqlite` 的纯 Go 实现，因此发布构建仍支持 `CGO_ENABLED=0` 和单二进制交叉编译。

## 构建并运行单二进制

发布脚本会安装锁定的前端依赖、构建 Vue、把 `web/dist` 临时复制到 Go embed 包，然后生成包含 Web UI 的单二进制、压缩包和 SHA-256 校验文件：

```bash
./scripts/build.sh
./build/routeforged -listen 127.0.0.1:8080 -database routeforge.db -secret-key ./routeforge-secret.key
```

浏览器访问 `http://127.0.0.1:8080/` 即可使用 Web UI，API 仍位于同源 `/api/v1`。构建产物：

```text
build/routeforged
build/routeforge-linux-amd64.tar.gz
build/routeforge-linux-amd64.sha256
```

工具不在 `PATH` 时可指定 `GO_BIN` 和 `NPM_BIN`；已执行过 `npm ci` 时可用 `SKIP_NPM_CI=1`。`GOOS`、`GOARCH` 和 `OUTPUT_DIR` 可覆盖目标平台与输出目录。

首次打开 Web UI 时从 `-setup-trusted-cidrs`（默认仅 loopback）创建唯一管理员。密码以 Argon2id 摘要保存；会话默认 30 分钟空闲、12 小时绝对期限，并保留 HttpOnly cookie、CSRF 与 ChangeSet 会话绑定。监听非回环地址时必须由 HTTPS 反向代理保护并传入 `-secure-cookies`，否则服务拒绝启动。

守护进程可通过 `-confirmation-timeout` 和 `-rollback-check-interval` 调整确认窗口与超时检查周期；`-metrics-listen` 默认在 `127.0.0.1:9090` 单独提供 Prometheus 指标，非回环地址会被拒绝。测试或非标准系统布局可通过 `-networkmanager-connections`、`-sysctl-drop-in`、`-dnsmasq-include` 和 `-temporary-directory` 覆盖后端路径。

Docker 发现默认只读访问 `/var/run/docker.sock`，可通过 `-docker-socket` 和 `-docker-timeout` 覆盖。Docker 未安装或 socket 不可访问时，API 返回可观察的不可用状态，不会尝试启动或修改 Docker。应用 ChangeSet 时，当前发现到的 Docker bridge 会加入只读 Docker Zone：LAN→Docker 与 Docker→WAN 默认允许，WAN→Docker 和 Docker→LAN 默认拒绝；RouteForge 仍只替换自己的两张 nftables 表。

PortForward 草稿显式声明 WAN UUID、TCP/UDP 外部端口、LAN/Docker 目标地址与端口。LAN 目标必须位于 LAN 客户端网段；Docker 目标必须对应 bridge 网络中已发布的容器端口。与 Docker 已占用的非 loopback 主机端口冲突会被拒绝。每条 WAN 暴露都会在 ChangeSet 中产生必须确认的高风险 warning，应用后仍受确认超时和自动回滚保护。

生命周期保护不依赖轮询：默认拒绝绑定到配置 WAN 入站及外部→LAN 边界，因此 Docker 启停、新建或自定义命名 bridge 不会产生等待发现刷新的放行窗口；与 WAN/LAN 无关的未知接口流量仍保留宿主策略。Docker 目标消失会阻止新的应用，但不会阻止旧 ChangeSet 从持久化快照回滚。目标 IP 不会自动重绑，修改目标、删除转发或刷新成员仍通过 ChangeSet；已有 conntrack 连接按 established/related 策略处理。

部署时应确保 Docker 的转发策略与路由器角色兼容。iptables 后端可由管理员配置 `ip-forward-no-drop`；RouteForge 不会自行修改 Docker 配置或全局 FORWARD 策略。其他防火墙中的 DROP 也不能被 RouteForge 的 ACCEPT 覆盖，详见 [Docker 防火墙文档](https://docs.docker.com/engine/network/packet-filtering-firewalls/)。

## 开发模式

守护进程与离线维护会对数据库路径持有排他锁，禁止同时运行多个进程操作同一状态库。`-database` 使用文件系统路径，不支持 SQLite URI/DSN。

普通 `go run` 不嵌入生成文件，后端与 Vite 分开启动：

```bash
go run ./cmd/routeforged -listen 127.0.0.1:8080 -database routeforge.db -secret-key ./routeforge-secret.key
```

## 启动前端

```bash
cd web
npm ci
npm run dev
```

开发服务器会将 `/api` 代理到 `http://127.0.0.1:8080`。仅构建前端可使用：

```bash
npm run build
```

## Debian 实验包与离线维护

```bash
VERSION=0.5.0~alpha3 ./scripts/build-deb.sh
./scripts/test-m51-packaging.sh
```

包输出到 `build/routeforge_0.5.0~alpha3_amd64.deb`（支持设置 `GOARCH=arm64`）。包含内嵌 Web 二进制、systemd unit 和 dpkg conffile；默认不自动启动/enable。已有数据库在升级/卸载前检查并备份，运行中的 daemon、活动变更及未完成恢复会阻止维护；purge 不删除状态和备份，也不撤销网络配置。

```bash
routeforged -version
sudo routeforged preflight -json
sudo routeforged maintenance check
sudo routeforged maintenance backup
sudo routeforged maintenance rotate-secret-key -new-secret-key /etc/routeforge/secret.next.key
```

M5.2 新增 `maintenance verify -backup <备份.db>` 和 `maintenance restore -backup <备份.db> -acknowledge-state-only`。恢复要求停机、可信备份及相邻 `.db.json` 清单，自动保留原库备份、注销旧会话并使旧待执行计划失效；只恢复 SQLite，不覆盖宿主网络。操作步骤与失败/降级边界见 [备份恢复指南](packaging/BACKUP_RESTORE.md)，安装和卸载见 [安装指南](packaging/INSTALL.md)。

安装前可用 `sudo ./scripts/preflight-deb.sh <可信本机构架包.deb> -json` 解包并执行只读预检，不安装包、不启停服务、不改网。blocked 必须处理，warning 需人工复核；不自动接管 systemd-networkd 接口。详见 [预检与兼容矩阵](packaging/COMPATIBILITY.md)。VM 演练脚本不是当前版本的必需步骤。

M5.4 Beta 发布入口为 `scripts/release.sh`，需要发布机外部注入的 GPG keyring、完整指纹、已安装的 `govulncheck` 以及可访问 npm registry 的高危审计；日常 `build.sh`/`build-deb.sh` 仍生成未签名开发产物。发布目录包含 SPDX 2.3 SBOM、manifest、SHA-256 文件、分离签名和公钥，接收方使用 `scripts/verify-release.sh` 验证后再安装。安全边界和审查证据见 [SECURITY.md](SECURITY.md)、[威胁模型](docs/THREAT_MODEL.md) 和 [M5.4 审查记录](docs/SECURITY_REVIEW.md)。

## 已提供的 API

除初始化状态、首次设置和登录外，所有 API 都要求有效管理会话；浏览器写请求还必须带双提交 CSRF token。

- `GET /api/v1/setup/status`、`POST /api/v1/setup`（可信来源首次创建唯一管理员）
- `POST /api/v1/session`（用户名/密码登录；失败频率受限）
- `POST /api/v1/session/keepalive`
- `DELETE /api/v1/session`
- `PUT /api/v1/account/password`
- `GET /api/v1/status`
- `GET /api/v1/config`
- `GET /api/v1/interfaces`
- `GET /api/v1/docker/services`（只读网络、容器和 published ports）
- `GET /api/v1/zones`（LAN/Docker/WAN 成员、有效转发矩阵和 nftables 所有权边界）
- `GET/POST /api/v1/port-forwards`（`POST` 需要 `If-Match`）
- `PUT/DELETE /api/v1/port-forwards/{id}`（需要 `If-Match`）
- `GET/POST /api/v1/firewall/rules`（列出或创建通信规则，`POST` 需要 `If-Match`）
- `PUT/DELETE /api/v1/firewall/rules/{id}`（更新或删除通信规则，需要 `If-Match`）
- `POST /api/v1/interfaces/{observedID}/manage`（需要 `If-Match`）
- `POST /api/v1/interfaces/{id}/unmanage`（需要 `If-Match`）
- `GET/PUT /api/v1/network/settings`（`PUT` 需要 `If-Match`）
- `GET/POST /api/v1/network/segments`、`PUT/DELETE /api/v1/network/segments/{id}`（LAN/VLAN/Guest 草稿）
- `GET /api/v1/network/bridges`、`POST /api/v1/network/bridges/{ifname}/adopt`（现有网桥发现、冲突报告与反向建模；导入需要 `If-Match`）
- `GET/POST /api/v1/wireguard/tunnels`、`PUT/DELETE /api/v1/wireguard/tunnels/{id}`
- `POST /api/v1/wireguard/tunnels/{id}/clients`（只返回一次含客户端私钥的配置，`no-store`）
- `GET/PUT /api/v1/network/ipv6`（IPv6 PD/静态前缀与网段 RA/DHCPv6）
- `GET/POST/PUT/DELETE /api/v1/uplinks...`（Ethernet/PPPoE；密码只写不读）
- `GET/POST/PUT/DELETE /api/v1/routing/wan-groups...`、`/api/v1/routing/policies...`
- `GET/POST/PUT/DELETE /api/v1/qos/policies...`（每 WAN CAKE/IFB 策略）
- `GET /api/v1/metrics/history`、`GET /api/v1/metrics/stream`（认证历史与 SSE）
- `POST /api/v1/changesets/validate`
- `POST /api/v1/changesets`（冻结校验通过的配置与计划，需 `If-Match`；计划含 warning 时请求体须显式确认）
- `GET /api/v1/changesets/{id}`
- `POST /api/v1/changesets/{id}/apply`（执行并进入确认窗口）
- `POST /api/v1/changesets/{id}/confirm`（仅允许确认 `pending_confirmation`）
- `POST /api/v1/changesets/{id}/rollback`（主动恢复持久化快照）
- `GET /api/v1/audit?limit=50`（最新结构化审计事件）

接口以 RouteForge UUID 和 MAC 地址绑定；Linux 接口名仅作运行态展示，因此即使 WAN 名称改变，也不会自动绑定到另一张网卡。

## 许可证与安全

项目采用 Apache-2.0，第三方依赖清单见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)；发布 SBOM 和安全边界说明见 [SECURITY.md](SECURITY.md)。

## M3.5 隔离集成测试

在安装 NetworkManager、nftables、dnsmasq、iproute2、procps、D-Bus 和 util-linux，并允许创建 user/network/mount namespace 的 Debian 主机上运行：

```bash
./scripts/test-m35-integration.sh
```

脚本只在一次性 namespace 中创建 veth、独立 D-Bus/NetworkManager、nftables 和 dnsmasq 状态；覆盖端口转发 DNAT 语法/应用、应用失败、健康检查失败、进程重启后的超时回滚、回滚失败、NetworkManager keyfile 权限以及外部 nftables 表所有权。

## M4.4 Docker 生命周期与流量回归

需要 Linux root namespace 权限（`sudo -n`）、Docker Engine 29+（含原生 nftables backend）、containerd/runc、nftables、iptables、iproute2、procps、util-linux 和 Go：

```bash
GO_BIN=/path/to/go ./scripts/test-m44-integration.sh
```

脚本先以当前用户编译静态探针和测试程序，再分别在独立 network/mount/PID namespace 中启动 iptables 与原生 nftables 两种后端的私有 dockerd。使用临时数据目录、独立 `/run`、本地导入的无外部依赖镜像；不访问宿主 Docker socket、不拉取镜像、不重启宿主 Docker，退出时清理测试资源。

覆盖 TCP/UDP 的 LAN/容器出网、LAN 访问 published port、WAN 默认拒绝、Docker→LAN 拒绝、WAN→LAN/Docker 显式转发、未授权外部 DNAT、Docker 不可用时应用默认策略、daemon restart、网络删除/重建、失效目标拒绝、Docker 不可用时快照回滚，以及 RouteForge/Docker/外部表所有权。所有 RouteForge 写规则操作通过真实 ChangeSet 执行服务；该套件的 LAN/WAN 拓扑由 fixture 预先配置，完整 Linux 参与者回归仍运行 M3.5 脚本。
