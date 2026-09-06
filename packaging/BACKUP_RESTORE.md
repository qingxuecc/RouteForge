# 离线备份、恢复与迁移（M5.2）

这是一套 **SQLite 状态恢复** 工具，不是主机网络恢复或版本降级工具。只接受可信来源的备份；SHA-256 能发现内容损坏，不能证明备份来自可信管理员，也不提供加密。数据库包含配置、会话哈希、审计和历史快照等敏感信息，应在私有目录保管。

## 覆盖范围

一次备份由两个不可拆开的文件组成：`before-upgrade-<随机值>.db` 和同名 `.db.json` 清单。二者均为 0600，备份目录必须为 0700，拒绝符号链接目录。清单最后写入并同步；缺少清单的数据库不被视为完整备份。

清单格式版本为 1，记录应用标识、`sqlite-state-only` 范围、UTC 时间、schema 版本、generation、文件字节数、SHA-256、当前 schema 应用表行数、秘密主密钥 ID 和排除资源。历史 schema 按当时表集合验证；数据库中的历史快照只是记录，不会直接执行。

不包含、也不恢复：实际 NetworkManager profiles、nftables 规则、dnsmasq/sysctl 文件与运行态、Docker 资源、`/etc/routeforge/secret.key`、旧 bootstrap token、systemd unit 和 `/etc/default/routeforge`。清单记录所需主密钥 ID；包含加密网络秘密的备份在密钥缺失或不匹配时拒绝恢复。

## 备份与校验

先在 Web 完成确认/回滚，处理失败恢复，再停止服务。不要在待确认状态直接停机，也不要在整个维护窗口并发启动 daemon、包管理操作或其他 SQLite 编辑程序。排他锁只协调遵守协议的 RouteForge 进程，不是阻止 root/第三方程序改库的安全边界。

```sh
sudo systemctl stop routeforge.service
sudo routeforged maintenance check
sudo routeforged maintenance backup
sudo routeforged maintenance verify -backup /var/lib/routeforge/backups/before-upgrade-EXAMPLE.db
```

将示例路径换成 backup 输出的实际路径。`check`/`backup` 不创建不存在的源库，不迁移源库；源库缺失时成功且无备份输出。源库必须是常规文件，文件路径不能是 SQLite URI/DSN。

备份使用 SQLite `VACUUM INTO`，包括已提交的 WAL 数据。不要用普通文件复制命令复制运行中的 `.db` 充当备份。清单校验会在私有临时副本上检查摘要、大小、schema、generation、表行数、数据库完整性、外键和 ChangeSet 安全状态，不会迁移输入文件。缺失/未知清单、内容不匹配、宽松权限、符号链接或伴随的 `-wal`/`-shm`/`-journal` 均被拒绝；这些附属文件不在摘要覆盖范围内。

早期产生的无清单备份不能直接恢复；保留原件，不要手写清单绕过校验。应使用仍可维护原数据库的旧版本工具重新生成完整备份。格式 1 接受未版本化 schema 0，并可由当前程序逐版本迁移至 schema 9；更早或不完整的数据库不在离线恢复承诺范围内。

## 显式恢复

保持服务停止，从可信备份恢复，并明确确认仅恢复数据库：

```sh
sudo routeforged maintenance restore \
  -backup /var/lib/routeforge/backups/before-upgrade-EXAMPLE.db \
  -acknowledge-state-only
sudo routeforged maintenance check
```

默认目标 `/var/lib/routeforge/routeforge.db`，恢复前安全备份写入 `/var/lib/routeforge/backups`。可通过 `-database` 和 `-backup-directory` 调整。目标父目录必须事先存在并由管理员控制。所有维护命令支持 `-timeout`（默认 `5m`），大数据库可按维护窗口调长。

恢复依次执行：

