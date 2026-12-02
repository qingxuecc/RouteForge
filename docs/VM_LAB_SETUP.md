# RouteForge 虚拟机实验环境安装指南

本文指导在当前 Debian 13 KDE 主机上安装 QEMU/KVM、libvirt 和
Virtual Machine Manager（`virt-manager`）。本阶段只安装和验证虚拟化平台，
不创建 RouterVM、WorkloadVM，不修改现网接口，也不执行 RouteForge
ChangeSet。

后续实验将使用系统级 libvirt 连接 `qemu:///system`，因为 macvtap、隔离网桥
和 PCI 设备直通不适合使用普通用户的 `qemu:///session` 连接。

## 已确认的本机条件

2026-09-11 的只读检查结果：

- Debian 13 amd64，4 个逻辑 CPU，约 15 GiB 内存；
- CPU 提供 Intel VT-x（`vmx`）；
- `kvm`、`kvm_intel` 已加载；
- `/dev/kvm` 存在，权限为 `root:kvm 0660`；
- 根文件系统约有 272 GiB 可用空间；
- QEMU、libvirt、virt-manager 当前未安装；
- `enp2s0` 是现网 WAN，`enp3s0`、`enp4s0` 属于现网 `br-lan`；
- `enp5s0` 是预留给 RouterVM WAN 的空闲 Intel I226-V，本阶段不要配置它。

安装虚拟化软件不要求重启主机。把当前用户加入新用户组后，需要新登录会话
才能让非 root 权限生效。

## 安全边界

操作期间不要执行以下动作：

- 不重启 NetworkManager；
- 不修改 `enp2s0`、`enp3s0`、`enp4s0`、`br-lan`；
- 不给 `enp5s0` 创建 DHCP 或静态地址；
- 不执行 `apt autoremove`；
- 不创建名为 `br-lan` 的宿主机网桥；
- 不配置 `vfio-pci.ids=8086:125c`。四张有线网卡型号相同，这样做可能把现网
  网卡一起绑定给 VFIO。

安装 `libvirt-daemon-system` 可能创建一个名为 `default` 的 libvirt NAT 网络
和 `virbr0`。它与物理接口不是同一个网桥，但会增加 dnsmasq 和防火墙规则。
本实验不使用它，安装验证后会将它停用。

## 第一步：记录安装前状态

先运行以下只读命令，并保留输出：

```bash
ip -brief link
ip -brief address
ip route show table main
nmcli -t -f DEVICE,TYPE,STATE,CONNECTION device status
nmcli -t -f NAME,TYPE,DEVICE connection show --active
sudo nft list tables
```

应重点确认：

```text
enp2s0        现网 WAN，不动
br-lan        10.10.1.1/24，不动
enp3s0/4s0    br-lan 成员，不动
enp5s0        没有 IP，预留给实验 WAN
```

## 第二步：检查 KVM

```bash
grep -E -m1 -o '\b(vmx|svm)\b' /proc/cpuinfo
lsmod | grep '^kvm'
sudo stat -c '%A %U:%G %t:%T %n' /dev/kvm
```

本机预期可以看到：

```text
vmx
kvm_intel ...
kvm ...
crw-rw---- root:kvm a:e8 /dev/kvm
```

如果 `/dev/kvm` 不存在，先停止后续安装并检查 BIOS 中的 Intel Virtualization
Technology。不要在这个阶段配置 VT-d/VFIO；macvtap 不依赖 PCI 直通。

## 第三步：模拟安装

先刷新包索引：

```bash
sudo apt update
```

然后只模拟，不安装：

```bash
apt-get -s install --no-install-recommends \
  qemu-system-x86 qemu-utils \
  libvirt-daemon-system libvirt-clients \
  virt-manager virtinst ovmf
```

检查输出中没有删除或降级现有软件包。出现“自动安装且不再需要的软件包”提示时，
不要运行 `apt autoremove`。

本机当前软件源提供 QEMU 10.0、libvirt 11.3、virt-manager 5.0 和 OVMF 2025.02
系列包；最终安装版本以执行 `apt` 时的软件源为准。

## 第四步：安装虚拟化平台

确认模拟结果后执行：

```bash
sudo apt install --no-install-recommends \
  qemu-system-x86 qemu-utils \
  libvirt-daemon-system libvirt-clients \
  virt-manager virtinst ovmf
```

各组件用途：

| 软件包 | 用途 |
|---|---|
| `qemu-system-x86` | 运行 x86_64 虚拟机 |
| `qemu-utils` | 管理 qcow2 磁盘和快照 |
| `libvirt-daemon-system` | 系统级虚拟机、虚拟网络和设备管理 |
| `libvirt-clients` | 提供 `virsh`、`virt-host-validate` |
| `virt-manager` | KDE 桌面中的虚拟机图形管理器 |
| `virtinst` | 提供 `virt-install`，方便后续重复创建实验 VM |
| `ovmf` | 为虚拟机提供 UEFI 固件 |

Debian 安装脚本通常会自动启动 libvirt。安装完成后检查：

```bash
sudo systemctl enable --now libvirtd.service
sudo systemctl --no-pager --full status libvirtd.service
```

预期状态为 `active (running)`。如果提示没有 `libvirtd.service`，再检查模块化
socket：

```bash
systemctl list-unit-files 'virt*.*' | grep -E 'virt(qemu|network|storage)d.*socket'
sudo systemctl enable --now \
  virtqemud.socket virtnetworkd.socket virtstoraged.socket
```

只在确实没有 `libvirtd.service` 时使用第二组命令。

## 第五步：授予当前用户管理权限

```bash
sudo adduser "$USER" libvirt
sudo adduser "$USER" kvm
```

