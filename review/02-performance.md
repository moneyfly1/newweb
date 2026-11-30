# new.moneyfly.top 性能实测报告（只读排查）

- 时间：2026-11-29 23:24–23:35 CST；测试机：本机（中国，出口 IP 171.15.105.237）→ Cloudflare → 源站 Oracle Cloud Tokyo（132.226.1.44）
- 约束：服务器仅只读命令（未改配置/未重启/未写库）；dy.moneyfly.top 未触碰；未改仓库源码
- 结论一句话：**慢不在服务器，在“客户端→Cloudflare 边缘”的国际链路 + HTML/API 不回源缓存**。源站计算 0.3–5.6ms，服务器 90% 空闲；而经 CF 的 TTFB p50 1.0–1.4s、p95 2.0–3.9s，其中 ~80–90% 是网络 RTT。

## 1. 核心实测数据

### 1.1 本机经 Cloudflare 采样（15 轮，curl -w，每次新建连接）
| endpoint | n | TTFB p50 | TTFB p95 | total p50 | conn p50 | TLS p50 | 备注 |
|---|---|---|---|---|---|---|---|
| / (首页) | 15 | 1.241s | 2.286s | 1.775s | 0.246s | 0.580s | 716B，DYNAMIC 不回源缓存 |
| /api/v1/health | 15 | 1.373s | 2.740s | 1.373s | 0.250s | 0.579s | 实际 404（该路径不存在） |
| /api/v1/payment/methods | 15 | 1.320s | 2.411s | 1.556s | 0.244s | 0.799s | 227B，JSON 未被 CF 缓存 |
| /login | 15 | 1.337s | 3.858s | 1.416s | 0.239s | 0.546s | SPA 壳 |
| index-PO4dhExx.js (217KB) | 15 | 1.061s | 1.958s | 2.482s | 0.221s | 0.557s | CF HIT，gzip 63.4KB |
| vue-DWzauifz.js (113KB) | 15 | 1.192s | 2.145s | 1.899s | 0.246s | 0.613s | CF HIT |
| index-wUmb2dGA.css (44KB) | 15 | 0.998s | 2.238s | 1.645s | 0.226s | 0.658s | CF HIT |
| /favicon.svg (555B) | 15 | 1.081s | 2.388s | 1.295s | 0.280s | 0.640s | CF HIT：缓存命中仍 1s+ |

证据：`curl -w "dns/conn/tls/ttfb/total"`，15 轮原始数据 `/tmp/perf/cf_samples.csv`；CF 落点 `curl /cdn-cgi/trace → colo=AMS`（阿姆斯特丹），`ping 104.21.7.176 = 215ms 0% 丢包`。
对照：同机访问 `www.cloudflare.com/cdn-cgi/trace → colo=FRA`（法兰克福）→ **不是本域配置选错节点，而是本机国际出口把 CF 播到了欧洲**（该点需对其他 ISP 用户复核，标注“待验证”）。

### 1.2 绕过 Cloudflare 直连源站（--resolve 到 132.226.1.44，15 轮）
| endpoint | TTFB p50 | TTFB p95 | conn p50 | TLS p50 | 对比经 CF |
|---|---|---|---|---|---|
| / (首页) | 1.064s | 3.065s | 0.144s | 0.580s | CF 1.241s（CF 更慢） |
| /api/v1/config | 0.964s | 2.046s | 0.144s | 0.691s | 经 CF p50≈1.0–1.5s |
| /api/v1/payment/methods | 0.701s | 1.472s | 0.145s | 0.523s | 经 CF 1.320s（直连快 1.9x） |

证据：`ping 132.226.1.44 → 143ms RTT、50% ICMP 丢包`（源站 Tokyo）；源站本机 `curl 127.0.0.1:9000` 首页 **0.4ms**、TLS 443 loopback **5.7ms**。
→ 说明：①源站本身极快；②本机到源站线路 143ms+丢包，TLS 握手要 0.52–0.69s（loopback 仅 5ms），p95 出现 3s 级重传；③CF 边缘 215ms 比源站 143ms 更远，且未缓存请求还要再加 CF→源站一跳。

### 1.3 源站计算开销（loopback，排除网络）
| 接口 | p50 | p95 |
|---|---|---|
| /api/v1/config | 0.32ms | 0.41ms |
| /api/v1/payment/methods | 1.03ms | 1.41ms |
| /api/v1/client/subscribe | 0.42ms | 0.84ms |
| 认证接口（无 token） | 0.30ms | 0.46ms |
| nginx 443 首页（loopback） | 5.6ms | 5.9ms |

