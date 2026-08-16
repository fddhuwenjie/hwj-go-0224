# 评测容器入口

`benzhi.Dockerfile` 与项目 `Dockerfile` 逐字一致，`build_benzhi_docker.sh` 仅改用该文件构建评测镜像。镜像保留 `/workspace` 下的完整源码、Go 工具链和默认 `bash`，不会在镜像构建阶段执行测试。

```bash
BUILDER=desktop-linux ./build_benzhi_docker.sh hwj-go-0224-benzhi:amd64 linux/amd64
docker run --rm --platform linux/amd64 --network none hwj-go-0224-benzhi:amd64 bash
```

评测运行应保持 `GOTOOLCHAIN=local`、`GOPROXY=off` 和 `GOSUMDB=off`。环境策略已通过全局评测入口 canary，本项目只静态核对两份 Dockerfile 完全一致并确认构建脚本未固定架构或本机 builder 名。
