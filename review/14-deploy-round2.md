# 第二轮修复上线记录（2026-11-30 00:14）

## 一、已上线

### 速度（Lead，Cloudflare API）
- 用服务器 acme.sh 里的 CF Token 创建 **Cache Rules**：HTML 外壳 `/`、`/index.html` 边缘 60s；公共 GET API（`/config`、`/payment/methods`、`/packages`、`/packages/*`、`/announcements`、`/software/versions`）边缘 60s，浏览器 TTL bypass
- **SSL Full → Full (strict)**（证书已有效）；**Always Use HTTPS = on**；Brotli、HTTP/3 已开
- nginx HTML 头改 `max-age=0, s-maxage=60, stale-while-revalidate=60`（浏览器即时生效 + 边缘缓存，不再 REVALIDATED 回源）
- **效果**：首页热连接 TTFB **1.2–1.5s → 0.25–0.27s**（约 5x）；API 热连接 0.68s → 命中边缘缓存；冷连接仍受 CF 边缘距离（AMS）限制
- 新增 `scripts/cf_purge.py`：每次前端发版后自动 purge 7 个 URL（已接入 deploy.sh）

### 后端第二轮（backend-fixer）
1. **8 个既有失败单测全部修复**（均为测试数据/断言过期，未改生产逻辑；`go test ./internal/...` 全绿 8 包 0 FAIL）
2. **删除 12 个死函数** + `BasePaymentConfig` + 孤儿 `ErrPaymentNotConfigured`；去重后另删 4 个被取代函数（`deadcode` 仅剩 3 个仅测试引用）
3. **epay/codepay 去重**：抽 `services/gateway_compat.go`（epay 381→202、codepay 428→312，净 −76 行），保留两协议验签差异
4. **github_nodes/config_update 生命周期去重**：抽 `services/service_lifecycle.go`（日志缓冲/定时循环/幂等停止；两文件 452→406、600→558）
5. **顺带修复真实 bug**：退款响应纯文本 `success` 分支因 ParseQuery 顺序永远不可达 → 误判退款失败（可能诱发重复退款）
6. 新增 12 个测试；`go vet` 干净；`-race`（services/worker）通过

### 前端去重（frontend-fixer）
1. `components/LegalArticle.vue`：Privacy/Tos 共用壳，两页 **366→127 行/页（-65%）**
2. `utils/payment.ts#resolvePaymentAction`：4 份支付分流 if 链收敛为 1 份（统一「显式 payment_mode 优先」）
3. `composables/usePolling.ts`：递归 setTimeout + runId 守卫 + 目标 id 固化 + 异常容错 + onUnmounted 清理，替换 4 页各一份轮询
4. 支付抽屉组件化：`PaymentQrDrawer`/`PaymentCodepayDrawer`/`PaymentCryptoDrawer` 替换 **12 套**重复模板
5. `PAY_METHOD_META`/`getPayMethodMeta`/`getPaymentLabel` 收口 utils；`formatDateTime` 单一实现
6. 页面/法律页共 **-1014 行**，新增公共文件 5 个 799 行；入口包 218.73→218.77KB（gzip 64.14KB，持平）

### 手机端/身份（mobile-fixer）
1. `admin/subscriptions` login-as 修复：写 `token/refresh_token/user_info` + `admin_session` 完整快照，与返回后台逻辑兼容
2. `admin/settings` 根容器 `.admin-page-shell` 统一（保留 scoped 样式）+ 手机吸顶标题/FAB
3. `pull-indicator` CSS 7 份重复（每份 21 行）→ 全局 1 份；**构建产物 `.pull-indicator` 从 8 处降为 1 处**
4. 复核上一轮手机修复全部仍成立

### 清理
- 删除 `install.sh`（857 行过期）、`output/`、`.well-known/acme-challenge/probe.txt`、本地 8.4MB 旧日志

## 二、验证（00:15）
- 服务 active、0 error、nginx 0 5xx、upstream keepalive 2 条
- 首页/API/订阅/登录/管理页/法律页全部 200；首页 HIT、热连接 0.27s
- 支付方式 3 种（alipay/codepay_alipay/codepay_wxpay）
- CF purge 成功（7 URL）

## 三、回滚点
- 后端：`cboard.bak-round2-*`（上一轮 `cboard.bak-20261129-*`）
- 前端：`frontend/dist.bak-round2-*.tar.gz`（含更早 `dist.bak-*`）
- nginx/证书/CF 规则变更均有备份或可 API 回改（ruleset 可 PUT 空规则/删除）

## 四、下一轮待办（见 review/10-task-board.md）
- `usePaymentFlow` + `PaymentMethodPicker`（支付主流程再收敛，需真实下单回归）
- `Return.vue` 轮询迁 `usePolling`；dashboard/subscription 订阅 URL 工具函数去重
- 15 个后台列表页 onMounted+onActivated 双拉 → `usePageLoad`
- 跨标签页管理员旁观 session 根治（sessionStorage/一次性 token）
- 产品决策：UA 伪装浏览器绕过设备限制、订阅折现套利、退款口径
- 工程项：`.git` 历史瘦身（274MB）、CF 0-RTT 评估、SPA 深链边缘缓存
