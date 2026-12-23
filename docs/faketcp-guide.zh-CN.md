# FakeTCP、Android CLI与TCP转发

> 310.30 使用线协议 v2。升级时请同时更新服务端和客户端。两个端点会分别协商
> 精确恢复反馈与固定下载速率。原生 310.30 可以使用标准反馈和本地固定上传。
> 设置固定下载速率需要支持该扩展的服务端并启用 Streams。

本分支的完整服务端/客户端配套教程维护在核心仓库：

[构建、部署、IPv6、SNI、多路径、端口变化、Android与TCP转发教程](https://github.com/astrivin/tsubasa/blob/main/docs/faketcp-guide.zh-CN.md)。

客户端手动构建入口为 **Actions → Build**，选择默认分支并填写 `commit`、`targets` 和 `gui`，也可运行：

```sh
gh workflow run build.yml -R astrivin/yamabiko \
  --ref main \
  -f targets=android-arm64,linux-amd64 -f gui=false
```

`commit` 接受完整提交号、tag 或分支，留空使用本次所选工作流分支的提交。
`targets` 接受逗号或空白分隔的多个目标，`all` 构建全部目标；
`gui=true` 要求列表中包含 `windows-amd64`。准备任务把源码固定到完整 SHA，
所有目标构建同一份源码。Build 只手动执行，不再因推送自动构建。

CLI artifact 仅含可执行文件，例如 `yamabiko-android-arm64`、
`yamabiko-linux-amd64`、`yamabiko-windows-amd64.exe`。ZIP 解开后 Linux/Android
需 `chmod +x`。GUI 另有最小运行包，保留必需 EXE、DLL 和 `data`，无附加文档或配置。
Android 产物是原生 arm64 命令行程序，不是 APK。

`go.mod` 保留上游模块路径，通过 `replace` 固定到 `astrivin/tsubasa` 的提交，
所以独立构建本仓库也使用本分支配套的核心。无须手工编辑源码导入路径。
当前固定版本为 `v0.0.0-20261221102657-a80dea207273`，对应
[核心提交 a80dea2](https://github.com/astrivin/tsubasa/commit/a80dea20727379ecf507c66345d4bc919a3d5d31)，
包含本轮上游同步、Android 蜂窝校验和兼容、握手 ACK 检查和 Reset 后重连修复。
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

Android 蜂窝修复无需额外配置。升级可执行文件后，可使用原配置测试蜂窝冷启动和
Wi-Fi/蜂窝双向切换；详见核心仓库的
[本轮方案及验证记录](https://github.com/astrivin/tsubasa/blob/main/docs/cellular-faketcp-validation.md)。

## 本轮验证

配套核心的全套 Go 测试和 `go vet` 通过；`internal/stream`、`relay` 本轮分别
耗时 238.149 秒、347.806 秒。FakeTCP 整包 race 测试通过，新增校验和/ACK 与
同端点重连回归分别重复十次通过。客户端在 `GOWORK=off` 下下载上述固定 fork，
全套测试与 `go vet` 通过；关键 FakeTCP 源文件与核心已测试提交逐字一致。

核心覆盖七个平台的交叉编译，客户端覆盖这七个平台及 Android arm64，均通过。
两端全部六份工作流通过 actionlint 1.7.12；多目标解析、无效目标拒绝、GUI
目标选择及实际 CLI 构建输出已验证。GUI 收集测试仅验证必要运行文件集合，
没有执行 Flutter 编译或 Windows GUI 运行。

本轮没有访问 Android 的 `debug.log` 或进行蜂窝真机测试，也没有实际触发
GitHub 托管构建；浏览器当前未登录。源码回归、交叉编译与工作流脚本验证不等同于
Android 网络切换或 GitHub runner 上的实测。原有配置无需修改即可在设备上复测。
