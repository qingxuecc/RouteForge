# RouteForge

RouteForge 是一个面向标准 Linux 网络组件的路由器控制平面。目前完成了 M1/M2 的首个可运行切片，以及 M3.1–M3.5 的 ChangeSet、持久化快照、状态迁移、活跃互斥、应用/确认/回滚服务、真实 Linux 事务参与者、端到端本机健康检查和隔离故障注入。

当前守护进程仍未注入真实事务参与者，也没有暴露应用、确认或回滚端点，因此 API 不会修改 NetworkManager、nftables、dnsmasq、sysctl 或 Docker。接口纳管和网络设置只写入本地 SQLite 草稿；创建 ChangeSet 只冻结经验证的配置与计划。

后端使用 Gin 提供 HTTP API，数据访问统一通过 GORM；SQLite dialect 基于 `modernc.org/sqlite` 的纯 Go 实现，因此发布构建仍支持 `CGO_ENABLED=0` 和单二进制交叉编译。

## 构建并运行单二进制

发布脚本会安装锁定的前端依赖、构建 Vue、把 `web/dist` 临时复制到 Go embed 包，然后生成包含 Web UI 的单二进制、压缩包和 SHA-256 校验文件：

```bash
./scripts/build.sh
./build/routeforged -listen 127.0.0.1:8080 -database routeforge.db
```

浏览器访问 `http://127.0.0.1:8080/` 即可使用 Web UI，API 仍位于同源 `/api/v1`。构建产物：

```text
build/routeforged
build/routeforge-linux-amd64.tar.gz
build/routeforge-linux-amd64.sha256
```

工具不在 `PATH` 时可指定 `GO_BIN` 和 `NPM_BIN`；已执行过 `npm ci` 时可用 `SKIP_NPM_CI=1`。`GOOS`、`GOARCH` 和 `OUTPUT_DIR` 可覆盖目标平台与输出目录。

## 开发模式

普通 `go run` 不嵌入生成文件，后端与 Vite 分开启动：

```bash
go run ./cmd/routeforged -listen 127.0.0.1:8080 -database routeforge.db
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

- `GET /api/v1/status`
- `GET /api/v1/config`
- `GET /api/v1/interfaces`
- `POST /api/v1/interfaces/{observedID}/manage`（需要 `If-Match`）
- `POST /api/v1/interfaces/{id}/unmanage`（需要 `If-Match`）
- `GET/PUT /api/v1/network/settings`（`PUT` 需要 `If-Match`）
- `POST /api/v1/changesets/validate`
- `POST /api/v1/changesets`（冻结校验通过的配置与计划，需 `If-Match`；计划含 warning 时请求体须显式确认）
- `GET /api/v1/changesets/{id}`

接口以 RouteForge UUID 和 MAC 地址绑定；Linux 接口名仅作运行态展示，因此即使 WAN 名称改变，也不会自动绑定到另一张网卡。

## M3.5 隔离集成测试

在安装 NetworkManager、nftables、dnsmasq、iproute2、procps、D-Bus 和 util-linux，并允许创建 user/network/mount namespace 的 Debian 主机上运行：

```bash
./scripts/test-m35-integration.sh
```

脚本只在一次性 namespace 中创建 veth、独立 D-Bus/NetworkManager、nftables 和 dnsmasq 状态；覆盖应用失败、健康检查失败、进程重启后的超时回滚、回滚失败、NetworkManager keyfile 权限以及外部 nftables 表所有权。
