# 白羊 API · rc.48 渠道健康集成版

基于 New API v1.0.0-rc.48（706144769e5bed5a47b78721e3bb11da3cf4c0b9），保留白羊首页、配色、Logo、中英双语、钱包定制和智商检测入口，集成原生渠道健康监控。

## 构建

```bash
docker build -t baiyang-api:rc48-verified .
```

Dockerfile 从公开基础镜像独立构建，不依赖演示站镜像或预编译目录。使用 Node 22.22.0、Bun 1.3.11、Go 1.26.10；TypeScript 7.0.2 在锁文件中固定。

```bash
cd web
bun install --frozen-lockfile
bun run build
bun run typecheck
bun run test:health
```

根目录 Go 回归：`CGO_ENABLED=0 go test -p 2 ./model -run TestChannelHealth -count=1`，以及 `CGO_ENABLED=0 go test -p 2 ./router ./middleware -count=1`。

GitHub Actions 的 **Verify custom New API image** 工作流可手动触发测试与干净镜像构建，不会部署服务器、发起模型调用或推送镜像。

## 渠道健康

- 公开页面 `/health`，按分组 × 模型展示近 24 小时真实请求统计。
- 成功率、首字延迟 P50、缓存命中率和 48 段历史状态。
- root 管理员在页面打开监控设置，选择本站分组与模型；规则支持独立折叠。
- 无流量显示未知，不主动请求模型。默认最小样本 5、健康/警告阈值 95%/80%、刷新 60 秒，可由管理员修改。
- 单轮 50000 原始日志预算；超限/过期/查询异常不发布部分统计，返回不可用。

## 主站使用

见 [部署与验收边界](docs/deployment/README.md)。保持主站原数据库、Redis、密钥、端口、挂载和反向代理，仅切换验证后的应用镜像。不能用演示站数据库覆盖主站。

原有 `new-api-channel-health-source.zip` 是仓库原先保留的 rc.47 历史包，不代表当前源码；以本分支 VERSION 为准。

保留 `LICENSE`、`NOTICE`、`THIRD-PARTY-LICENSES.md` 和 `docs/channel-health-reference/`。本仓库不包含部署凭据和业务数据库。
