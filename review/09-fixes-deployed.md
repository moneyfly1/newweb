# 修复实施与上线记录（2026-11-29）

> 基于 review/00-summary.md 的 P0/P1 问题，由 3 个 fixer 并行实施 + Lead 部署验证。
> 生产：new.moneyfly.top（后端 systemd `cboard-v2`，前端 nginx `frontend/dist`，CF 代理）。
> 另一站 dy.moneyfly.top 仅修正了其支付宝回调配置，其余未动。

## 一、已上线变更

### A. 基础设施 / P0（Lead 操作）
| # | 修复 | 结果 |
|---|---|---|
| 1 | **源站证书过期 + certbot 续期坏** | `dollarsfly.top` 续期配置里 `renew_hook` 被误放进 `[[webroot_map]]`（被当成域名→webroot，导致续期失败）→ 已移除，dry-run 通过；为 `new.moneyfly.top` 重新签发证书（有效期至 2027-02-27），nginx 改用 `/etc/letsencrypt/live/` 路径；直连源站 `ssl_verify=0` ✅ |
| 2 | **dy 站支付宝回调串到 new 站** | dy `payment_configs.alipay.notify_url/return_url` 改为 `https://dy.moneyfly.top/...`（备份 `/root/dy-payment_configs-backup-*.sql`）✅ |
| 3 | **nginx 优化** | 删除同名死 vhost `new.moneyfly.top.conf`（消除 conflicting server name）；upstream keepalive 32；`proxy_http_version 1.1`；`gzip_static on`；access log 增加 `rt/urt/uct` 计时字段 ✅ |
| 4 | **SQLite 误报修正** | 实测 DSN pragma 生效（`journal_mode=wal busy_timeout=5000 cache_size=-20000 synchronous=NORMAL foreign_keys=1`），无需修改 |

### B. 后端（10 改 + 8 新，`internal/**`）
1. 余额抵扣幂等+同事务+失败回退（`services/order_balance.go` 新增；CreatePayment 重构）
2. 订单过期前自动退余额抵扣（幂等），网关订单告警不自动退
3. 支付回调-过期竞态：支付成功优先补开通 + SysWarn 对账告警 + 条件 UPDATE 防双激活
4. 禁用/删除/批量操作用户后立即失效用户缓存
5. refresh token 吊销语义修复（登出清宽限缓存；改密后旧 token 不可重放）
6. worker 池 panic recover；池满 `ErrPoolFull` 不阻塞 HTTP
7. `/download/resolve` SSRF：link-local/169.254.169.254 黑名单 + 同 IP 拨号防 DNS 重绑定
8. NodeHealth 5min → 可配 `node_health_check_interval_minutes`，默认 **15min**
9. 修 `admin_device_usage.go` 邮件格式串裸 `%`（go vet SA5009）
10. 新增 20 个单测（services 8 / handlers 8 / worker 3 / middleware 1），`go build`+`go vet` 通过

### C. 前端（桌面+手机，30+ 文件）
- **P0 白屏兜底**：`utils/errorBoundary.ts` + `main.ts` errorHandler + `vite:preloadError` + 自动 reload 一次（sessionStorage 防死循环）
- **P0 支付回跳页**：查询异常不再判失败/停轮询，删除「重新支付」入口，改为 pending + 「刷新状态」+「切勿重复付款」
- **KeepAlive**：路由懒加载完成时注入组件 name，修复 12/14 用户页、20/20 后台页缓存失效
- **路由守卫**：仅 401 登出
- **Shop 重复下单**：点套餐只开确认抽屉，点「去支付」才建单（复用同一单+防重），关抽屉取消未支付单
- **isMobile 统一** + 清理死代码；订阅页手机端隐藏二维码
- **轮询/竞态**：4 页 redirect 先挂轮询；充值轮询绑定记录 id；请求序号守卫
- **手机端**：后台 3 张宽表横向滚动；横屏判定 `(pointer:coarse)&&height<=500`；登录限制抽屉；统计页移动端日期预设；知识库/促销卡片化；AuthLayout `100dvh`；长表单弹窗限高；底部 tab 高亮映射
- **管理员身份串味**：login-as 写真实 `token/refresh_token/user_info` + `admin_session` 快照，返回后台可完整恢复

### D. 清理（死代码/冗余）
- 删除：`internal/database/query_builder.go`(+198L 测试)、孤儿组件 `RevenueBarChart.vue`/`RevenueTrendChart.vue`(115L)、`api/admin.ts` 重复附件 API、7 处未使用 import、`useBatchSelection` 多余 export
- 删除构建产物/垃圾：`cboard`(51MB)、`server`(50MB)、`cboard.bak.*`(94MB)、`backend.log`(6MB)、0B 文件、`.DS_Store`
- 重写 `deploy.sh`（原脚本构建命令/端口/二进制名全错）
- 仓库：46 改 / 6 删 / 11 新增（约 +1622/-1158 行）

## 二、上线验证（23:58–00:00）
| 项目 | 结果 |
|---|---|
| `cboard-v2` 服务 | active，启动 0 error，NodeHealth 15m 已生效 |
| 首页 / API / 订阅 | 200 / 200（3 种支付方式）/ 200（25,332B 节点） |
| 直连源站证书 | `ssl_verify=0`（不再过期） |
| 静态资源 | HTTP/2、gzip 64KB、`cache-control immutable 30d` |
| nginx 日志 | `rt=0.005 urt=0.005` 已可观测；upstream keepalive 生效 |
| dy 支付宝回调 | 已指向 `dy.moneyfly.top` |

## 三、回滚点
- 后端二进制：`/www/wwwroot/new.moneyfly.top/cboard.bak-20261129-235527`（及后续）
- 前端：`frontend/dist.bak-20261129-235545.tar.gz`、`dist.bak-clean-*.tar.gz`
- nginx：`/root/nginx-backup-20261129-234848/`
- dy 回调配置：`/root/dy-payment_configs-backup-20261129-234752.sql`
- 证书续期配置：`/root/dollarsfly.top.conf.bak-*`

## 四、待你决策 / 下一轮
1. **性能最大杠杆**（服务器侧已优化完）：CF 缓存规则（HTML/公共 API 30–60s）需要 CF API Token 或你在面板配置；“就近接入”（CF China Network / 香港中转 / 境内 CDN）可省 0.5–1.5s，需预算/备案决策。当前慢的 80–90% 是客户端→CF 边缘国际 RTT。
2. 产品策略类（涉及规则变更，未擅自改）：UA 伪装浏览器绕过设备限制、订阅折现套利、退款是否退余额抵扣/是否清空剩余时长。
3. 8 个**改动前就失败**的既有单测（已用 HEAD 复现），需另开任务修。
4. 跨标签页管理员旁观 session 属架构问题（需 sessionStorage/一次性 token），本轮已缓解未根治。
5. dy 站 `admin/subscriptions` 的 login-as 同款修复（不在本轮文件白名单）。
6. Git 仓库 `.git` 仍 274MB（历史含 94MB 二进制），彻底瘦身需 `git filter-repo` + 强推，建议单独安排。
