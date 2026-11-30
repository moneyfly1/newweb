# 第九轮修复上线记录（2026-11-30 01:15）

## 一、本轮已上线（前端）

### 最终手机端回归审查（task-26）
- 37 个页面逐页复核 + 8 项重点检查（useTable 手机分页、ListPagination 绑定、卡片/表格分支、`.n-modal` 限高、横屏断点、支付方式卡片 393px、日志 7 Tab、订阅行内编辑）
- 修复 3 处：
  1. `admin/coupons` 手机端**没有分页入口**（服务端分页但手机卡片无分页器，只能看第一页）→ 补 `ListPagination`
  2. `admin/tickets` 工单详情抽屉 descriptions 手机改单列
  3. `admin/email-queue` 邮件详情弹窗手机改单列
- 只报告不修：logs 手机加载无骨架、用户端 order 原生分页未组件化、盲盒 tooltip 触屏不可触发（需产品确认）

### 第三轮 admin 去重（task-25）
- 重跑检测器：admin+dashboard/help 精确重复块 70 个/682 行，**最大块仅 16L**（review/17 时 25L）；20L+ 纯业务重复已清零
- `useClientDownloads`（新 209L）：dashboard **994→853**、help **922→828**（删两份客户端下载逻辑 ~235 行）
- `useBatchToggle`（新 50L）：announcements/packages/coupons 批量启停统一
- admin scoped CSS → 全局（config-update -33 / settings -28 / email-queue -13）
- login-as 抽 `startImpersonationFromLoginAs`（users -18 / subscriptions -16）
- 合计页面侧约 -386 行，新增公共实现 +314（净 -70），6 类重复收敛为单份

## 二、最终回归（review/36-final-regression.md）
- 构建/测试全绿；全部 SPA 路由与公共 API 200；订阅正常；9MiB → 413；证书有效；CF strict/HTTPS/Brotli/HTTP3 + 3 条缓存规则；安全头生效；SQLite integrity ok；Redis 正常；0 error / 0 5xx；边缘缓存 HIT
- **回归发现并修复**：`/nodes` 被 nginx `location /nodes/` 自动 301 遮蔽 → 加精确匹配位置，修复后 200
- 性能：首页热连接 TTFB 0.25–0.66s（优化前 p50 1.24s），首屏资源全部走 CF 边缘

## 三、部署方式升级（固化事故经验）
- 新增 `scripts/deploy_frontend.sh`：备份 → 临时目录解压 → 校验入口 JS → 原子替换 → 本机校验入口+懒 chunk 200 → 失败自动回滚 → 清理旧备份（保留 3）→ CF purge
- 新增根目录 `DEPLOY.md`：生产构成、前后端部署流程、CF/证书/回滚点/常见坑（含 `renew_hook` 位置、dist 清理禁忌、两站隔离）
- 本轮 frontend 即用该脚本部署成功（512 文件/5.6MB，无 `._*`）

## 四、验证（01:15）
- 服务 active、0 error、0 5xx；路由/资源/API/订阅/登录 POST 全部正常；`/nodes` 200；资产 15/15 200；CF HIT
- dist 5.6MB/512 文件；回滚点保留最近 3 个 dist 备份与 3 个二进制

## 五、剩余
1. 中风险可选重构：`AdminTableCard/AdminFormDrawer`（-200 行级）、`utils/userLineType.ts`（-15~20L）、BatchSelectBar `:selection` 简写（-80L）
2. 真机手机端抽查（393×852、844×390）
3. **待用户**：产品决策 3 项、commit/push、`.git` 瘦身
