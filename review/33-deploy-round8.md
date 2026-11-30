# 第八轮修复上线记录（2026-11-30 01:03）

## 一、本轮已上线（前端）

### logs 页 7 个 Tab 统一 useTable（task-23）
- 7 个 Tab（审计/登录/注册/订阅/余额/佣金/系统）各一个 `useTable` 实例；`asPage()` 兼容 `{items,total}` 与数组两种响应；工厂函数保证每个实例排序状态独立
- 删除 7 份 reactive pagination、7 个 sortState、7 组 loading/data、7 个加载函数；变量以别名保留 → **模板零改动**；文件 1185 → 907 行（**-278 行**）
- 保留：初始只加载审计 Tab、切 Tab 懒加载、清空后刷新、7 个独立分页、批量复制、系统筛选语义
- `coupons` 无引用 `handlePageChange` 删除；全站确认无其它死分页 handler

### subscriptions 管理页数据层迁 useTable（task-24）
- 只迁「列表/分页/排序/筛选/loading」：`usePageLoading`→`useTable.loading`、手写 pagination/tableData/sortState→useTable、请求拼参→getParams、行派生字段→afterLoad；`fetchData` 保留为同名包装，业务动作调用点零改动
- 排序映射、默认排序、回第 1 页、桌面/手机分页绑定保持不变；业务动作（行内改期/设备/备注/线路、批量、重置、邮件、二维码/链接、login-as、详情抽屉、usePageLoad 激活刷新）一行未改
- 改善：useTable 自带请求序号守卫；桌面去掉 `@update:page/page-size` 双触发隐患

## 二、部署过程与一次生产事故（已修复）

- 事故：清理服务器 `dist` 时用「本地当前构建文件清单」对比服务器，导致删除了**已上线构建**的部分懒加载 chunk → 部分懒路由 404（页面数据未受影响）。
- 处置：立即用本地保留的 round-7 构建 tarball 恢复（index/chunk 校验 200），随后本轮用**干净目录解压 + 校验 + 回滚**方式重新部署 round-8（`dist` → `dist.old`，校验 index/懒 chunk/CSS 均 200 后才删除旧目录）。
- 经验固化：**禁止用本地构建清单清理服务器 dist**；以后只用完整 tarball 解压/替换，并用 `COPYFILE_DISABLE=1` 打包避免 macOS `._*` 冗余文件。

## 三、磁盘清理
- 前端 dist：`64MB / 8106 files` → **5.6MB / 509 files**（清历史 chunk 与 513 个 AppleDouble 文件）
- 服务器保留最近 3 个后端二进制与 3 个 dist 备份（更早删除），释放约 200MB+
- 服务器 `/tmp` 部署包清理

## 四、验证（01:04）
- Go：build OK、`go test ./internal/...` 全绿（8 包 0 FAIL）
- 前端：`vue-tsc` 0 error、`npm run build` 通过（509 文件/5.5MB）
- 生产：服务 active、0 error、0 5xx；首页/深链/登录/管理页 200、懒加载 chunk 200、API/订阅 200、登录 POST 401
- CF 缓存 HIT（`/`、`/login`、`/admin/login`、`/payment/return`）；首页/API 热连接 TTFB 0.25–0.66s（受当前到 CF 边缘链路波动影响）
- 磁盘：dist 已瘦身，回滚点保留

## 五、剩余
1. review/17 剩余 admin 页面级重复（~700 行）中低风险项（需逐页回归，谨慎）
2. 全站最终回归抽查（手机端关键页 + 支付分流 + 管理端列表）
3. **待用户**：产品决策 3 项、commit/push、`.git` 瘦身