→ 源站/DB/Redis 合计 <2ms，占端到端延迟 **<1%**，不是瓶颈。

### 1.4 同连接热请求（诊断“每请求固定成本”）
- CF 缓存资源第二次请求：**TTFB 0.275s ≈ 1×RTT(215ms)** → 每多一个资源就多 ~0.22–0.27s。
- 未缓存首页 HTML：**TTFB 0.966s**（比缓存资源多 ~0.69s = CF→源站往返）。
- 未缓存 API /api/v1/config：**TTFB 0.49–0.75s**。
- 首屏链路 = HTML(未缓存) + index.js + vue.js + css + 首屏 API 串行 ≈ 1.0–1.5s(壳) + 0.2–0.4s(资源) + 0.5–1.5s(API) ≈ **2–3s+**，与用户“很慢”一致。

## 2. 瓶颈排序（附数字证据）

| # | 瓶颈 | 证据 | 占端到端延迟 |
|---|---|---|---|
| 1 | 客户端→CF 边缘 RTT 215ms（落 AMS），TLS 2–3 RTT，冷启动固定 ~0.8–1.1s；连 555B favicon 的 p50 TTFB 都 1.08s | cf_samples.csv、colo=AMS、ping 215ms | ~80–90% |
| 2 | 未缓存请求的 CF→源站往返：HTML warm 0.966s vs 缓存资源 0.275s；API warm 0.49–0.75s；HTML `Cache-Control: no-store`、API 无 CF Cache Rule | curl 热连接对比 | ~10–15% |
| 3 | 源站线路差：本机→Tokyo 143ms/50% ICMP 丢包；直连 p95 3.07s（重传） | ping、direct_samples.csv | 直连场景主因 |
| 4 | 源站计算/DB/Redis：0.32–1.03ms、nginx 5.6ms、DB 仅 12.7MB、Redis 3.18MB | 1.3 节 | <1% |
| 5 | 偶发写抖动风险：SQLite `synchronous=FULL` + `busy_timeout=0` + 每小时 delete+insert 571 行 + 每 5min 571 节点探测（仅变化时 UPDATE） | PRAGMA、app 日志 | 偶发，待观察 |
| 6 | nginx/前端微项：upstream 无 keepalive、无 brotli、首屏 125KB gzip（已分包） | nginx -V、dist | <5% |

## 3. 服务器 / DB / Redis / 定时任务（vps-moneyfly 只读实测）

- **负载/资源**：2 vCPU；load 0.07–0.27；CPU 90–96% idle、0% iowait；内存 3429MB/12011MB used、available 8200MB（swap 已用 289MB，194 天未重启）；磁盘 47G/97G=51%、inode 11%。→ 无 CPU/内存/磁盘瓶颈。
- **进程**：cboard(14775) RSS 79MB 累计 CPU 73min/22天；nginx 2 worker；均正常。dy.moneyfly.top/server（PID 16352，RSS 1.2GB，CPU 4.2%）为无关业务，未操作。
- **SQLite**：`cboard.db 12,767,232B` + `cboard.db-wal 4,334,272B`；`journal_mode=wal`、`cache_size=-2000`(2MB)、**`busy_timeout=0`**、**`synchronous=2(FULL)`**、`wal_autocheckpoint=1000`、page_count 3117、freelist 17。表规模：users 64 / orders 192 / subscriptions 64 / nodes 573 / devices 212 / system_configs 200 / audit_logs 123。→ 数据量极小；`EXPLAIN QUERY PLAN` 抽查热点查询全部走索引、**无全表扫描**（orders→idx_orders_user_id、devices→idx_sub_active_access、nodes→idx_nodes_pinned_online、subscriptions→idx_subscriptions_user_id）。风险点在 `busy_timeout=0`（写冲突立即 SQLITE_BUSY）+ FULL 同步（每事务 fsync）。
- **Redis**：hits 11,032,653 / misses 38,803,088 → **命中率 22.1%**；used_memory 3.18MB、maxmemory=0、keys 1825、clients 25、ops 19/s、uptime 188d。commandstats：evalsha 38.66M 次（限流 Lua 滑动窗口，17.7µs/次）、zrangebyscore 13.29M、exists 23.79M。→ 低命中率主要来自限流/一次性 key（业务形态），且单次 ~µs 级，**不是瓶颈**；“是否浪费”待验证。
- **定时任务（scheduler.go:54 等）**：NodeHealthCheck **5min**（571 节点、20 并发、仅状态变化时逐条 UPDATE）；ConfigUpdate **每小时 :25:43**（删除 571 旧节点 + 导入 571，实测 23:25:43–23:25:45 完成）；GithubNodes ~20min/77 文件；EmailQueue 30s；其余 30min–12h。→ 5min 周期节点探测与 571 次逐条 UPDATE 在 `synchronous=FULL+busy_timeout=0` 下存在与 API 写请求抢锁的偶发抖动风险（当前 5xx 仅 1 条，未见爆发，待验证）。
- **应用日志**：19 天 app log 中 error/warn 仅 4 条，无 slow/locked/timeout 关键词批量出现。

