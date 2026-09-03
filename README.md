# RouteForge

RouteForge 是一个面向标准 Linux 网络组件的路由器控制平面。目前完成了 M1/M2 的首个可运行切片及 M3 安全应用闭环，包括 ChangeSet、持久化快照、状态迁移、活跃互斥、真实 Linux 事务参与者、重启恢复、管理会话和结构化审计。

接口纳管和网络设置仍只写入本地 SQLite 草稿；创建 ChangeSet 只冻结经验证的配置与计划。只有认证管理会话显式调用 ChangeSet `apply` 端点，才会通过安全事务修改 NetworkManager、nftables、dnsmasq 和 sysctl，并进入默认 60 秒确认窗口。确认仅能由发起应用的会话完成；会话中断、确认超时或主动回滚都会恢复持久化快照。

后端使用 Gin 提供 HTTP API，数据访问统一通过 GORM；SQLite dialect 基于 `modernc.org/sqlite` 的纯 Go 实现，因此发布构建仍支持 `CGO_ENABLED=0` 和单二进制交叉编译。

## 构建并运行单二进制

发布脚本会安装锁定的前端依赖、构建 Vue、把 `web/dist` 临时复制到 Go embed 包，然后生成包含 Web UI 的单二进制、压缩包和 SHA-256 校验文件：

```bash
./scripts/build.sh
umask 077
openssl rand -base64 32 > routeforge-admin.token
./build/routeforged -listen 127.0.0.1:8080 -database routeforge.db -admin-token-file routeforge-admin.token
```

浏览器访问 `http://127.0.0.1:8080/` 即可使用 Web UI，API 仍位于同源 `/api/v1`。构建产物：

```text
build/routeforged
build/routeforge-linux-amd64.tar.gz
build/routeforge-linux-amd64.sha256
```

工具不在 `PATH` 时可指定 `GO_BIN` 和 `NPM_BIN`；已执行过 `npm ci` 时可用 `SKIP_NPM_CI=1`。`GOOS`、`GOARCH` 和 `OUTPUT_DIR` 可覆盖目标平台与输出目录。

首次打开 Web UI 时输入令牌文件中的值。服务只保存会话令牌和 CSRF 令牌的 SHA-256 摘要；Web UI 会在打开期间保活短期会话。`-session-ttl` 可调整失联判定，默认 20 秒。监听非回环地址时必须由 HTTPS 反向代理保护并传入 `-secure-cookies`，否则服务拒绝启动。

守护进程可通过 `-confirmation-timeout` 和 `-rollback-check-interval` 调整确认窗口与超时检查周期；测试或非标准系统布局可通过 `-networkmanager-connections`、`-sysctl-drop-in`、`-dnsmasq-include` 和 `-temporary-directory` 覆盖后端路径。

## 开发模式

普通 `go run` 不嵌入生成文件，后端与 Vite 分开启动：

```bash
go run ./cmd/routeforged -listen 127.0.0.1:8080 -database routeforge.db -admin-token-file routeforge-admin.token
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

## 已提供的 API

除 `POST /api/v1/session` 外，所有 API 都要求有效管理会话；浏览器写请求还必须带双提交 CSRF token。

- `POST /api/v1/session`（用管理员启动令牌建立短期会话）
- `POST /api/v1/session/keepalive`
- `DELETE /api/v1/session`
- `GET /api/v1/status`
- `GET /api/v1/config`
- `GET /api/v1/interfaces`
- `POST /api/v1/interfaces/{observedID}/manage`（需要 `If-Match`）
- `POST /api/v1/interfaces/{id}/unmanage`（需要 `If-Match`）
- `GET/PUT /api/v1/network/settings`（`PUT` 需要 `If-Match`）
- `POST /api/v1/changesets/validate`
- `POST /api/v1/changesets`（冻结校验通过的配置与计划，需 `If-Match`；计划含 warning 时请求体须显式确认）
- `GET /api/v1/changesets/{id}`
- `POST /api/v1/changesets/{id}/apply`（执行并进入确认窗口）
- `POST /api/v1/changesets/{id}/confirm`（仅允许确认 `pending_confirmation`）
- `POST /api/v1/changesets/{id}/rollback`（主动恢复持久化快照）
- `GET /api/v1/audit?limit=50`（最新结构化审计事件）

接口以 RouteForge UUID 和 MAC 地址绑定；Linux 接口名仅作运行态展示，因此即使 WAN 名称改变，也不会自动绑定到另一张网卡。

## M3.5 隔离集成测试

在安装 NetworkManager、nftables、dnsmasq、iproute2、procps、D-Bus 和 util-linux，并允许创建 user/network/mount namespace 的 Debian 主机上运行：

```bash
./scripts/test-m35-integration.sh
```

脚本只在一次性 namespace 中创建 veth、独立 D-Bus/NetworkManager、nftables 和 dnsmasq 状态；覆盖应用失败、健康检查失败、进程重启后的超时回滚、回滚失败、NetworkManager keyfile 权限以及外部 nftables 表所有权。
