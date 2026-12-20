# FakeTCP、Android CLI与TCP转发

本分支的完整服务端/客户端配套教程维护在核心仓库：

[构建、部署、IPv6、SNI、多路径、端口变化、Android与TCP转发教程](https://github.com/astrivin/tsubasa/blob/feat/faketcp-android-forward/docs/faketcp-guide.zh-CN.md)。

客户端手动构建入口为 **Actions → Build**，也可以在工作流首次注册后运行：

```sh
gh workflow run build.yml -R astrivin/yamabiko \
  --ref feat/faketcp-android-forward -f platform=android-arm64 -f gui=false
```

`platform=all` 构建所有CLI目标；`gui=true` 仅适用于 `windows-amd64` 或 `all`。
Android产物是原生arm64命令行程序，不是APK。

`go.mod` 保留上游模块路径，通过 `replace` 固定到 `astrivin/tsubasa` 的提交，
所以独立构建本仓库也使用本分支配套的核心。无须手工编辑源码导入路径。
当前固定版本为 `v0.0.0-20261220083550-6905dd8b945f`，对应
[核心提交6905dd8](https://github.com/astrivin/tsubasa/commit/6905dd8b945fe416b88f8ff9a00fc45d93551125)。
今后同步核心改动时，需同时更新该replace版本并执行 `go mod tidy`；只更新上游
`require` 版本不会绕过这个固定依赖。

本地命令行构建：

```sh
go build -trimpath -o yamabiko ./cmd/yamabiko
CGO_ENABLED=0 GOOS=android GOARCH=arm64 \
  go build -trimpath -o yamabiko-android-arm64 ./cmd/yamabiko
WITH_GUI=0 bash deploy/build-release.sh local android/arm64
```

端口转发位于TOML顶层，如
`tcp-forward = ["127.0.0.1:18080=127.0.0.1:8080"]`。
服务端需开启 `streams = true`，并设置 `stream-allow = "127.0.0.1:8080"`。
纯转发省略 `tun-addr`；可同时配置 `socks-listen`。FakeTCP仍需要raw socket和
防火墙权限，Android推荐root shell中使用SOCKS或纯转发模式。
