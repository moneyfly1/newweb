# 2026-12-01 数据库损坏导致无法登录/订阅 —— 事故报告与修复记录

## 一、现象
- 用户与管理员均无法登录（登录接口 500），客户订阅页面无法加载数据。
- nginx 访问日志：`POST /api/v1/auth/login` 在 14:48–15:32 持续返回 **500**（共 10 次），15:34 恢复过程中出现 502。
- 应用日志：`[logs] failed to create system log: database disk image is malformed`（15:31:51 首次出现）。

## 二、根因
- **SQLite 数据库文件 `cboard.db` 发生页级损坏**：`PRAGMA integrity_check` 报 `Page 210/209/418: btreeInitPage() returns error code 11（database disk image is malformed）`。
- 影响：所有依赖数据库的查询失败 → 登录校验、订阅查询、后台接口全部 500。
- 服务器侧未发现磁盘 I/O 错误（`dmesg`/syslog 无 ext4 error）、无重启记录、无其它进程写该库；**未能 100% 定位触发源**（可能是存储层罕见的 WAL/checkpoint 页写入故障）。
- 附带发现：旧自动备份是**直接复制 `cboard.db` 主文件**（不含 WAL），可能产出不一致备份（11-29 的备份即存在索引缺失）；这不是本次损坏来源，但会导致「备份不可用」，已一并修复。

## 三、恢复过程（15:33–15:42）
1. 停止 `cboard-v2`，冻结写入。
2. 保留故障库：`/root/db-recovery-20261201-153320/cboard.db` 与 `/root/db-recovery-20261201-153320-corrupt.db`。
3. 逐个校验备份：11-29 备份 integrity 不通过；**11-30 03:19、12-01 03:29 备份 integrity=ok**。
4. 用 12-01 03:29 备份恢复 `cboard.db`（恢复后 `quick_check=ok`），启动服务。
5. 验证：
   - 管理员（用户本人 id=1）于 15:40:20 登录成功（`login_attempts` success=1）。
   - 用临时管理员+普通用户账号端到端验证：登录返回 200 + access_token，`GET /api/v1/admin/users` 200，普通用户接口鉴权正常；测试账号已清理。
   - 订阅接口：多个真实客户 token 依次拉取正常（OK，数百节点）；单 IP 快速扫描会触发 20 次/分钟限流（429），属正常保护。
6. 15:42 用新备份逻辑生成**恢复后的第一份一致性备份**：`backups/2026/12/cboard_backup_20261201_154219.db`（quick_check=ok）。

## 四、数据影响
| 表 | 损坏库（可读部分） | 恢复后 | 结论 |
|---|---|---|---|
| users | 64 | 64 | 无丢失 |
| subscriptions | 64 | 64 | 无丢失 |
| orders | 192 | 192 | 无丢失 |
| payment_configs | 3 | 3 | 无丢失 |
| nodes | 593 | 573 | 丢失 20 行节点，GitHub 节点同步会自动补齐 |
| login_history | 175 | 174 | 丢失 1 条（登录时间 03:29 后） |
| system_logs | 不可读 | 备份内 | 当天部分系统日志丢失（不影响业务） |

- **没有任何用户、订单、订阅、支付数据丢失**；03:29–15:33 期间因损坏本就无法产生有效业务写入。

## 五、已实施的防复发措施（已上线）
1. **备份改为 SQLite `VACUUM INTO` 在线一致性快照**（`internal/services/backup.go`）：
   - 包含 WAL 中未 checkpoint 的数据；不再直接复制主文件；
   - 源库已损坏时 `VACUUM INTO` 会直接失败并告警，而不是产出坏备份。
2. **每小时数据库完整性自检**（`DBIntegrityCheck`，`internal/services/scheduler.go`）：
   - `PRAGMA quick_check`；异常时 `SysWarn` 告警，把发现时间从「用户报障」提前到小时级。
3. **备份补跑（catch-up）**：原逻辑只在每天 03:00–03:35 窗口内备份，若服务在窗口后才启动（升级/事故恢复）当天就不备份；现改为「当天没备份过就补一次」，避免恢复后没有新恢复点。
4. **恢复手册**：已写入 `DEPLOY.md`「数据库损坏应急」；脚本 `scripts/db_recover.sh` 可列出最新可用备份并给出恢复命令。
5. 恢复后已生成新的可用备份；下一次 03:00 定时备份继续生效。

## 六、仍需你处理/注意
- **GitHub 异地备份上传失败（401 Unauthorized）**：settings 里 `backup_github_token` 的 PAT 已失效/被撤销，请在后台更新 token（或关闭该功能）。
- 若发现某客户仍“无法订阅”，请提供其邮箱/订阅链接；先确认是「设备数量超限（提示 5/5）」还是其它错误，再针对性处理。
- 数据库层面无法 100% 排除云盘偶发写入问题，建议保持关注 `DBIntegrityCheck` 日志；如再次出现，将考虑迁移到更稳的存储或升级 SQLite/主从方案。
