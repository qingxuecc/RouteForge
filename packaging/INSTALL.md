# RouteForge Debian 包

本目录同时描述未签名的本地 alpha 包和 M5.4 签名 Beta 发布。M5.4 已完成签名、SBOM、许可证和安全基线门禁。首发验证目标是 Debian 13 + NetworkManager，**尚非 Debian archive-ready 包**。M5.2 已提供离线恢复及迁移保护；M5.3 已完成预检、兼容矩阵与部署边界说明。完整 VM/systemd 生命周期不属于当前版本验收要求。

## 构建

```sh
VERSION=0.5.0~alpha3 ./scripts/build-deb.sh
```

需要 Go、Node/npm、dpkg/dpkg-deb。可设置 `GO_BIN`、`NPM_BIN`、`SKIP_NPM_CI=1`、`OUTPUT_DIR`，`GOARCH` 支持 amd64/arm64。脚本始终重新构建内嵌 Web 二进制，并输出 `.deb`、tar.gz 与 SHA-256 校验文件；`routeforged -version` 显示构建版本。跨架构构建不等于目标机已验证。

## M5.4 Beta 发布与验证

Beta 发布必须在隔离发布机上执行，并通过外部注入的 GPG keyring 签名；私钥不得放入仓库或输出目录：

```sh
ROUTEFORGE_SIGNING_KEY=<完整指纹> \
GPG_BIN=gpg GO_BIN=/path/to/go NPM_BIN=/path/to/npm \
SOURCE_DATE_EPOCH=<固定Unix时间> VERSION=0.5.0~beta1 \
./scripts/release.sh
```

发布目录包含 `.deb`、单二进制、tar.gz、SHA-256 清单、SPDX 2.3 SBOM、manifest、分离签名和公钥。release 模式还要求 `govulncheck` 和可访问 npm registry 的高危审计；接收方先核对发布说明中的公钥指纹，再执行：

```sh
./scripts/verify-release.sh ./release/0.5.0~beta1/amd64 ./release/0.5.0~beta1/amd64/routeforge-release-key.asc
```

`verify-release.sh` 会验证每个制品的 GPG 分离签名、manifest 摘要/大小、版本和 SBOM 文档。没有签名密钥时只能使用 `build.sh`/`build-deb.sh` 的本地开发产物，不能将其标记为 Beta 发布。

## 安装及显式启动

先在隔离环境或专用测试机中确认 NetworkManager 管理接口、dnsmasq/53 端口没有冲突，以及 Docker/其他防火墙的全局转发策略兼容。依赖包安装本身可能启动其各自服务，因此不要在远程生产网络直接试装。

```sh
# 依赖已在隔离测试环境准备后，执行只读预检，不安装包。
sudo ./scripts/preflight-deb.sh ./build/routeforge_0.5.0~alpha3_amd64.deb -json
# 处理 blocked 并人工复核 warning 后，再安装与启动。
sudo apt install ./build/routeforge_0.5.0~alpha3_amd64.deb
sudo systemctl enable --now routeforge.service
```

RouteForge 的包脚本**不启动、不停止、不重启，也不自动 enable 服务**。默认管理页面监听 `127.0.0.1:8080`，Prometheus 独立监听 `127.0.0.1:9090`；通过 SSH 本地端口转发访问，或配置 HTTPS 反向代理。`/etc/default/routeforge` 是由 dpkg 保留本地修改的 conffile；其中 `ROUTEFORGE_OPTIONS` 可调整监听与确认时间，不应存放令牌。管理监听非 loopback 地址须同时启用 `-secure-cookies`；Prometheus 监听固定要求 loopback。

- `/usr/bin/routeforged`：内嵌 Web 的守护进程，新增离线维护子命令。
- `/usr/lib/systemd/system/routeforge.service`：以 root 调用网络后端；限制不能阻断 nft/sysctl/NetworkManager 写入。
- `/etc/routeforge/secret.key`：守护进程首次启动时生成的 32 字节网络秘密主密钥，0600；不属于数据库备份，WireGuard/PPPoE 恢复必须使用匹配密钥。
- `/var/lib/routeforge/routeforge.db`：SQLite；父目录 0700。
- `/var/lib/routeforge/routeforge.db.lock`：守护进程与维护操作的排他锁，**不要删除锁文件来绕过检查**。
- `/var/lib/routeforge/backups/`：升级/卸载前生成的 0600 SQLite 备份与 `.db.json` 校验清单，目录 0700。
- `/usr/share/doc/routeforge/LICENSE`、`NOTICE`、`copyright`、`THIRD_PARTY_NOTICES.md` 和 `RELEASE_VERIFICATION.md`：许可证、依赖声明和签名验证说明；发布 SBOM 位于随制品提供的 release 目录，不写入 SQLite。