1. 获取目标数据库排他锁，要求显式确认；源/目标不能是同一文件，目标不能是符号链接。
2. 在目标目录创建 0600 临时副本，边复制边计算摘要，校验的就是随后迁移的字节，避免“校验一个文件、替换另一个文件”。
3. 拒绝源库和当前目标库中的活动/未知 ChangeSet、带快照的失败 ChangeSet、损坏、外键异常和不支持的 schema；不能用 restore 绕过未完成的网络回滚。
4. 仅迁移临时副本；清空管理会话，将 `validated` 计划标记失败并移除其快照，保留已结束历史；将 generation 提升为 `max(当前库, 备份)+1`，写入 `maintenance.restore` 审计记录。
5. 如目标存在，自动为当前状态生成新的数据库和清单，绝不覆盖原备份。由 SQLite checkpoint WAL 并切换独立数据库模式，确保旧日志不会应用到新库。
6. 同目录原子替换并同步目录。替换前失败时保留原库的逻辑状态；失败可能留下可用的安全备份，WAL 存储形式也可能已整理。替换成功但目录同步失败时会明确报告“已安装、持久性未确认”，不要假定仍是旧库。

恢复不会启动服务或执行任何主机网络命令。确认维护结果后，管理员可显式启动服务、使用管理员用户名/密码重新登录，检查接口 MAC/拓扑/端口冲突与实际运行态，并重新创建、预览、应用和确认新的 ChangeSet。**启动本身不会自动把恢复的期望配置重新应用到主机。**

正常失败会清理临时副本；进程被强制终止或断电可能留下 `.routeforge-restore-*`、未完成备份或清单。不要启动这些文件、不要删除 `.lock` 强行解锁；先确认没有维护进程，保留证据并核对正式数据库及备份。原子替换和同步机制不等于已经完成真实断电/磁盘故障实验。

## 迁移与降级边界

`PRAGMA user_version` 是 schema 账本。当前版本 8；无版本旧库按版本 0 导入。迁移按顺序在同一事务内执行 DDL、种子数据和版本更新；失败时全部回滚。正常启动会迁移，检查/备份不会迁移，restore 只迁移待安装副本。

## 网络秘密轮换

停止服务并先生成已验证备份，再把 WireGuard/PPPoE 密文轮换到一个不存在的新密钥路径：

```sh
sudo routeforged maintenance rotate-secret-key \
  -secret-key /etc/routeforge/secret.key \
  -new-secret-key /etc/routeforge/secret.next.key
```

命令持有与 daemon 相同的排他锁，在单一数据库事务中重加密全部秘密。成功后先把服务的 `-secret-key` 指向新文件再启动；完成备份和恢复演练前保留旧密钥。新路径已存在、当前密钥不匹配、活动 ChangeSet 或任意重加密失败都会阻断，失败时不会保留新密钥文件。

M5.2 及以后的二进制在迁移前拒绝高于自身支持范围或负数的 schema。新版 Debian 脚本在 `preinst`、`prerm upgrade` 和 `failed-upgrade` 路径拒绝较低包版本，避免 dpkg 错误恢复分支绕过检查。同版本重装允许；不提供强制降级开关。

不能追溯保证没有这些检查的 M4/M5.1 历史二进制/包，也不能阻止管理员删除包元数据、替换二进制或强行改库。不要在迁移后手动运行旧程序。恢复旧备份是“使用当前软件导入历史状态”，不是把 schema 或包降回旧版本。

## 回归入口

```sh
go test ./internal/store ./internal/maintenance ./cmd/routeforged
go test -race ./...
./scripts/test-m51-packaging.sh
```

最后一项同时覆盖 M5.1 生命周期和 M5.2 包降级拒绝、备份清单校验、已安装二进制的恢复冒烟。使用临时 dpkg root，不改变宿主包、服务或网络。完整 Debian 13 VM/PID 1 冷升级与断电故障实验不属于当前版本验证项。

参考：[SQLite VACUUM INTO](https://www.sqlite.org/lang_vacuum.html)、[SQLite PRAGMA](https://www.sqlite.org/pragma.html)、[SQLite 数据库与日志文件配对风险](https://www.sqlite.org/howtocorrupt.html)、[Debian maintainer-script 生命周期](https://www.debian.org/doc/debian-policy/ch-maintainerscripts.html)。
