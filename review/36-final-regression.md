# 全站最终回归报告（2026-11-30 01:15）

> 范围：本轮重构（useTable/ListPagination/usePageLoad/支付组件/订阅/日志等）+ 基础设施（cert/CF/nginx/安全头）后的整体回归。
> 结论：**核心链路全部正常**；回归中发现并修复 1 个真实路由 bug；无 P0/P1 回归。

## 一、构建与测试
| 项目 | 结果 |
|---|---|
| Go build / vet | OK / 干净 |
| Go test `./internal/...` | 8 包全绿 0 FAIL |
| 前端 `vue-tsc --noEmit` | 0 error |
| 前端 `npm run build` | 通过（dist 512 文件 / 5.6MB） |

## 二、路由与页面（HTTPS，经 Cloudflare）
- 全部 200：`/`、`/login`、`/register`、`/admin/login`、`/payment/return`、`/nodes`、`/node-status`、`/dashboard`、`/orders`、`/subscription`、`/recharge`、`/help`、`/tos`、`/privacy`、`/tickets`
- SPA 深链边缘缓存 HIT（`/`、`/login`、`/admin/login`、`/payment/return`）

## 三、接口与资源
- 公共 API 全 200：`/config`、`/packages`、`/announcements`、`/payment/methods`（含 3 种码支付方式）、`/software/versions`
- 订阅接口：Shadowrocket UA → 200 / 25,332B（节点正常）
- 登录 POST：401（正常鉴权）
- 请求体上限：9MiB JSON → **413**（中间件生效）
- 静态资源：服务器当前构建 15/15 抽样 200；图标 `/client-icons/*` 200 + CF HIT
- 无 AppleDouble `._*` 文件

## 四、安全与 CDN
- 证书：`new.moneyfly.top`（至 2027-02-27）、`dollarsfly.top`（至 2026-12-22）直连 `ssl_verify=0`
- CF：SSL=**strict**、Always Use HTTPS=on、Brotli=on、HTTP/3=on、Cache Rules **3 条**（HTML/深链/公共 API）
- 响应安全头：HSTS、X-Content-Type-Options、Referrer-Policy、X-Frame-Options、Permissions-Policy 在 HTML/资源/直连域名均生效
- nginx `-t` 通过；upstream keepalive 生效

## 五、数据与运行环境
- SQLite `integrity_check`/`quick_check` = **ok**；WAL 正常
- Redis PONG；备份最新 2026-11-29 03:25（每日自动）；磁盘 53%
- 应用日志 0 ERROR/panic；nginx 0 5xx（近期日志）

## 六、本轮回归中发现并修复的问题
1. **`/nodes` 路由被 nginx 遮蔽**：`location /nodes/`（proxy_pass 末尾斜杠）会让 nginx 对 `/nodes` 自动 301 到 `/nodes/` → 落到后端 404。已加精确匹配 `location = /nodes { try_files /index.html =404; }`（两个 vhost），修复后 `/nodes` 200 交给 SPA 再跳 `/node-status`。
2. 资产抽样误报：用「本地构建清单」去抽样服务器已上线构建会产生假 404（两次构建 hash 不同）；已改为**以服务器当前 dist 清单**抽样，15/15 通过。已在 DEPLOY.md 固化「禁止用本地清单判断服务器状态」。

## 七、性能（当前测量）
- 边缘缓存 HIT；首页热连接 TTFB 0.25–0.66s（受当前到 CF 边缘链路波动影响；优化前 p50 1.24s）
- 首屏 JS/CSS 均由 CF 边缘提供，静态资源 30 天 immutable
- 首屏体积：入口 64.9KB gzip + vue 42.8KB + http 14KB + css 8KB（echarts 已分包不阻塞）

## 八、已知残余（非阻塞）
- 真机验证需人工抽查：393×852 手机端（优惠券翻页、工单/邮件详情、日志 7 Tab、订阅行内编辑）与 844×390 横屏
- 产品决策项（UA 设备限制、退款口径、折现套利）待用户确认
- `.git` 历史 274MB（含历史二进制）瘦身需强推，待用户确认
- 代码未 commit（约 160 文件），待用户确认
