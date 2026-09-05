# VM 生命周期实验（非当前验收项）

根据当前范围决策，RouteForge 当前版本**不要求执行完整 Debian VM/PID 1 生命周期验证**。M5.3 已以只读部署预检、兼容矩阵、隔离组件回归、真实临时 dpkg-root 安装包回归和文档边界说明作为完成依据。

`test/vm/lifecycle.sh` 是保留的可选实验入口，仅供未来需要真实 systemd 生命周期证据的管理员使用。它会在明确授权的 guest 中真实安装、升级、启停、enable、remove 和 purge 包，不会自动创建 VM、安装依赖、重启主机或执行网络 ChangeSet。未提供符合条件的 guest 时不要运行，也不要把该脚本或其安全拒绝测试当作当前版本发布门禁。

当前版本的日常验证入口是：

```sh
go test ./...
go test -race ./...
go vet -tags=m51packaging ./...
./scripts/test-m51-packaging.sh
sudo ./scripts/preflight-deb.sh ./build/routeforge_0.5.0~alpha3_amd64.deb -json
```

预检只读本机平台、依赖、服务、接口、监听端口、nftables 表和 forwarding 状态；blocked 必须处理，warning 需要人工复核。它不读取 token/数据库，不执行 maintainer scripts，不写服务或网络。systemd-networkd 没有 RouteForge 执行后端，同一目标接口的双重管理不支持；完整兼容边界见 [COMPATIBILITY.md](COMPATIBILITY.md)。
