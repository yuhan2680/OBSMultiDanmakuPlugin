# OBS 多平台直播台

将 OBS 的一路 H.264 / AAC-LC 转发到 YouTube Live、哔哩哔哩直播、Twitch 和自定义 RTMP(S) 目标。主播可以在浏览器、OBS Dock 或 Windows 桌面悬浮窗查看聊天。Windows、macOS 和 Linux 有各自的单文件构建，OBS 通过自定义直播服务接入。

**当前为可测试的预览版。** 本机协议对端、浏览器与编码器的验证结果，以及仍需主播账号完成的实播项目，见[验收记录](docs/acceptance.md)。

## 下载与接入 OBS

仓库有已发布版本时可直接下载成品。需要本轮源码对应的版本时，使用下方构建命令。

1. 前往 [GitHub Releases](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/releases/latest) 下载对应平台的可执行文件（Windows x64 请下载 `multistream-windows-amd64.exe`）。发布文件为未签名程序，可用 PowerShell 命令 `Get-FileHash .\multistream-windows-amd64.exe -Algorithm SHA256`（Linux / macOS 可使用 `sha256sum` 或 `shasum -a 256`）与同版本 Release 页面提供的 `SHA256SUMS` 或对应 `.release.json` 描述子核对。
2. 双击程序，在自动打开的「多平台直播台」选择 **OBS 接入设置**。生成本机推流密钥并复制。如果默认端口 1935 已占用，可先在这里修改并保存。
3. 在 OBS 的「设置 → 直播」选择「自定义」。将控制台显示的服务器地址（默认 `rtmp://127.0.0.1:1935/live`）和刚生成的密钥分别填入对应字段。编码选择一条 H.264 视频轨和一条 AAC-LC 音轨，建议从 CBR、2 秒关键帧间隔开始。
4. 为 YouTube 或 Twitch 授权自己的主播账号，可从平台读取并保存推流信息。哔哩哔哩请在直播中心取得本场地址与推流码。勾选需要启用的目标，点击 **启动转推**，再在 OBS 点击 **开始直播**。各平台显示「正在推流」后，请在创作中心核对预览。[快速接入与授权](docs/quick-connect.md)
5. 在「聊天与弹幕」里粘贴观看链接，点击 **连接聊天**，按提示完成相应平台的首次配置。以后可在对应聊天栏单独连接或断开。[平台接入指南](docs/platforms.md)

已有 OBS WebSocket v5 的用户可打开 **直播工具 → OBS 联动**，绑定本机 OBS，检查编码，一键写入推流地址和密钥。使用联动前先生成一次本机密钥。Dock 首次打开时粘贴一次性配对链接。[OBS 接入与备份](docs/obs.md)

三路转推会实际占用三份上行带宽。例如 OBS 输入为 6 Mbps 时，三个目标合计约需 18 Mbps，再预留约 30% 的余量，建议有约 24 Mbps 的稳定上行。

## 运行与凭据

- 关闭网页后，程序继续工作。Windows 可从托盘或再次双击程序打开控制台，`-minimized` 可最小化启动。在控制台点击「退出应用」或从托盘退出，会关闭连接并释放端口。[桌面操作](docs/desktop.md)
- 默认控制台为 `127.0.0.1:17863`，RTMP 输入也只绑定本机。首次使用时手动开启转推。需要无人值守待命或聊天联动时，可在「直播工具 → 自动化与诊断」分别开启。默认浏览器启动失败时，可使用终端显示的两分钟一次性链接。
- 默认方案保存在 Windows 的 `%APPDATA%\OBSMultiDanmakuPlugin\settings.json`。macOS 使用系统应用支持目录，Linux 使用 XDG 配置目录。各方案独立引用当前用户的 Windows 凭据管理器、macOS 钥匙串或 Linux Secret Service。系统凭据库暂不可用时，可勾选「仅用于本次运行」。
- 原凭据不会回填到网页。空白的凭据字段会保留已存值。本机推流密钥只在生成后可复制，替换后需同步更新 OBS。平台设置提供清除凭据、撤销 OAuth 授权的操作。
- 最近 5,000 条事件保存在内存中。支持平台分栏、哔哩哔哩与 Twitch 私有合栏、关键词过滤、付费事件提醒、飞屏和系统本地 TTS。符合内容许可协议条件的 YouTube 内容所有者可在本机确认并核对频道后，开启一小时的私有合组。Windows 悬浮窗默认请求排除录屏，Ctrl+Alt+F8 切换穿透与编辑。开播前请在实际使用的采集源上核对预览。[悬浮窗与采集边界](docs/overlay.md)
- 「直播工具 → 直播方案」可建立、切换和迁移方案，导出文件仅包含公开设置。聊天记录需要在「聊天操作」中选定平台并确认后才会下载。单独的「脱敏诊断」只含运行环境、状态和计数。
- 设置损坏时，程序会停止启动并保留原文件。运行 `.\multistream.exe -recover-settings` 会先备份原配置，再创建默认配置。使用 `.\multistream.exe -no-browser` 可在命令窗口获取一次性入口。

使用 `.\multistream.exe -ui-port 17864` 可与默认实例并行测试。该实例的设置存于 `instances/17864`，授权回调使用实际控制台端口。两个实例同时待命时应选择不同的 RTMP 输入端口。测试账号和可见范围的验收方法见[实播验收](docs/live-acceptance.md)。

## 平台与输出

