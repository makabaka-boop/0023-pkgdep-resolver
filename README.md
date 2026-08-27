# 软件包依赖解析与版本兼容服务

面向研发团队与 CI 系统的纯后端软件包依赖解析服务。接收包含包名、版本约束、冲突规则与依赖边的清单，按 SemVer 2.0.0 规则完成版本筛选与兼容性校验，再执行确定性依赖解析算法，产出无环、无冲突的依赖图；出现版本冲突时返回具体冲突链路。使用 SQLite 持久化，并保留解析历史与变更留痕。配套一个可操作、真实调用 Go API 的前端页面。

## 功能

- 包与版本录入、依赖边与冲突规则登记
- 语义化版本比较与约束表达式匹配（精确/比较/范围/脱字符/波浪号/并集/连字符）
- 确定性依赖解析（回溯 + 环检测 + 冲突检测）
- 可选依赖（optional）与并集约束（||）解析，不可满足的可选依赖自动跳过
- 冲突时返回具体冲突链路（结构化查询 API）
- 相同清单幂等返回同一 request_id 与方案（请求级并发锁）
- 解析历史多维过滤 / 分页 / 排序
- 后台解析超时与失败重试队列（持久化 retry 任务）
- 包版本统计与最近解析摘要、SQLite 连接池监控
- SQLite 持久化 + append-only change_logs 变更留痕（审计查询 API）
- 健康检查 `/healthz`

## 快速开始

```bash
# 构建与测试
go build ./...
go test -count=1 ./...

# 运行（默认监听 8080，SQLite 文件 data/app.db）
go run ./cmd/server

# 冒烟测试（真实启动服务、健康检查、端到端解析）
bash scripts/smoke_test.sh
```

服务启动后访问 http://localhost:8080 查看前端页面。

## API 概览

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | /healthz | 健康检查 |
| POST | /api/v1/resolutions | 创建解析（幂等） |
| GET | /api/v1/resolutions/{id} | 查询解析结果 |
| GET | /api/v1/resolutions | 解析历史分页 |
| POST | /api/v1/packages | 录入包 |
| GET | /api/v1/packages | 包列表 |
| POST | /api/v1/packages/{name}/versions | 录入版本与依赖 |
| GET | /api/v1/packages/{name}/versions | 版本列表 |
| POST | /api/v1/conflicts | 录入冲突规则 |
| GET | /api/v1/conflicts | 冲突规则列表 |
| GET | /api/v1/conflicts/{id} | 查询单条冲突链路 |
| GET | /api/v1/conflicts?package=&page= | 冲突链路结构化列表 |
| GET | /api/v1/stats | 包/版本统计 + 连接池监控 + 最近解析摘要 |
| GET | /api/v1/changelogs?entity_type=&entity_id=&page= | 变更留痕审计查询 |

统一错误响应：`{"error":{"code":"...","message":"...","details":...}}`。

## Docker

```bash
docker build -t pkgdep .
docker run --rm -p 8080:8080 pkgdep
```

Dockerfile 支持 linux/arm64 与 linux/amd64，EXPOSE 8080。

## 配置

| 环境变量 | 默认值 | 说明 |
|---------|--------|------|
| PORT | 8080 | 监听端口 |
| DB_PATH | data/app.db | SQLite 文件路径 |
| RESOLUTION_TIMEOUT | 30s | 解析超时上限 |
| RETRY_MAX_ATTEMPTS | 3 | 后台重试最大次数 |
| RETRY_BACKOFF | 2s | 重试基础间隔 |
| SQLITE_MAX_CONNS | 4 | SQLite 连接池大小 |
| WORKER_INTERVAL | 2s | 后台重试轮询间隔 |
