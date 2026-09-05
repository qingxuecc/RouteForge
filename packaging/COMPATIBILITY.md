# M5.3 部署预检与兼容矩阵

已实现只读预检与部署兼容矩阵，M5.3 已按当前范围完成。完整 Debian VM/PID 1 生命周期不纳入当前版本验收；预检是一刻的环境快照，不是网络正确性或生产可用性保证。

## 安装前检查

先在隔离环境或专用测试机准备依赖，人工检查依赖安装引发的服务启动。只使用可信包：下面会执行包内二进制，SHA-256 不能替代发行签名。

```sh
# 安装之前，不执行 dpkg 安装或 maintainer scripts。
sudo ./scripts/preflight-deb.sh ./build/routeforge_0.5.0~alpha3_amd64.deb -json
# 已安装时，不需要 token，不打开数据库。
sudo /usr/bin/routeforged preflight -json -timeout 30s
```

包装脚本检查包名/本机架构，在私有临时目录解包、执行只读检查并清理临时副本；检查的是本机，不把解包目录当成运行环境。这是显式安装前步骤，**不是 preinst 自动检查或 systemd 启动门禁**：fresh-install 的 preinst 不能假定新程序及普通 Depends 已可用；启动恢复也不应被部署告警阻断。直接 apt/dpkg 不会隐式执行预检，原有冷维护保护仍保留。

报告包含稳定顺序的 `checks`（`id`、`level`、`message`）和顶层 `blocked`。blocked、无效参数或输出失败导致非零退出；warning 不导致非零，但必须人工处理。不存在表示“可以安全改网”的 ready 字段。

| 检查 | 处理方式 |
|---|---|
| Linux amd64/arm64、Debian 13、systemd PID 1 | 不满足/无法验证时 blocked；这是部署预检边界，不要求通过完整 VM 验收 |
| systemctl/nmcli/nft/dnsmasq/sysctl/ss | 缺失 blocked，iproute2 已纳入包依赖 |
| NM inactive、RouteForge active、服务过渡/未知状态 | blocked，不启停服务 |
| 读取 service manager、nft、接口、socket、forwarding 失败 | blocked，不把权限拒绝当成“无冲突” |
| networkd/firewalld/ufw/resolved/dnsmasq/Docker active | warning，活动不证明一定冲突，也不允许自动关闭 |
| 8080、DNS 53、DHCP 67 已绑定 | warning，涵盖 TCP/UDP IPv4/IPv6，具体地址重叠需人工核对 |
| NM unmanaged、已有 nft 表、forwarding=0 | warning，不接管设备、不清空表、不开转发 |

每个命令限时 3 秒，总体默认 30 秒。固定只读探针为 `systemctl show`、`nmcli device status`、`nft list tables`、`ss -H -lntu`、`sysctl -n net.ipv4.ip_forward`；不执行 shell、不打印原始命令错误/规则，不读取 token/数据库/连接秘密。

人工检查仍包括：目标 WAN/LAN 独占管理权、ifupdown/udev/keyfile unmanaged 规则、所有 networkd `.network` 匹配、dnsmasq 主配置 include 与监听范围、自定义 API 端口、iptables-legacy/其他防火墙的 DROP/reload、原始 DHCP socket。未实现完整配置解析、接口所有权证明或依赖最低版本判定。网络写入只能走原有 ChangeSet，预检不是应用授权。

## 兼容证据

| 组合 | 当前证据 | 边界 |
|---|---|---|
| Debian 13 / amd64 / NM | 单元、race、隔离 netns、真实 dpkg-root、内嵌 Web 回归 | 完整 VM 生命周期不在当前版本验收范围 |
| Debian 13 / arm64 | 构建入口支持 | 本批未交叉构建或目标运行，不承诺已验证 |
| NM 独占目标 WAN/LAN | 唯一真实执行后端，netns 有验证 | 仍缺完整 NM D-Bus/profile 所有权发现 |
| networkd 单独管理目标 WAN/LAN | 不支持 | 无 networkd 执行/恢复后端；NM 不可用时 blocked，不自动迁移 |
| NM/networkd 同时管理同一目标接口 | 不支持 | 先在带控制台的维护窗口解决双重所有权，不自动接管 |
| networkd 管其他接口、NM 管目标接口 | 仅待验证的人工隔离方案 | warning，不宣称共存通过；逐项检查匹配规则及重启行为 |
| Docker 29.7.2 / iptables 或原生 nftables | M4.4 私有 daemon/netns 双后端真实流量/生命周期通过 | 不代表所有版本；全局 DROP 仍可阻断转发 |
| firewalld / ufw / iptables-legacy | 未做共存验收 | 不覆盖其规则，不保证 reload 后可达性 |
| resolved / 其他 DNS/DHCP | 仅活动/端口告警 | 实际重叠与 dnsmasq include 人工核查 |

networkd 管理匹配 `.network` 的链路地址与路由，服务并存不证明接口安全分离，见 [systemd-networkd](https://www.freedesktop.org/software/systemd/man/257/systemd-networkd.service.html)。NM 的 ifupdown/keyfile/udev 规则可能使接口不可管理，见 [NetworkManager 配置](https://networkmanager.pages.freedesktop.org/NetworkManager/NetworkManager/NetworkManager.conf.html)。preinst 依赖边界见 [Debian 规范](https://www.debian.org/doc/debian-policy/ch-maintainerscripts.html)。