组权限不会自动进入已经打开的 KDE/xrdp 会话。安装本身不要求重启主机：

1. 先保存当前远程桌面中的工作；
2. 可以暂时继续使用 `sudo virsh` 做检查；
3. 在方便时退出当前桌面并重新登录，或者打开一个全新的 SSH 登录；
4. 不要为了刷新组权限重启整台主机。

在新登录会话中确认：

```bash
id -nG | tr ' ' '\n' | grep -E '^(libvirt|kvm)$'
```

应同时输出 `libvirt` 和 `kvm`。

`libvirt` 组成员可以管理系统级虚拟机和宿主设备，只应加入可信管理员。

## 第六步：验证系统级 libvirt

在新登录会话中执行：

```bash
virsh -c qemu:///system uri
virsh -c qemu:///system list --all
sudo virt-host-validate qemu
```

预期：

- URI 输出 `qemu:///system`；
- VM 列表可以为空，但不能报告连接或权限错误；
- `virt-host-validate` 中 KVM acceleration、`/dev/kvm` 等关键检查为 PASS；
- 尚未配置 PCI 直通前，IOMMU 相关警告不阻止第一阶段 macvtap 实验。

不要省略 `-c qemu:///system`。不带 URI 的普通用户命令可能连接
`qemu:///session`，随后看不到系统虚拟网络或宿主 PCI 设备。

## 第七步：停用默认 NAT 网络

先查看状态：

```bash
sudo virsh -c qemu:///system net-list --all
```

如果 `default` 显示为 active，并且此时还没有创建任何 VM，执行：

```bash
sudo virsh -c qemu:///system net-destroy default
sudo virsh -c qemu:///system net-autostart default --disable
```

如果它本来就是 inactive，只执行第二条即可。这里不删除网络定义，后续需要时仍可
恢复；只是防止 `virbr0`、libvirt dnsmasq 和默认 NAT 干扰 RouteForge 流量验证。

重新检查：

```bash
sudo virsh -c qemu:///system net-list --all
ip -brief link
sudo nft list tables
```

`default` 应为 inactive，`virbr0` 通常会消失。现网 `enp2s0` 和 `br-lan` 的地址
及连接应保持不变。

## 第八步：启动图形管理器

从 KDE 应用菜单打开“Virtual Machine Manager”，或者运行：

```bash
virt-manager
```

窗口中的连接应为：

```text
QEMU/KVM - System
```

如果只有用户会话，选择“文件 → 添加连接”：

- Hypervisor：QEMU/KVM；
- 勾选连接到本地系统；
- 使用系统连接，而不是 user session。

到这里先停止，不要在图形界面创建默认 NAT 网络、桥接物理接口或添加 PCI 设备。

## 安装完成检查表

- [ ] `libvirtd.service` 或模块化 libvirt socket 正常；
- [ ] 当前用户的新登录会话包含 `libvirt`、`kvm` 组；
- [ ] `virsh -c qemu:///system list --all` 成功；
- [ ] `virt-host-validate qemu` 的 KVM 关键项目通过；
- [ ] virt-manager 显示 `QEMU/KVM - System`；
- [ ] libvirt `default` NAT 网络已停用；
- [ ] `enp2s0`、`br-lan`、`enp3s0`、`enp4s0` 未变化；
- [ ] `enp5s0` 仍没有宿主机 IP。

完成这些检查后，再创建：

1. 独立管理网络 `rf-mgmt`；
2. 无 DHCP、无 NAT、无宿主 IP 的纯二层 `rf-lab-lan`；
3. 三网卡 RouterVM；
4. 只连接 `rf-lab-lan` 的 WorkloadVM；
5. `enp5s0` macvtap WAN。

不要在同一个步骤里安装虚拟化软件、创建网络并应用 RouteForge ChangeSet。逐阶段检查
可以明确故障属于宿主虚拟化、VM 操作系统还是 RouteForge 数据面。

## 常见问题

### `permission denied` 或无法连接 `qemu:///system`

先确认新登录会话的组：

```bash
id
getent group libvirt
sudo virsh -c qemu:///system list --all
```

如果 `sudo virsh` 成功而普通用户失败，通常是当前桌面仍使用旧组权限。保存工作后重新
登录即可，不需要重启主机。

### `libvirtd.service` 启动失败

```bash
sudo systemctl --no-pager --full status libvirtd.service
sudo journalctl -u libvirtd.service -b --no-pager -n 100
```

先保留完整错误信息，不要删除 `/etc/libvirt` 或 `/var/lib/libvirt`。

### 默认网络因 53 端口或防火墙冲突而失败

RouteForge 宿主已经使用 dnsmasq 和 nftables。本实验不依赖 libvirt 默认 NAT，保持
`default` 网络 inactive 即可；不要为启动它而停止 RouteForge、宿主 dnsmasq、Docker
或清空 nftables。

### virt-manager 打开后没有系统连接

确认使用的是 `QEMU/KVM - System`，并检查：

```bash
virsh -c qemu:///system uri
systemctl is-active libvirtd.service
```

如果命令行正常，关闭并重新打开 virt-manager，再手动添加本地 QEMU/KVM 系统连接。

## 参考资料

- [Debian KVM 指南](https://wiki.debian.org/KVM)
- [Debian QEMU 指南](https://wiki.debian.org/QEMU)
- [Debian 13 libvirt-daemon-system 软件包](https://packages.debian.org/trixie/libvirt-daemon-system)
- [RouteForge VM 验证边界](../packaging/VM_VALIDATION.md)
- [RouteForge 部署兼容矩阵](../packaging/COMPATIBILITY.md)
