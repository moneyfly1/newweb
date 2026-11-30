# 总收口报告（new.moneyfly.top 全面修复 / 提速 / 去重）

> 时间：2026-11-30；执行方式：多子代理并行审计 + Lead 修复/部署/回归；所有上线均保留回滚点。
> 详细逐轮记录：`review/00-summary.md`、`review/09-fixes-deployed.md`、`review/14/18/22/23/27/30/33/37/39-deploy-*.md`、`review/36-final-regression.md`；任务看板 `review/10-task-board.md`。

## 一、你最初提出的 5 个问题：全部闭环

| 问题 | 根因 | 处理与证据 |
|---|---|---|
| 客户 `lms78987@sina.com` 小火箭订阅不了 | 客户用了**错误域名** `sub.moneyfly.dpdns.org`（指向 dy 站 → 908B 错误节点）；正确 `sub.dollarsfly.top` 返回 25,332B | 后台设置 `subscription_domain=https://sub.dollarsfly.top`（唯一来源）；用 Shadowrocket UA 复测 200/25,332B；`.env` 里失效的 `SUBSCRIPTION_DOMAIN` 已确认代码不读取（建议删除） |
| 订阅地址“搞错了、看后台设置” | 后台域名设置与 .env 双份，易误读 | 已确认后台设置生效；部署文档写明唯一来源 |
| 两个网站不能相互影响 | dy 站支付宝回调曾指向 new 站 | dy **live DB** 三条支付配置全部指向 `dy.moneyfly.top`（已核）；dy 服务独立（unit `cboard`，端口 8000，独立库），本次所有改动仅 new 站 |
| 码支付二维码弹窗要有支付宝/微信图标 | 缺图标组件 | `PaymentQrDrawer` 顶部渲染 `PayMethodIcon`，按 `pay_type` 识别：`codepay_alipay`→支付宝图标、`codepay_wxpay`→微信图标（`includes('wx')` 命中）；后端 `buildPaymentURLResult` 返回 `pay_type`，四个下单/充值/订阅入口均透传 |
| 全面审查/删冗余/提质量/提速度 | 长期累积 | 见下文分项 |

## 二、审计范围与执行
- 审计：5 个子代理（后端/前端/手机端/性能/死代码）× 多轮，报告 `review/01..08`、`11..17`、`19..21`、`24/25/26/28/29/31/32/34/35/38`。
- 修复：`review/09、14、18、22、23、27、30、33、37、39` 共 10 轮上线，均先本地 build/typecheck/test，再原子部署 + CF purge + 线上验证 + 保留回滚点。
- 代码量：约 170 文件变更；删除死代码/重复实现数千行（含 195MB+ 构建产物与历史二进制清理）。

## 三、目标清单逐项核对

### P0/P1/P2 遗留 ✅
- 证书过期/续期坏（root：`renew_hook` 误放进 `[[webroot_map]]`）→ 已修、已续期
- 支付结果页误判失败/重复支付 → 重写为「异常不判失败 + 待确认 + 刷新」
- 重复下单/余额双扣/回调与过期竞态/订单过期退款 → 事务化 + 幂等 + 条件更新 + 退款
- 禁用用户缓存 5 分钟、refresh 吊销、worker panic、SSRF → 全部修复
- 订阅缓存客户端串味（V2RayN socks）、VerifyCode/Register 冲突、盲盒并发、余额流水事务 → 全部修复并回归测试
- 手机端 8 项 + 最终 37 页回归复核（含 coupons 手机分页缺失、tickets/email-queue 详情列数）

### 8 个既有失败单测 ✅
- 全部修复（测试侧问题），`go test ./internal/...` 8 包 0 FAIL；CI 增加 build/vet/test

### 死代码清理 ✅
- 删除 query_builder.go(+test)、12 个死函数、4 个被取代函数、BasePaymentConfig、孤儿组件、7 处无效 import、过期 install.sh、重复上传脚本等；`staticcheck -checks='SA*,S1*'` 干净

