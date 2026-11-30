# 第十轮修复上线记录（2026-11-30 01:20）

## 一、本轮已上线

### 前端：第四轮去重（task-27）
- 新增 `utils/userLineType.ts`：users/subscriptions 重复的线路类型文案/标签映射收敛（各 -19 行，`handleLineTypeChange` 原样未动）
- `BatchSelectBar` 新增可选 `:selection` 简写（纯增项、向后兼容），迁移 6 个最简页（announcements/abnormal-users/packages/coupons/levels/email-queue），共 -49 行
- `AdminTableCard`/`AdminFormDrawer`：完成评估（表格骨架 12 页、抽屉骨架 9 页，但页面差异大、需 formRef 透传），**本轮不实施**，报告给出 API 建议与风险（预计 -24~-32 / -80~-110）
- 重复检测：聚焦精确重复块 682→674 行、最大块仍 16L、业务逻辑级重复 0

### 后端：staticcheck 清理
- 修复 SA4000（两处测试「同一表达式比较」，改为先赋值再比较，保持测试意图）
- 修复 S1008×2、S1002（等价简化，行为不变）
- `staticcheck -checks='SA*,S1*' ./...` 全绿（ST1005 专有名词大小写、ST1000 包注释等纯风格项按约定不阻塞）

### 工程化：质量门禁
- 新增 `scripts/dup_check.py`（无依赖重复代码检测器，窗口 8 行、跨文件、规范化去注释）+ `.dup-baseline.json`（基线 108 块/1064 行，允许 +10%+20 行）
- `.github/workflows/ci.yml` 新增 **duplicate-code gate** job；backend job 增加 staticcheck（建议性不阻塞）
- 新增根目录 `README.md`（项目结构/开发命令/质量门禁/部署入口）；`DEPLOY.md` 增加质量门禁章节

## 二、验证（01:20）
- Go：build/vet OK、`go test ./internal/...` 8 包全绿、staticcheck(SA*/S1*) 干净
- 前端：`vue-tsc` 0 error、`npm run build` 通过；`dup_check.py` 通过（1056 ≤ 允许上限）
- 生产：服务 active、0 error；全部路由 200（含 `/nodes`）、API/subscribe 200、登录 401、**9MiB 请求体 → 413**、资产 15/15 200、CF 缓存 HIT、首页热连接 TTFB 0.27s
- 部署：`scripts/deploy_frontend.sh` 原子替换 + 校验通过，dist 5.6MB/512 文件

## 三、回滚点
- 后端 `cboard.bak-round10-*`；前端 `dist.bak-*`（最近 3 份）；nginx `*.bak-*`
- 本轮新增：`utils/userLineType.ts`、`scripts/dup_check.py`、`.dup-baseline.json`、`README.md`；BatchSelectBar 纯增 prop

## 四、剩余
1. 可选：AdminTableCard/AdminFormDrawer（中风险，报告已给方案）、BatchSelectBar 其余 9 页接入（可再 -70 行）
2. 真机手机端抽查（393×852、844×390 横屏）
3. 基线收敛：随重构逐步 `--update-baseline` 降低阈值
4. **待用户**：产品决策 3 项、commit/push（约 170 文件）、`.git` 瘦身（274MB）
