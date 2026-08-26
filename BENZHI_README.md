# BENZHI_README

这是一个使用 Go 1.22 实现的创新药临床试验后端服务，用于协调试验方案、研究中心、受试者知情同意、样本冷链流转、质量复核与队列放行。

## 环境要求

- Go 1.22，模块路径为 `github.com/vance1852/novatrial-control-plane`
- Docker 及支持 `linux/amd64`、`linux/arm64` 的构建环境
- 项目使用内嵌的 SQLite 驱动，无需单独安装数据库服务

## 标准构建、运行和测试命令

在仓库根目录执行：

```bash
# 下载依赖并编译
GOTOOLCHAIN=local go mod download
GOTOOLCHAIN=local go build ./...

# 启动 HTTP 服务，默认监听 :8080
GOTOOLCHAIN=local go run ./cmd/server

# 执行测试、竞态检查和静态检查
GOTOOLCHAIN=local go test ./... -count=1
GOTOOLCHAIN=local go test -race ./... -count=1
GOTOOLCHAIN=local go vet ./...
```

运行时配置项见 `.env.example`。默认数据库文件为 `./data/novatrial.db`，可通过 `NOVATRIAL_DATABASE_PATH` 修改；服务启动后可访问 `/healthz` 和 `/readyz` 检查存活与就绪状态。

## Docker 构建和进入容器

`benzhi.Dockerfile` 使用 Go 1.22 Bookworm 工具链，在 `/app` 下载当前 `go.mod`、`go.sum` 声明的依赖，复制项目并执行 `go build ./...`。镜像默认进入 Bash，便于在与评测一致的环境中运行构建、测试或服务命令。

```bash
chmod +x build_benzhi_docker.sh
./build_benzhi_docker.sh novatrial-benzhi-amd64 linux/amd64
./build_benzhi_docker.sh novatrial-benzhi-arm64 linux/arm64
docker run -it novatrial-benzhi-amd64:latest
docker run -it --platform linux/arm64 novatrial-benzhi-arm64:latest
```
