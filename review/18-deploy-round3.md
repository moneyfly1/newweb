# 第三轮修复上线记录（2026-11-30 00:29）

## 一、已上线

### 支付主流程收口（frontend-fixer / task-12）
- 新增 `composables/usePaymentFlow.ts`：统一「createPayment → resolvePaymentAction → 抽屉/跳转 → usePolling」，4 页删除各自 dispatch
- 新增 `components/PaymentMethodPicker.vue`：统一 4 页 6 处支付方式选择（余额/余额抵扣插槽）
- `payment/Return.vue` 轮询迁 `usePolling`（异常不判失败、72s pending、无重新支付语义保持不变）
- `utils/subscriptionUrl.ts`：dashboard/subscription 订阅 URL 工具收口（dashboard -31 行）
- 缓存陈旧修复：GET 缓存 20s→15s、公共配置 5min→30s、写操作成功后统一清缓存
- 量化：页面 -356 行，新增公共模块 443 行；重复点从 4 份 dispatch / 6 处方式网格 / 手写轮询 / 2 份 URL 工具收敛为单点

### 后台双拉修复（mobile-fixer / task-13）
- 新增 `composables/usePageLoad.ts`（onMounted 首屏 + onActivated 跳过首次 + 卸载标记）
- 迁移 15 个后台列表页 → 每次首屏减少约 **20 个重复请求**
- 审计发现：19 处重复 n-pagination、4 份 `.list-pagination` 样式、6 页手写分页可迁 useTable（建议后续）

### 重复代码第二轮审计（deadcode-auditor / task-14）
- 自写重复块检测器：246 文件 / 63,892 规范化行 → 跨文件精确重复块 **101 块 / 88 文件对 / 1,032 行**
- 已实施低风险合并（净 -92 行）：
  - `internal/services/node_link_codec.go`：8 处 Base64 解码片段收敛（vmess×3/ssr×2/socks×3）
  - `internal/utils/download_candidates.go`：handlers 与 ghrelease 两份完全相同 28 行算法收敛
  - CSS：admin/user mobile-card 7 组重复（63 行）→ `:is()` 单份；删 2 条重复工具栏规则
- 剩余可合并估算 450–650 行（admin 页面最大头，建议后续处理）

### Cloudflare 缓存再优化（Lead）
- 新增 **SPA 深链规则**（无扩展名、非 /api /assets /nodes 的 GET → 边缘 60s）
- 验证 HIT：`/`、`/login`、`/admin/login`、`/payment/return`、`/api/v1/payment/methods` 全部 HIT
- **首页热连接 TTFB 0.219s**（首轮优化前 1.2–1.5s）

## 二、验证（00:29）
- 后端构建 OK、`go vet` 干净、`go test ./internal/...` 全绿（包含新增去重测试）
- 前端 `vue-tsc` 0 error、`npm run build` 通过
- 生产：服务 active、0 app error、nginx 0 5xx；首页/深链/API/订阅/登录 POST(401)/管理页全部正常
- CF purge 成功；边缘缓存 HIT + 冷热 TTFB 0.88s / 0.22s

## 三、回滚点
- 后端：`cboard.bak-round3-*`（round2/round1 保留）
- 前端：`frontend/dist.bak-round3-*.tar.gz`
- CF：ruleset 可重新 PUT 旧规则（规则内容记录在 review/10-task-board.md 与 scripts/cf_purge.py 注释）

## 四、下一轮
1. 跨标签页管理员旁观 session 根治（sessionStorage per-tab + 请求拦截器 token 优先级；中等风险）
2. `ListPagination` 组件（19 处）+ 4 份 `.list-pagination` 样式下沉 + 6 页手写分页迁 `useTable`（中风险）
3. 低风险页面去重：help 复用 LegalArticle/useScrollSpy、ThemePickerDrawer、UserDetailDrawer 用 subscriptionUrl
4. Go handlers 样板去重（~270 行，中风险）；支付适配器共享段（高风险，需真实回调回归）
5. 产品决策：UA 伪装浏览器绕过设备限制、订阅折现套利、退款口径
6. 工程项：`.git` 历史瘦身（274MB，需 force push）、CF 0-RTT 评估（有重放风险暂不开）
7. 代码 checkpoint / commit & push（待你确认）
