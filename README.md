# OBS 多平台直播台

将 OBS 的一路 H.264 / AAC-LC 推流转发到 YouTube Live、哔哩哔哩直播和 Twitch，在本机浏览器中分栏查看自己频道的聊天与弹幕。程序运行在 Windows x64，双击即可使用。OBS 通过「自定义」直播服务连接，无需安装 OBS DLL。

**当前为可测试的预览版。** 本机协议对端、浏览器与编码器的验证结果，以及仍需主播账号完成的实播项目，见[验收记录](docs/acceptance.md)。

## 下载与接入 OBS

1. 前往 [GitHub Releases](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/releases/latest) 下载对应平台的可执行文件（Windows x64 请下载 `multistream-windows-amd64.exe`）。发布文件为未签名程序，可用 PowerShell 命令 `Get-FileHash .\multistream-windows-amd64.exe -Algorithm SHA256`（Linux / macOS 可使用 `sha256sum` 或 `shasum -a 256`）与同版本 Release 页面提供的 `SHA256SUMS` 或对应 `.release.json` 描述子核对。
2. 双击程序，在自动打开的「多平台直播台」选择 **OBS 接入设置**。生成本机推流密钥并复制。如果默认端口 1935 已占用，可先在这里修改并保存。
3. 在 OBS 的「设置 → 直播」选择「自定义」。将控制台显示的服务器地址（默认 `rtmp://127.0.0.1:1935/live`）和刚生成的密钥分别填入对应字段。编码选择一条 H.264 视频轨和一条 AAC-LC 音轨，建议从 CBR、2 秒关键帧间隔开始。
4. 在各平台创作中心准备直播，打开直播台里对应的「设置」，输入平台推流地址与密钥并勾选启用。点击 **启动转推**，然后在 OBS 点击 **开始直播**。直播台显示「正在推流」后，请在各平台预览并按需手动开播。
5. 在各平台设置中配置自己的频道和聊天授权，然后在对应聊天栏点击连接。每个平台可单独启停推流和聊天。各平台需要填写的字段见[平台接入指南](docs/platforms.md)。

三路转推会实际占用三份上行带宽。例如 OBS 输入为 6 Mbps 时，三个目标合计约需 18 Mbps，再预留约 30% 的余量，建议有约 24 Mbps 的稳定上行。

## 运行与凭据

- 关闭浏览器标签页后，程序继续转推。可在程序窗口按回车重新打开控制台。使用页面右上角「退出应用」或在程序窗口按 Ctrl+C 结束会话。
- 本机控制台使用 `127.0.0.1:17863`，推流监听也只绑定 IPv4 回环地址。程序每次启动时均需手动开启转推。默认浏览器无法启动时，程序窗口会显示两分钟内有效的一次性链接。
- 设置保存在 `%APPDATA%\OBSMultiDanmakuPlugin\settings.json`。完整平台推流地址、推流密钥、身份码和授权令牌默认存入当前用户的 Windows 凭据管理器。凭据库不可写或单条令牌过长时，可勾选「仅用于本次运行」后重试。
- 原凭据不会回填到网页。空白的凭据字段会保留已存值。本机推流密钥只在生成后可复制，替换后需同步更新 OBS。平台设置提供清除凭据、撤销 OAuth 授权的操作。
- 聊天只在本次进程内保存，三栏合计最多 5,000 条，支持筛选、暂停滚动与清空。此控制台供主播私用。请勿把它添加为 OBS 浏览器源或将聊天窗口采集进直播画面。
- 设置损坏时，程序会停止启动并保留原文件。运行 `.\multistream.exe -recover-settings` 会先备份原配置，再创建默认配置。使用 `.\multistream.exe -no-browser` 可在命令窗口获取一次性入口。

## 从源码构建

需要 Go（`go.mod` 要求 Go 1.26.11 及以上，默认工具链 `go1.27.4`）。仓库已包含编译好的前端、protobuf 绑定、第三方声明与组件清单。

### 首选方式：使用 `hoshi-build`

推荐通过 [hoshi-build](https://github.com/Hoshivel/hoshi-build) 依据仓库根目录的 [.hoshi-build.yaml](.hoshi-build.yaml) 统一执行配置检查、测试、本地运行与多平台构建：

```powershell
# 安装 hoshi-build（也可从 Hoshivel/hoshi-build Releases 获取预编译二进制）
go install github.com/hoshivel/hoshi-build/cmd/hoshi@latest

hoshi check
hoshi test
hoshi build

# 一次性跨平台构建全部发布目标（输出至 dist/，并附带各目标的 .release.json 描述子）
hoshi build -clean -target linux/amd64,linux/arm64,darwin/amd64,darwin/arm64,windows/amd64,windows/arm64
```

`hoshi build` 固定启用 `CGO_ENABLED=0`、`-mod=readonly`、`-buildvcs=true`、`-trimpath` 与 `-ldflags "-s -w"`，自动验证 Linux 产物的静态链接状态（无 `PT_INTERP`），并按发布工具链策略生成 `.release.json` 完整性与来源描述子。GitHub Releases 发布流水线（[.github/workflows/release.yml](.github/workflows/release.yml)）同样基于 `hoshi-build` 自动编译并上传各平台二进制。

### 备选方式：直接使用 Go 与构建脚本

未安装 `hoshi-build` 时，仍可在 Windows 上直接使用 Go 与 PowerShell 脚本构建本机单文件：

```powershell
go mod verify
go test ./...
.\scripts\build.ps1
Get-FileHash .\dist\multistream.exe -Algorithm SHA256
```

备选构建脚本使用 `CGO_ENABLED=0`、`-trimpath` 和 `-buildvcs=false`，输出 `dist/multistream.exe` 与 `dist/SHA256SUMS`。FFmpeg、Python、Node.js 和 Go 仅用于相应的开发或验收步骤。

- 修改前端后，使用 TypeScript 5.9.3 执行 `npx --yes --package=typescript@5.9.3 tsc -p internal/localui/assets`，同时提交 `app.ts` 和生成的 `app.js`。
- 更新模块后，运行 `go mod tidy` 和 `python scripts/notices.py`，重新生成嵌入控制台的[第三方声明](internal/localui/notices.txt)和 [CycloneDX 组件清单](internal/localui/sbom.json)。在控制台也可打开「许可证」。
- 更改 YouTube 协议时，请查阅 [protobuf 生成说明](proto/youtube/README.md)。本机对端测试、竞态检测、打包验证与压力测试命令见[验收记录](docs/acceptance.md)。

项目沿用仓库的 [GPLv3 许可证](LICENSE)。后续演进与待办事项见[待办计划](TODO.md)，当前验收进度见[验收记录](docs/acceptance.md)。