服务启动后首次从可信来源打开 Web 创建唯一管理员；旧 `admin.token` 在升级时保持原样但不再参与认证。新网络配置仍必须通过认证 API 的 ChangeSet 流程显式应用。

## 冷升级

只读预检的返回码、未覆盖项及 networkd 边界见 [兼容矩阵](COMPATIBILITY.md)。预检不是自动安装门禁，也不会阻断启动时的恢复。VM 生命周期演练不属于当前版本的必需步骤。

1. 在 Web 中完成确认/回滚；不要在应用或待确认期间停止服务。
2. `sudo systemctl stop routeforge.service`。
3. `sudo /usr/bin/routeforged maintenance check`，确认状态可维护。
4. `sudo apt install ./routeforge_<新版本>_<架构>.deb`。
5. 检查升级输出的备份路径与 `/etc/default/routeforge`，再显式启动服务。

运行中的 daemon、活动 ChangeSet、持有快照的失败 ChangeSet、未知状态或损坏数据库都会阻止维护。失败的“应用前校验”没有快照时可以升级。若存在未完成恢复，先重启原服务处理；不要修改 SQLite 状态来强行绕过。维护期间不要并发手工启动 daemon。

备份通过只读源连接执行 SQLite `VACUUM INTO`，包含已提交 WAL 数据，不依赖复制 `.db` 文件；检查/备份不迁移源库，也不修改主机网络。数据库迁移发生在管理员显式启动新服务时。配置阶段可能额外生成一次安全备份；不会覆盖旧备份。备份包含管理会话和审计等敏感数据，请限制读取。

M5.2 使用 schema 版本账本，迁移失败整体回滚，拒绝高于当前程序支持范围的数据库；新版包脚本拒绝包版本降级。`maintenance verify`/`restore` 支持带清单的离线状态恢复，但不会恢复宿主网络，也不能用于软件降级。恢复会保留旧库安全备份、注销旧会话并使旧待执行计划失效。详细命令、兼容范围与失败处理见 [备份恢复指南](BACKUP_RESTORE.md)。

WireGuard/PPPoE 主密钥需要轮换时，先停服务并备份，再使用 `maintenance rotate-secret-key -secret-key <旧路径> -new-secret-key <新路径>`；成功后修改 `ROUTEFORGE_OPTIONS` 指向新路径再启动。该操作不覆盖旧密钥，完整顺序见备份恢复指南。

## 移除与 purge

先完成所有 ChangeSet 并停止服务，再执行 `sudo apt remove routeforge`。脚本会检查并备份状态，移除该服务的开机启用链接，但不会改变已应用的 NetworkManager profile、dnsmasq/sysctl 文件或 nftables 规则；网络可能继续工作，但不再有 RouteForge 回滚守护。需要撤销网络配置时，应在卸载前另行安排经过验证的维护流程。

`sudo apt purge routeforge` 删除 dpkg 管理的 conffile 和升级遗留的 `admin.token`，**仍保留数据库、锁文件、备份以及已应用网络工件**，避免不可恢复的数据丢失/断网。保留数据中的账户、会话、快照和版本兼容性须在重装前检查；重新安装后若数据库中尚无管理员，则从可信来源打开 Web 完成首次初始化。

## 验证范围

`scripts/test-m51-packaging.sh` 使用非特权用户和临时 dpkg root 验证真实 `.deb` 安装、升级、配置保留、维护保护、清单校验、降级拒绝、离线恢复、移除/purge、内嵌页面与服务 unit 语法。测试不启动宿主 systemd 服务，不安装宿主依赖；`DPKG_ROOT` 非空时仅用 `systemctl --root` 离线处理目标目录中的启用链接，不访问宿主 service manager。完整 PID 1/VM 演练不属于当前版本验收范围。

`scripts/test-m54-release.sh` 会在临时 GPG keyring 中执行两次固定时间发布，比较可重复制品，并验证错误公钥、错误指纹、篡改和缺失文件均被拒绝；其中的扫描器替身只用于离线验证编排，正式发布必须使用真实 `govulncheck` 与 npm audit。

参考：[Debian maintainer-script 生命周期](https://www.debian.org/doc/debian-policy/ch-maintainerscripts.html)、[dpkg DPKG_ROOT](https://manpages.debian.org/testing/dpkg/dpkg.1.en.html)、[SQLite VACUUM INTO](https://www.sqlite.org/lang_vacuum.html)、[SPDX 2.3](https://spdx.github.io/spdx-spec/v2.3/)。