### dy 站 login-as 与回调类 ⚠️（按约束未动 dy 代码）
- dy **回调**已核对正确；dy 是独立代码库/服务，**未部署任何 dy 代码改动**（遵守“两站不互相影响”）
- dy 站若也要「login-as 跨标签页隔离」，需在 dy 代码库单独实施（new 站方案可移植，见 review/19）

### 4 个支付页等重复逻辑抽取 ✅
- 支付：`usePaymentFlow`、`usePolling`、`PaymentMethodPicker`、3 个支付抽屉、`utils/payment.ts`（`resolvePaymentAction/getScanPayTip/jumpToPay/PAY_METHOD_META`）、`PayMethodIcon`
- 法律页：`LegalArticle` + `useScrollSpy`（帮助页共用）
- epay/codepay：`gateway_compat.go`（状态码/退款文案兼容）
- github_nodes/config_update：`service_lifecycle.go` 生命周期收敛
- CSS：`.mobile-card` 7 组规则合并、`.list-pagination`/`.log-*` 下沉全局
- 其它：subscriptionUrl（订阅链接）、download_candidates、node_link_codec、ListPagination（27 处）、usePageLoad、useTable（admin 15 页）、useClientDownloads、useBatchToggle、BatchSelectBar `:selection`、userLineType、impersonation、handlers helpers、payment_shared

### 提速 ✅
- 边缘缓存：HTML/深链/公共 GET API 60s（`s-maxage`），浏览器 bypass；发版自动 purge
- 首页热连接 TTFB：优化前 p50 **1.24s** → 现在 **0.22–0.66s**（网络波动）；静态资源 30 天 immutable + Brotli/gzip_static
- 首屏：入口 gzip 约 65KB，echarts 分包不阻塞；外部 CDN 图标全部本地化（无 jsdelivr/raw.githubusercontent 依赖）
- nginx：upstream keepalive、安全响应头、`/client-icons/` 缓存、删同名死 vhost、rt/urt 日志
- DB/任务：SQLite WAL + busy_timeout 等 DSN 参数确认；NodeHealth 5min→默认 15min；dist 由 64MB/8106 文件收敛到 5.6MB/512

## 四、持续质量保障
- `.github/workflows/ci.yml`：backend（build/vet/test + staticcheck 建议性）、frontend（npm ci/vue-tsc/build）、duplicate-code gate
- `scripts/dup_check.py` + `.dup-baseline.json`（当前基线 1064 行，超基线+10%+20 行即失败）
- `scripts/deploy_frontend.sh`（原子替换+校验+失败回滚+CF purge）+ `DEPLOY.md` + `README.md`

## 五、你的决策与落地（2026-11-30）

| 事项 | 你的决定 | 已落地 |
|---|---|---|
| UA 伪装浏览器绕过设备限制 | 先不动，后续再定 | 维持现状，未改代码 |
| 退款口径 | 网站没有退款服务 | 移除商城退款承诺文案；未新增退款策略（管理员内部退款仅处理支付异常） |
| 订阅转余额（折现套利） | 没有订阅转余额这个服务 | **已移除功能**（用户端 API 路由 404、后端 handler、前端按钮/抽屉/封装） |
| Git / 二进制 | 二进制不用提交 | 本地 commit `86e17bd`（226 文件，不含二进制，删除历史跟踪的 cboard.bak 等）；未 push |

> Git 后续：远程尚未推送；`.git` 历史仍约 302MB（含旧二进制），如需瘦身需 filter-repo + 强推，待你确认。

## 六、已知残余（非阻塞）
- 人工验收：按 `review/42-manual-checklist.md` 做真机（393×852、844×390）与真实支付抽查
- 可选重构（已给方案）：AdminTableCard/AdminFormDrawer（-100~200 行）、logs 7 Tab 简写（-7 行）
- Git：push 与 `.git` 瘦身待确认
- dy 站自身的历史问题（如需处理需单独授权，避免影响 new 站）
