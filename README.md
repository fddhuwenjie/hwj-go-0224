# 保险理赔流转服务

这是一个使用 Go 标准库实现的内存型保险理赔 HTTP JSON 服务。它覆盖保单摘要登记、报案、材料版本、查勘、金额核定、审批和结案，并在每一步保存操作者角色和审计事件。服务适合作为业务规则演示或后续持久化实现的参考。

## 业务规则

- 保单登记仅允许 `policy_clerk`，报案仅允许 `claimant`。
- 材料由报案人或查勘员补交，同一 `material_id` 的版本号严格递增。
- 查勘与金额核定仅允许 `adjuster`，核定金额不能超过保额。
- 批准或拒绝仅允许 `approver`，拒绝时必须给出原因。
- 已批准或已拒绝的理赔可以结案；结案后任何写操作都会被拒绝。
- 报案使用操作者范围内的 `request_key` 保证幂等，重复键与不同内容组合会返回冲突。
- 查询列表按理赔编号稳定排序，支持状态过滤和游标分页。

所有金额字段均使用分为单位的整数。项目当前使用进程内存保存数据，重启后数据不会保留。

## 本地运行

```bash
GOTOOLCHAIN=local go test ./...
GOTOOLCHAIN=local go test -race ./...
GOTOOLCHAIN=local go vet ./...
GOTOOLCHAIN=local go run ./cmd/server
```

默认监听 `:8080`，可以通过 `LISTEN_ADDR` 修改。接口详情见 `docs/API.md`。

## 容器构建

仓库锁定 Go `go1.26.5` 多架构基础镜像摘要，`go.mod` 的语言版本为 `go 1.21`，容器内设置 `GOTOOLCHAIN=local`。构建脚本使用 `${BUILDER:-default}`，流水线可通过环境变量选择已经预热基础镜像和 Go 缓存的 buildx builder。

```bash
BUILDER=desktop-linux ./build_docker.sh hwj-go-0224:amd64 linux/amd64
BUILDER=desktop-linux ./build_docker.sh hwj-go-0224:arm64 linux/arm64
```

构建固定使用 `--network none`。若本地 builder 未缓存基础镜像或依赖，构建会直接失败，不会联网补取。

## 无网络验收

分别对两个架构执行以下检查，镜像标签替换为上一步的实际标签：

```bash
docker run --rm --platform linux/amd64 --network none hwj-go-0224:amd64 bash -c 'go version && go env GOOS GOARCH GOTOOLCHAIN GOPROXY GOSUMDB && go test ./... -count=1 && go build ./...'
docker run --rm --platform linux/arm64 --network none hwj-go-0224:arm64 bash -c 'go version && go env GOOS GOARCH GOTOOLCHAIN GOPROXY GOSUMDB && go test ./... -count=1 && go build ./...'
```

预期分别显示 `go version go1.26.5 linux/amd64` 和 `go version go1.26.5 linux/arm64`，`GOTOOLCHAIN` 为 `local`，运行过程不出现依赖下载。

## 文档

- `docs/API.md`：HTTP 接口、角色头和错误响应。
- `docs/DEPLOYMENT.md`：部署参数、容器构建和离线检查。
- `BENZHI_README.md`：评测入口说明。