## 4. 访问日志（/www/wwwlogs/cboard.log，最近 2000 + 全量）

- 全量 44,879 条：**4xx 4,768（10.6%）、5xx 1**；最近 2000 条：200×1769、404×187、401×34；404 主要是扫描器（`//assets/.../server/php/`、`/.git/config` 等），非业务。
- 热点：`/api/v1/admin/orders` 330（16.5%）、`/nodes/jumao_nodes.txt` 235、`/api/v1/subscriptions/user-subscription` 96、`/api/v1/client/subscribe` 72、`/api/v1/users/dashboard-info` 65、`/` 60、`/api/v1/client/heartbeat` 50。
- **静态资源基本不回源**：最近 2000 条仅 5 条 /assets/*（CF 缓存生效，`cf-cache-status: HIT`、`age≈90s`、`immutable 30d`）。
- 限制：`log_format` **无 `$request_time`/`$upstream_response_time`** → 无法从日志算慢请求分位（建议补字段，见优化 9）。
- 配置生效确认：`cboard.log` 23:29 仍在增长、`new.moneyfly.top.log` 停留在 3 月 → 生效的是 `cboard.conf`；`new.moneyfly.top.conf` 为同名死配置（且含 TLSv1.1/PHP，未生效但属隐患）。

## 5. nginx / 前端 / 代码层

- **nginx 1.14.2**（无 brotli 模块；含 gzip_static 但未开）：全局 `gzip on level5` + `gzip_types` 完整；实测 index.js 217KB→**63.4KB**、vue 113KB→**42.8KB**、css 44KB→**8.2KB**（压缩正常）。
- 静态缓存：`/assets/ expires 30d + immutable`（正确）；HTML `no-cache,no-store` + CF `cf-cache-status: DYNAMIC`（每次回源）；API `/api/v1/config` 响应 `Cache-Control: public, max-age=60` 但 **CF 未缓存**（无缓存规则，仍 DYNAMIC）。
- `location /api/`：无 `proxy_http_version 1.1`、无 upstream keepalive、无 proxy_buffering 调整 → 每个 API 请求新建到 9000 的 TCP（<5ms，微项）。
- **首屏体积**：HTML 716B + index 217KB + vue 113KB + http 36KB + css 44KB ≈ **410KB 原始 / ~125KB gzip**；`router` 49 个路由全部动态 import，`echarts` 439KB 已单独分包，仅 admin 图表组件引用（`manualChunks` 按 echarts/zrender 拆分）→ **echarts 不阻塞首屏**，前端不是主因。
- **每请求 DB 查询**：认证中间件每请求 1 次 `users` 查询（auth.go:101，token 黑名单有内存缓存）；`/users/dashboard-info` 约 6 条轻量查询（user/level/subscription/orders count/devices count/node stats，user.go:316-346）。数据量 64 用户级，无实际压力；公共端点已有 60s 内存缓存（settings.go GetPublicCache）。
- **证书**：源站 `fullchain.pem notAfter=Nov 29 00:28:55 2026 GMT`，现在 15:32 UTC → **已过期约 15 小时**；CF 仍可用说明 SSL 模式为 Full（非 strict，待验证）。直连源站会报 `certificate has expired`。这是**必须立即处理的可用性风险**（若切 Full Strict 会 526）。

## 6. 优化清单（预期收益 / 风险 / 是否重启）

| # | 动作 | 预期收益 | 风险 | 重启 |
|---|---|---|---|---|
| 1 | 续期源站证书并修复自动续期（Let's Encrypt 今日 00:28 已过期；bt 面板/certbot 定时未生效） | 消除 526/直连失败风险 | 低 | nginx reload（无中断） |
| 2 | CF Cache Rule：`/`、`/index.html` Edge TTL 30–60s（Cache Everything，忽略 Cookie） | 每次导航省 CF→源站 ~0.3–0.75s | 发布延迟 ≤60s | 否 |
| 3 | CF Cache Rule：`/api/v1/config`、`/api/v1/payment/methods` 按源站 max-age=60 缓存（cache key 不含 Cookie） | 热点 API 省 ~0.3–0.7s/次 | 配置变更 ≤60s 生效（服务端已有 60s 缓存） | 否 |
| 4 | 解决“就近接入”：CF China Network（企业）/亚洲 CDN（HK/JP）或境内直连+境外 CF 分流 | **0.5–1.5s（最大收益）** | 中高（DNS/架构变更） | 否 |
| 5 | 改善源站回国链路：Oracle Tokyo 对国内 143ms+50% 丢包，走 CN2 GIA/中转或换机房 | 0.3–1s | 中 | 否 |
| 6 | 首屏：`<link rel=preconnect>` + 103 Early Hints；/api/v1/config 内联或启动时并行预取；CSRF 预取延后到首次写操作 | 0.2–0.5s | 低 | 前端重部署 |
| 7 | SQLite：`busy_timeout=5000`、`synchronous=NORMAL`；NodeHealth 5min→15min 且批量事务；ConfigUpdate 改 UPSERT、避免每小时 delete+insert 571 行 | 消除偶发 SQLITE_BUSY/写放大（峰值 ~571 次 fsync/周期） | 低 | 后端重启 |
| 8 | nginx：upstream keepalive + `proxy_http_version 1.1`；`gzip_static on`；删除同名死 vhost `new.moneyfly.top.conf`（含 TLSv1.1/PHP） | 每请求 <5ms；消除配置隐患 | 低 | reload |
| 9 | `log_format` 增加 `$request_time $upstream_response_time`（现无法量化慢请求分位） | 可观测性 | 低 | reload |
| 10 | 清理 dist 928 个旧 chunk（21MB，历史版本残留 index-*.js 4 份等） | 仅省磁盘/部署时间 | 低 | 否 |

## 7. 限制与待验证

- 慢请求分位无法从 nginx 日志得出（无 request_time）；以 curl 端到端采样替代。
- CF 落点 AMS/FRA 为本机中国移动出口实测；是否为全体境内用户共性问题、是否与 CF “Regional Services/Tiered Cache” 配置有关 → **待验证**（需 CF 面板/多 ISP 探测）。
- CF SSL 模式（Full vs Full Strict）、源站是否允许 CF 之外直连 → 待验证。
- Redis 22% 命中率的业务归因（限流滑动窗口 vs 业务缓存失效）→ 待验证。
- ConfigUpdate 窗口（每小时 :25:43 起 ~2s）是否与用户可感知卡顿相关，需带 request_time 的日志佐证。

## 8. 关键命令（可复现）

```
# CF 采样
curl -sS -o /dev/null -w "dns=%{time_namelookup} conn=%{time_connect} tls=%{time_appconnect} ttfb=%{time_starttransfer} total=%{time_total}\n" https://new.moneyfly.top/
curl -sS https://new.moneyfly.top/cdn-cgi/trace | grep -E "colo|loc|ip="
# 直连源站
curl -sSk -o /dev/null -w "ttfb=%{time_starttransfer} total=%{time_total}\n" --resolve new.moneyfly.top:443:132.226.1.44 https://new.moneyfly.top/
# 源站本机
ssh vps-moneyfly 'curl -o /dev/null -w "%{time_starttransfer}\n" -H "Host: new.moneyfly.top" http://127.0.0.1:9000/api/v1/config'
# 服务器
ssh vps-moneyfly 'uptime; top -bn1; vmstat 1 3; free -m; df -hT; ps aux --sort=-%cpu|head'
ssh vps-moneyfly 'sqlite3 "file:/www/wwwroot/new.moneyfly.top/cboard.db?mode=ro" "PRAGMA journal_mode; PRAGMA cache_size; PRAGMA busy_timeout; PRAGMA synchronous;"'
ssh vps-moneyfly 'redis-cli info stats; redis-cli info memory'
ssh vps-moneyfly 'tail -2000 /www/wwwlogs/cboard.log | awk "{print \$9}" | sort | uniq -c'
```
