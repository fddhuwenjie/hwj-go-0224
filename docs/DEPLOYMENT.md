# 部署与容器说明

服务仅依赖 Go 标准库，不需要外部数据库或配置文件。生产部署应在进程前增加持久化层，并按实际流量设置超时、访问日志和优雅停机。

## 配置

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `LISTEN_ADDR` | `:8080` | HTTP 监听地址 |
| `GOTOOLCHAIN` | `local` | 禁止自动下载其他 Go 工具链 |
| `GOPROXY` | `off` | 容器离线运行时禁止模块代理 |
| `GOSUMDB` | `off` | 容器离线运行时禁止校验服务 |

## 构建约束

`Dockerfile` 使用锁定的官方 `golang:1.26.5-bookworm` 多架构摘要，不固定 CPU 架构。构建时先复制 `go.mod` 和 `go.sum` 准备依赖层，再复制源码并在临时副本中执行 `go build ./...`。最终镜像保留完整源码、Go 工具链和可写 `/workspace`。

仓库没有 compose 文件、入口脚本或样例环境文件，部署和离线检查不会引用版本控制之外的环境文件。

## 运行

```bash
docker run --rm --network none -p 8080:8080 hwj-go-0224:amd64
```

默认命令为 `bash`，需要启动服务时显式执行：

```bash
docker run --rm -p 8080:8080 hwj-go-0224:amd64 go run ./cmd/server
```
