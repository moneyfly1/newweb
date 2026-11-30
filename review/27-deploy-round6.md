# 第六轮修复上线记录（2026-11-30 00:50）

## 一、本轮已上线

### 前端去重（task-18 / task-19）
- 新增 `composables/useScrollSpy.ts`：`LegalArticle.vue` 删 54 行、`help/Index.vue` 删 62 行内联滚动高亮逻辑
- 新增 `components/ThemePickerDrawer.vue`：UserLayout/AdminLayout 各删「模板 16 行 + 样式 18 行」重复主题抽屉
- `admin/custom-nodes` 迁 `useTable`：删除手写分页/排序/loading 状态，新增请求序号守卫
- `admin/orders`、`admin/tickets` 迁 `useTable`：tickets **两套分页合并为一份**，消除「对象 onChange + @update:page 双路」潜在双请求
- `isQrCodeUrl` 启发式复核：维持现值（显式 payment_mode 优先，宽规则仅兜底），补文档注释，给出后续收紧前提
- 合计删除约 210 行重复实现（本次 UI 部分）

### 后端支付适配器去重（task-20）
- 新增 `services/payment_shared.go`：`loadGatewayConfig[T]`（收敛 12 处惰性配置加载）、`newPaymentHTTPClient(timeout)`（连接池参数一致，保留 epay 10s/codepay 30s）、`formatPaymentAmount`
- **验签/签名/协议参数/回调语义零改动**；ValidateConfig/IsConfigured/ReadAll 限长等评估后不合并（报告说明原因）
- 新增 9 个测试（配置缓存/错误传播、连接池、金额格式化、epay 交叉验签、stripe webhook 等）

### 前端外部依赖本地化（Lead）
- 从 jsdelivr / raw.githubusercontent 下载 12 个客户端图标到 `frontend/public/client-icons/`（服务器侧下载成功），替换 dashboard/subscription 共 33 处引用
- 结论：**前端已无 jsdelivr / raw.githubusercontent 依赖**（构建产物 grep 确认），降低国内加载失败/变慢风险
- nginx 增加 `/client-icons/` 7 天缓存；CF 边缘 HIT

### 工程化（Lead）
- 新增 `.github/workflows/ci.yml`：backend（go build/vet/test）+ frontend（npm ci + vue-tsc + build），push/PR 自动跑，防回归

## 二、验证（00:50）
- Go：build OK、vet 干净、`go test ./internal/...` 全绿（8 包 0 FAIL）
- 前端：`vue-tsc` 0 error、`npm run build` 通过；dist 含 10 个本地图标
- 生产：服务 active、0 error、0 5xx；首页/API/订阅/图标 200；图标 CF HIT + nginx 7d；首页 HIT、热连接 TTFB 0.28s

## 三、回滚点
- 后端 `cboard.bak-round6-*`；前端 `dist.bak-round6-*.tar.gz`；nginx `cboard.conf.bak-*`
- 本轮新增文件：`useScrollSpy.ts`、`ThemePickerDrawer.vue`、`payment_shared.go`、`client-icons/`、`.github/workflows/ci.yml`

## 四、剩余（下一轮 + 待用户）
1. invites/redeem/mystery-box 3 页 useTable 迁移（剩余手写分页）；admin CRUD 100 行级样板（中风险，报告已给方案）
2. **待用户决策**：UA 伪装浏览器绕过设备限制、订阅折现套利、退款口径
3. **待用户确认**：commit + push（约 150 文件未提交）、`.git` 瘦身 274MB（需 filter-repo 强推）
