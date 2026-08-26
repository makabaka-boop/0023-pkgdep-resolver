本项目是一个 Go 编写的后端服务，为研发团队与 CI 系统提供软件包依赖解析与语义化版本兼容校验能力。它接收包含包名、版本约束、冲突规则与依赖边的依赖清单，按 SemVer 2.0.0 规则完成版本筛选与兼容性校验，再执行确定性依赖解析算法，产出无环、无冲突的依赖图，发生冲突时返回具体冲突链路，并使用 SQLite 持久化解析历史与变更留痕，同时配套一个真实调用 Go API 的前端页面。

# 构建

```bash
go build ./...
```

# 运行

```bash
# 默认监听 8080，SQLite 文件写入 data/app.db
go run ./cmd/server
```

服务启动后访问 http://localhost:8080 查看前端页面。

# 测试

```bash
# 运行全部单元测试
go test ./...

# 运行冒烟测试（真实启动服务、健康检查、端到端解析）
bash scripts/smoke_test.sh
```

# 构建 Docker 镜像（评测环境）

```bash
chmod +x build_benzhi_docker.sh

# 默认构架 linux/amd64
./build_benzhi_docker.sh pkgdep

# 指定架构 linux/arm64 或 linux/amd64
./build_benzhi_docker.sh pkgdep linux/arm64
./build_benzhi_docker.sh pkgdep linux/amd64

# 启动容器，进入 bash 后可在容器内继续 go build / go test
docker run -it pkgdep:latest
```

# 常用环境变量

| 环境变量 | 默认值 | 说明 |
|---------|--------|------|
| PORT | 8080 | 监听端口 |
| DB_PATH | data/app.db | SQLite 文件路径 |
| RESOLUTION_TIMEOUT | 30s | 解析超时上限 |
| RETRY_MAX_ATTEMPTS | 3 | 后台重试最大次数 |
| RETRY_BACKOFF | 2s | 重试基础间隔 |
| SQLITE_MAX_CONNS | 4 | SQLite 连接池大小 |
| WORKER_INTERVAL | 2s | 后台重试轮询间隔 |