| 平台或目标 | 可用功能 |
| --- | --- |
| YouTube | 授权频道的直播场次选择、gRPC 聊天、官方 REST 降级、付费和会员事件、手动发送及已绑定的推流信息。[YouTube 模式](docs/youtube-modes.md) |
| Twitch | EventSub、只读 IRC、开播检测、单频道回复、授权读取推流密钥。[Twitch 聊天协议](docs/chat-protocols.md) |
| 哔哩哔哩 | 获批开放平台互动场次与获准房间的只读 Web 连接，支持直播间核对、礼物、醒目留言与撤回。[哔哩哔哩聊天协议](docs/chat-protocols.md) |
| 自定义 RTMP(S) | 最多八个额外公网目标，可粘贴完整签名 URL，手动测试握手，查看码率、队列、重连和写出延迟。[媒体监控](docs/media-targets.md) |

## 从源码构建

需要 Go（`go.mod` 要求 Go 1.26.0 及以上，默认开发工具链 `go1.27.4`）。备选本地脚本和生成组件清单使用同一份 Go 版本配置（[release-versions.json](scripts/release-versions.json)）。仓库已包含编译好的前端、protobuf 绑定、第三方声明与组件清单。

### 首选方式：使用 `hoshi-build`

推荐通过 [hoshi-build](https://github.com/Hoshivel/hoshi-build) 依据仓库根目录的 [.hoshi-build.yaml](.hoshi-build.yaml) 统一执行依赖准备、检查测试与多平台构建。安装时直接从 [Hoshivel/hoshi-build Releases（latest）](https://github.com/Hoshivel/hoshi-build/releases/latest) 下载对应平台的预编译二进制即可（无需 `go install`）：

- **Windows x64（PowerShell）**：下载 `hoshi-windows-amd64.exe`（可置于 PATH 目录，或执行 `hoshi env path add`）
  ```powershell
  $bin = Join-Path $env:LOCALAPPDATA 'Programs\hoshi\bin'
  New-Item -ItemType Directory -Force $bin | Out-Null
  Invoke-WebRequest -UseBasicParsing 'https://github.com/Hoshivel/hoshi-build/releases/latest/download/hoshi-windows-amd64.exe' -OutFile (Join-Path $bin 'hoshi.exe')
  & (Join-Path $bin 'hoshi.exe') env path add
  ```
- **Linux / macOS**：下载对应架构文件（`hoshi-linux-amd64` / `hoshi-linux-arm64` / `hoshi-darwin-arm64` / `hoshi-darwin-amd64`）并赋予执行权限
  ```sh
  curl -fsSL https://github.com/Hoshivel/hoshi-build/releases/latest/download/hoshi-linux-amd64 -o /usr/local/bin/hoshi
  chmod +x /usr/local/bin/hoshi
  ```

安装后在仓库根目录执行：

```powershell
hoshi setup   # 下载依赖（go mod download）
hoshi test    # 统一执行配置检查、gofmt、go vet、go build 与 go test（支持时含 -race）
hoshi build   # 构建当前平台单文件产物至 dist/

# 一次性跨平台构建全部发布目标（输出至 dist/，并附带各目标的 .release.json 描述子）
hoshi build -clean -target linux/amd64,linux/arm64,darwin/amd64,darwin/arm64,windows/amd64,windows/arm64
```

`hoshi test` 已覆盖格式检查（`gofmt`）、静态检查（`go vet`）、编译校验与测试，无需重复逐条执行。`hoshi build` 固定启用 `CGO_ENABLED=0`、`-mod=readonly`、`-buildvcs=true`、`-trimpath` 与 `-ldflags "-s -w"`，自动验证 Linux 产物的静态链接状态（无 `PT_INTERP`），并按发布工具链策略生成 `.release.json` 完整性与来源描述子。GitHub Releases 发布流水线（[.github/workflows/release.yml](.github/workflows/release.yml)）同样直接下载 `hoshi-build` 最新平台二进制执行上述流程并上传各平台产物。

### 备选方式：直接使用 Go 与构建脚本

未安装 `hoshi-build` 时，仍可在 Windows 上直接使用 Go 与 PowerShell 脚本构建本机单文件：

```powershell
go mod verify
go test ./...
.\scripts\build.ps1
Get-FileHash .\dist\multistream.exe -Algorithm SHA256
```

备选构建脚本使用 `CGO_ENABLED=0`、`-trimpath` 和 `-buildvcs=false`，输出 `dist/multistream.exe` 与 `dist/SHA256SUMS`。FFmpeg、Python、Node.js 和 Go 仅用于相应的开发或验收步骤。

- 修改前端后，使用 TypeScript 5.9.3 执行 `npx --yes --package=typescript@5.9.3 tsc -p internal/localui/assets`，同时提交 TypeScript 源文件和生成的 JavaScript。
- 更新模块后，运行 `go mod tidy` 和 `python scripts/notices.py`，重新生成嵌入控制台的[第三方声明](internal/localui/notices.txt)和 [CycloneDX 组件清单](internal/localui/sbom.json)。在控制台也可打开「许可证」。
- 更改 YouTube 协议时，请查阅 [protobuf 生成说明](proto/youtube/README.md)。本机对端测试、竞态检测、打包验证与压力测试命令见[验收记录](docs/acceptance.md)。

项目沿用仓库的 [GPLv3 许可证](LICENSE)。后续演进与待办事项见[待办计划](TODO.md)，当前验收进度见[验收记录](docs/acceptance.md)。
