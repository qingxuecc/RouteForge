# RouteForge

RouteForge 是一个面向标准 Linux 网络组件的路由器控制平面。目前完成了 M1/M2 的首个可运行切片：只读接口发现、草稿接口纳管、LAN bridge/DHCP/IPv4 forwarding 草稿、校验与变更计划预览，以及 Vue 3 + TypeScript 管理界面。

当前 API 不会修改 NetworkManager、nftables、dnsmasq、sysctl 或 Docker。接口纳管和网络设置只会写入本地 SQLite 草稿；NetworkManager、nftables 和 dnsmasq 工件已具备渲染逻辑，但安全应用、ChangeSet 与回滚将作为下一阶段实现。

## 启动后端

```powershell
go run ./cmd/routeforged -listen 127.0.0.1:8080 -database routeforge.db
```

## 启动前端

```powershell
Set-Location web
npm install
npm run dev
```

开发服务器会将 `/api` 代理到 `http://127.0.0.1:8080`。生产构建使用：

```powershell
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
- `POST /api/v1/changesets`（冻结校验通过的配置与计划，需 `If-Match`）
- `GET /api/v1/changesets/{id}`

接口以 RouteForge UUID 和 MAC 地址绑定；Linux 接口名仅作运行态展示，因此即使 WAN 名称改变，也不会自动绑定到另一张网卡。
