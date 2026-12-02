# 网桥管理

RouteForge 将网桥作为网络网段的一部分管理。`NetworkSegment` 是唯一配置对象，包含 Linux 网桥名称、路由器 IPv4/CIDR、DHCP/DNS scope，以及 access 或 tagged VLAN 端口。物理端口使用永久 MAC 绑定，Linux 接口名只用于运行时解析。

## 新建与更新

在“LAN / VLAN / Guest”页面创建或编辑网段，可以修改网桥、LAN 地址、DHCP 地址池、租期、域名、上游 DNS 和成员端口。保存只更新 SQLite 草稿并增加 generation，不会立即修改主机。

系统在保存时检查网桥名称、地址重叠、DHCP 范围、端口用途、重复 access 端口和 VLAN 冲突。若同名网桥已经由外部 NetworkManager 配置控制，普通编辑会被拒绝，必须先执行导入。

## 导入现有网桥

“现有网桥”区域结合 `/sys/class/net`、接口地址和 NetworkManager 的机器可读连接列表生成建议对象。导入会重新读取现状并原子写入：

- 复用或创建物理端口对象；
- 根据当前成员关系生成 access attachments；
- 从网桥地址建议 LAN IPv4；
- 记录将被接管的外部 NetworkManager 连接 ID；
- DHCP/DNS 由管理员显式确认，不推测其他 DHCP 服务的配置。

缺少稳定 MAC、存在多个 IPv4、端口已用于 WAN/其他网段、发现孤立 RouteForge 配置，或没有可快照的 NetworkManager 网桥 profile 时，导入会被阻止。

## ChangeSet 与回滚

创建 ChangeSet 后，NetworkManager participant 在任何修改前同时快照 RouteForge profile 和已批准接管的外部 keyfile。应用顺序为删除已接管 profile、创建 RouteForge 网桥与端口、应用 DHCP/DNS、防火墙和健康检查。失败、主动回滚或确认超时会恢复 keyfile、重新加载 NetworkManager，并重新激活原先活动的连接。

应用成功后，后续 ChangeSet 以 `routeforge:bridge:<name>` replacement profile 判断接管已经完成，不再要求已删除的外部 profile 存在；如果外部配置重新占用同一设备，则再次阻止应用。
