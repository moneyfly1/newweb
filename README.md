# CBoard v2（new.moneyfly.top）

订阅管理 / 节点下发 / 支付面板。Go（Gin + GORM + SQLite）+ Vue 3（TypeScript + Vite + naive-ui）。

> ⚠️ 同服务器上的 `dy.moneyfly.top` 是**另一套独立代码/数据库**，与本仓库无关，勿用本仓库流程部署或改动。

## 目录结构

```
cmd/server/          Go 入口
internal/            API / 服务 / 模型 / 工具（handlers、services、middleware…）
frontend/            Vue 3 前端（src/、public/、dist/）
scripts/             cf_purge.py、deploy_frontend.sh、dup_check.py
review/              各轮审计/修复/上线记录与任务看板（10-task-board.md）
deploy.sh            后端部署脚本（编译 + 重启 + 健康检查）
DEPLOY.md            生产部署与运维手册
```

## 本地开发

```bash
# 后端（默认读 .env，SQLite）
go run ./cmd/server

# 前端
cd frontend
npm install
npm run dev
```

## 质量门禁（提交前本地跑一遍）

```bash
# 后端
GOCACHE=/tmp/gocache GOFLAGS=-mod=readonly go build ./...
GOFLAGS=-mod=readonly go vet ./...
GOFLAGS=-mod=readonly go test ./internal/...
GOCACHE=/tmp/gocache GOFLAGS=-mod=readonly staticcheck -checks='SA*,S1*' ./...

# 前端
cd frontend && npx vue-tsc --noEmit && npm run build

# 重复代码门禁（基线见 .dup-baseline.json；确认改进后可用 --update-baseline）
python3 scripts/dup_check.py
```

GitHub Actions（`.github/workflows/ci.yml`）会跑：backend build/vet/test（+ staticcheck 建议性）、frontend typecheck/build、duplicate-code gate。

## 部署

见 [DEPLOY.md](DEPLOY.md)。要点：
- 后端：`bash deploy.sh`
- 前端：本地 `npm run build` + `COPYFILE_DISABLE=1 tar czf`，服务器 `bash scripts/deploy_frontend.sh <tar.gz>`（原子替换、校验、失败自动回滚、清 CF 缓存）

## 关键运维约定

- 后台「系统设置 → 域名设置」的 `subscription_domain` 是订阅域名唯一来源（`.env` 的 `SUBSCRIPTION_DOMAIN` 已废弃）。
- 站点走 Cloudflare（SSL strict、HTTPS、Brotli、HTTP/3），HTML/深链/公共 API 边缘缓存 60s；发版后必须 purge（脚本已自动）。
- 每次上线保留回滚点：后端 `cboard.bak-*`、前端 `dist.bak-*.tar.gz`、nginx `*.bak-*`（各保留最近 3 份）。
