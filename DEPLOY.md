# 部署与运维手册（new.moneyfly.top）

> 适用：本仓库（newweb）对应的站点 **new.moneyfly.top**。
> 同服务器的 **dy.moneyfly.top** 是另一套独立代码/数据库，**严禁**用本仓库脚本部署或改动。

## 1. 生产环境构成

| 组件 | 说明 |
|---|---|
| 应用 | Go 单二进制 `/www/wwwroot/new.moneyfly.top/cboard`，systemd 服务 `cboard-v2`（User=www，端口 127.0.0.1:9000） |
| 前端 | `frontend/dist` 由 nginx 直接托管（`new.moneyfly.top`、`dollarsfly.top`、`sub.dollarsfly.top` 共用） |
| nginx | 宝塔版 nginx；vhost：`cboard.conf`（主站）、`dollarsfly.conf`（备用站+订阅域名）；共享文件 `00-cboard-shared.conf`（日志格式 + upstream keepalive） |
| CDN | Cloudflare：仅 `new.moneyfly.top` 走代理；SSL=Full(strict)、Always Use HTTPS、Brotli、HTTP/3 已开 |
| 边缘缓存 | Cache Rules：HTML 壳 / SPA 深链 / 公共 GET API 边缘 60s（浏览器 bypass） |
| 证书 | Let's Encrypt（certbot）；`new.moneyfly.top` 与 `dollarsfly.top` 续期配置已修好 |
| 数据库 | SQLite `cboard.db`（WAL）；每日 03:25 自动备份到 `backups/2026/<月>/` |
| 队列/缓存 | 本机 Redis（与 dy 站共用实例，键名不同） |

## 2. 后端部署（`deploy.sh`）

```bash
# 服务器上：
cd /www/wwwroot/new.moneyfly.top
bash deploy.sh            # 编译 + 重启 + 健康检查
bash deploy.sh backend    # 只更后端
bash deploy.sh frontend   # 只修 dist 权限并清 CF 缓存
```
- 脚本会自动保留最近二进制备份 `cboard.bak-<时间>`，健康检查失败会提示。
- 前端**不要**用 deploy.sh 的 frontend 分支上传文件；按第 3 节流程。

## 3. 前端部署（安全替换，必须用脚本）

本地：

```bash
cd frontend && npm run build
COPYFILE_DISABLE=1 tar czf /tmp/newdist.tgz dist   # 注意 COPYFILE_DISABLE，避免 ._* 冗余
scp /tmp/newdist.tgz vps-moneyfly:/tmp/
```

服务器：

```bash
cd /www/wwwroot/new.moneyfly.top
bash scripts/deploy_frontend.sh /tmp/newdist.tgz
```

脚本流程：备份 dist → 解压到临时目录并校验入口 JS → 原子替换 → 本机校验入口与懒加载 chunk 200 → 失败自动回滚 → 清理旧备份（保留最近 3 个）→ 清 CF 缓存。

**禁止**：不要用「本地文件清单」去删除服务器 `dist` 里的文件（会误删已上线构建的懒加载 chunk，历史事故）。

## 4. Cloudflare

- 缓存清理：`python3 scripts/cf_purge.py`（Token 读取自 `/root/.acme.sh/account.conf` 的 `SAVED_CF_Token`，环境变量 `CF_API_TOKEN` 优先）。
- 规则配置（供追溯）：Cache Rules phase `http_request_cache_settings`：
  1. `/`、`/index.html`：edge 60s，browser bypass
  2. SPA 深链：GET、非 `/api/`/`/assets/`/`/nodes/`、路径不含 `.`，edge 60s
  3. 公共 GET API：`/api/v1/config`、`/packages*`、`/announcements`、`/payment/methods`、`/software/versions`，edge 60s
- 发版后必须 purge（脚本已自动做），否则最长 60s 内可能拿到旧 HTML 壳。

## 5. 证书续期

- `certbot renew` 由 root crontab 每日 03:00 执行，`--deploy-hook` 重载 nginx。
- 关键坑：`/etc/letsencrypt/renewal/*.conf` 里的 `renew_hook` 必须写在 `[renewalparams]` 段内，**写进 `[[webroot_map]]` 段会被当成“域名→webroot 路径”**，导致续期失败（历史事故根因）。
- 检查：`certbot certificates`、`openssl x509 -in /etc/letsencrypt/live/<域名>/fullchain.pem -noout -dates`。

## 6. 回滚点

| 类型 | 位置 |
|---|---|
| 后端二进制 | `/www/wwwroot/new.moneyfly.top/cboard.bak-*`（保留最近 3 个） |
| 前端 dist | `frontend/dist.bak-*.tar.gz`（保留最近 3 个） |
| nginx | `/www/server/panel/vhost/nginx/*.conf.bak-*` 与 `/root/nginx-backup-*` |
| 数据库 | `backups/2026/<月>/cboard_backup_*.db/.zip`（每日） |
| CF 规则 | 记录见上文第 4 节；可用 API 重新 PUT |

## 7. 常见问题

- **改配置后前端没变**：后台设置/支付方式有 30s 公共配置缓存 + CF 边缘 60s，等待或执行 `scripts/cf_purge.py`。
- **订阅地址域名**：后台「系统设置 → 域名设置」的 `subscription_domain` 是唯一来源（`.env` 里的 `SUBSCRIPTION_DOMAIN` 已不再使用）。
- **dy 站串站**：dy 的支付宝 notify/return 必须指向 `dy.moneyfly.top`（历史串站问题已修，勿改回）。
- **磁盘**：前端 dist 应约 5.5MB/500 文件；若膨胀说明旧 chunk 堆积，用安全替换脚本部署一次即可回收。

## 8. 质量门禁

```bash
# 后端
GOFLAGS=-mod=readonly go build ./... && GOFLAGS=-mod=readonly go vet ./... && GOFLAGS=-mod=readonly go test ./internal/...
STATICCHECK_CACHE=/tmp/staticcheck-cache staticcheck -checks='SA*,S1*' ./...
# 前端
cd frontend && npx vue-tsc --noEmit && npm run build
# 重复代码（基线 .dup-baseline.json）
python3 scripts/dup_check.py
```
CI（`.github/workflows/ci.yml`）包含 backend、frontend、duplicate-code gate 三个 job；staticcheck 为建议性不阻塞。

## 9. 数据库损坏应急（2026-12-01 事故后新增）

**症状**：大量登录/接口 500；应用日志出现 `database disk image is malformed`；`sqlite3 cboard.db "PRAGMA integrity_check;"` 报页损坏。

**体检（只读，不改动）**：
```bash
cd /www/wwwroot/new.moneyfly.top
bash scripts/db_recover.sh
```

**恢复（自动停服→保留故障库→选最新通过 quick_check 的备份→恢复→启动→自检）**：
```bash
bash scripts/db_recover.sh --apply
```

**当前防复发机制**：
- 自动备份已改为 SQLite `VACUUM INTO` 在线一致性快照（旧实现直接复制主文件，可能漏 WAL/备份不一致）
- 每小时 `PRAGMA quick_check`（日志 `[DBIntegrity] quick_check ok`），异常时 `SysWarn` 告警
- 自动备份错过 03:00 窗口后会补跑，保证服务在窗口后启动/恢复的当天也有一份可用备份
- 故障现场统一保留在 `/root/db-recovery-<时间>/`
