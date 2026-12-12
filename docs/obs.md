# 绑定本机 OBS Studio

在 OBS Studio 28 或更新版本中，打开「工具 → WebSocket 服务器设置」，启用服务并设置密码。在直播台的 OBS 接入设置中输入 OBS 显示的端口（默认 4455）与密码。WebSocket 端口负责控制，RTMP 端口（默认 1935）接收 OBS 的音视频。连接二维码中也包含 OBS WebSocket 密码，请仅在本机配对界面使用。[OBS 远程控制指南](https://obsproject.com/kb/remote-control-guide)

也可以在 OBS 的连接信息窗口保存或截取二维码，在直播台「直播工具 → OBS 联动」选择这张 PNG / JPEG 图片，或直接粘贴 `obsws://` 内容。图片上限 4 MiB、约 840 万像素，在本机内存中解码。识别成功后会填入端口和密码，点击「绑定 OBS」才发起连接。二维码显示局域网 IP 时会先核对该地址属于本机，控制连接始终使用 `127.0.0.1`。

1. 先读出编码检查结果。标准 v5 接口可以读取当前 Profile 的输出模式、直播视频编码器和音频编码器。对于高级输出，直播台在标准配置目录的 Profile 名称和编码器均匹配时，读取已保存的 `keyint_sec`。无法读出时会提示在 OBS 高级输出的直播设置中核实 2 秒关键帧。实际 H.264 / AAC-LC 格式在接入推流后验证。
2. 在直播台生成本机推流密钥。确认 OBS 已停止推流后，使用写入设置操作，将当前 OBS Profile 的直播服务切换为「自定义」，服务器设为直播台的本机 RTMP 地址。已有直播平台配置会被替换。需要保留独立直播配置时，可先在 OBS 的「配置文件」菜单复制当前 Profile。
3. 勾选推流联动并绑定后，直播台提前监听本机 RTMP 端口。OBS 停播后，当前输出结束，监听端口继续待命，可直接在 OBS 再次开始直播。解除绑定会释放由该绑定打开的空闲监听；已在收流或由主播手动开启的监听会继续运行。在直播台手动停止转推也会关闭该绑定的自动联动。需要恢复时重新勾选并绑定即可。[obs-websocket v5 协议及事件](https://github.com/obsproject/obs-websocket/blob/master/docs/generated/protocol.md)

## 离线配置向导

关闭 OBS 后，可预览当前用户的活动 Profile 并确认写入。Windows 使用 `%APPDATA%\obs-studio`，macOS 使用 `~/Library/Application Support/obs-studio`，Linux 使用 `$XDG_CONFIG_HOME/obs-studio`（默认 `~/.config/obs-studio`）。向导查找 `user.ini`（旧版使用 `global.ini`）及活动的 `basic/profiles` 子目录，预览和写入时都会检查 OBS 进程。运行中的 OBS、Flatpak 或使用自定义配置位置的安装可通过 WebSocket 绑定。[OBS 配置目录](https://obsproject.com/forum/threads/obs-settings-transfer-settings-sources-profile-to-another-pc.101138/)

向导会在同一 Profile 目录保存原 `service.json` 的逐字节备份，文件名为 `service.multistream-*.bak`，并原子替换直播服务设置。备份可能包含原平台推流密钥，应留在自己的 OBS 目录中。若要恢复，请退出 OBS，将对应备份复制为该目录下的 `service.json`。OBS 配置文件原本没有 `service.json` 时将新建文件。

## OBS 自定义浏览器停靠窗口

OBS 带浏览器组件的版本可通过「停靠窗口 → 自定义浏览器停靠窗口」打开直播台。名称可填「多平台直播台」。停靠窗口属于 OBS 自己的浏览器会话，需要单独完成本机控制台登录；请勿将私有控制台添加为场景里的浏览器源。

在已登录的直播台打开「直播工具 → OBS 联动」，复制本机控制台地址，填入 OBS 自定义停靠窗口 URL。再从同一处复制一次性配对链接，粘贴到 OBS 停靠窗口的登录表单。链接有效期为两分钟。直播台进程重启后，重新生成链接登录即可。也可用一次性链接作为停靠窗口首次打开的地址，登录后保存固定的本机控制台地址。

## Windows 实机回归

在安装有 OBS Studio 33 x64、带图形会话的 Windows 上，从项目根目录运行以下 PowerShell 命令。请将第一行换成实际程序路径，并保持 Windows 防火墙开启。

```powershell
$env:MULTISTREAM_TEST_OBS = 'C:\Program Files\obs-studio\bin\64bit\obs64.exe'
go test -count=1 -v -tags obscheck ./scripts/obscheck
```

测试将官方运行库复制到临时目录，建立独立的便携 Profile、私有桌面与唯一场景。它在推流前核对输入只有仓库里的纯色画面和正弦音，检查实际 H.264 / AAC-LC 接收、编码参数、推流启停事件、节目预览像素，以及 Chromium Dock 的已认证 SSE 数据。测试结束后关闭本次 OBS 与子进程并清理目录。

Windows 上已用 OBS Studio 33.0.3 在一次绑定中连续开停两场。OBS Dock 依次收到了包含实时码率和停播待命状态的 SSE，实测约 546 和 537 kb/s，节目预览通过 160 × 90 深蓝像素校验。测试覆盖重新绑定、解除绑定、已有手动待命、显式停止联动及应用退出的 10 秒上限。控制客户端、推流和控制台均通过 IPv4 回环。OBS 自带的 WebSocket 服务器使用其原生 IPv4 通配监听，测试为其生成临时端口和随机口令，沿用现有防火墙策略。

### 实测三路转推与同步

要同时测试三路接收、音画同步和单路掉线恢复，请安装包含 libx264 的 FFmpeg 开发工具。在上面设置 OBS 路径的 PowerShell 窗口运行以下命令。

```powershell
$env:MULTISTREAM_OBS_FFMPEG = (Get-Command ffmpeg.exe).Source
$env:MULTISTREAM_OBS_FANOUT = '1m'
go test -count=1 -v -tags obscheck -run '^TestInstalledStudio$' -timeout 4m ./scripts/obscheck
```

长时测试可将 `1m` 改为 `4h`，同时把超时改为 `4h15m`。测试生成每秒闪光一次并同步发声的短片，只使用临时场景。三个接收端都在本机，其中两个使用临时 TLS 证书，仅测试进程信任。带 `obscheck` 标签的专用拨号器在待命前将三个测试地址固定到本机随机端口，拒绝未登记的地址。正常发布版不含该功能。

测试会在约三分之一时断开一路，检查其他两路是否持续播放、重连是否从关键帧开始、音视频时间戳是否递增。接收端在开始、重连后、每半小时及末段取样，按原始时间戳解码，比较中央白块和提示音的出现时间。默认每段六秒，至少四对有效信号。使用便携包测试片时每段 16 秒，至少 14 对，覆盖循环交界，每对时间差上限 125 毫秒。这是本项目的本地回归标准，真实平台的转码延迟及播放效果仍需在原生播放器检查。


第二次启动 OBS 推流后，测试会等三路音画均稳定，再通过工作台的目标启停接口单独停用、恢复 Twitch 模拟目标。检查另外两路接收端连续收到音画，核对[联调报告](live-acceptance.md)里的单路恢复次数，区分自动重连和手动操作。

在本机可设置 `$env:MULTISTREAM_OBS_SYNC_CARD = '1'`，改用[便携包测试片](media/sync.mp4)。接收端将同一批样本无重编码转为 MP4，再调用[录屏检查](live-acceptance.md#检查播放器录屏的音画同步)。需要 Windows 媒体组件和 PATH 中的 FFmpeg。没有系统媒体组件时可将值改为 `'ffmpeg'`，只运行 FFmpeg 检查。完成后执行 `Remove-Item Env:MULTISTREAM_OBS_SYNC_CARD`。

测试同时取三路不同时段的接收片段，与原版测试片进行[四段比对](live-acceptance.md#并排比对三个播放器)。GitHub 的 Windows x64 常规检查和四小时长测都使用此片，每次分别核对 FLV 和 MP4，摘要会列出 MP4 录屏数量、匹配信号对数和最大偏差。

### 同时检查授权和聊天

在 Windows 上可单独运行 `go test -tags obscheck -count=1 -v -run '^TestLocalPlatformSessions$' ./scripts/obscheck`。这一项不需要安装 OBS。它使用真实回调处理器、签名、令牌交换、聊天适配器和撤销流程，平台接口都在本机模拟。不会打开登录网页或连接真实账号。

要让 OBS 同时推流，在上面短测或长测的 `go test` 前设置 `$env:MULTISTREAM_OBS_CHAT_FIXTURE = '1'`。测试会核对 Google 临时端口和 Twitch 登记端口能否隔离两个回调，拒绝重复字段、混合结果、错误和重放的授权，并核对 Google 临时端口已释放，使用取得的模拟密钥向本机推流。同时接收 YouTube gRPC、B 站开放平台与 Twitch EventSub 消息，让模拟令牌过期，分别核对复用刷新令牌与每次轮换两种情况。持续检查项目心跳和聊天翻页，退出时检查场次清理与连接释放。完成后执行 `Remove-Item Env:MULTISTREAM_OBS_CHAT_FIXTURE`。只测媒体时请不设置这一项，并检查授权聊天计时为零。 模拟 YouTube 会在首次续期后拒绝一次 gRPC 读取，校验再次续期仍使用原聊天游标。最终以两个模拟发放端的请求计数核对报告。

### 独立 Windows 长测

[Windows OBS relay soak](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/workflows/windows-obs-soak.yml) 在单独的 Windows x64 虚拟机上执行同一套三路测试。可以选择 `1m` 冒烟测试或 `4h` 长测。主分支只在改动该工作流文件时自动运行长测。无需账号，不会向真实直播间推流。

计时从三路全部收到画面和声音时开始。会使用随包测试片，分别核对收到的 FLV 和无重编码转换的 MP4。每五分钟输出音视频时间戳、最长收包停顿、队列重置和延迟。失败时按平台列出每段连接的起止、读端错误类型和音视频最大间隔。缺少任一路结果、测试跳过、额外重连及同步超出阈值都会判失败。

[四小时实测](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/48903613293/job/150400707502)使用 OBS Studio 33.0.3，单路在 1.243 秒内恢复，另两路全程未重连。共解码 140 对闪光和提示音，最大偏差 110.5 毫秒。[逐路数据和测试范围](acceptance.md#2026-12-12-真实-obs-连续转推四小时)

[加入聊天和授权后的四小时复测](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/48952005479/job/150561202480)中，三路写出 P95 均为 1 毫秒。单路模拟故障后 8.235 秒恢复，其余两路没有重试。141 对信号最大偏差 84 毫秒。两个模拟 OAuth 服务各续期五次，模拟 B 站项目确认结束一次。[组合测试记录](acceptance.md#真实-obs-与三个模拟平台同时工作)

## 与其他多路推流插件共存

OBS WebSocket 的 `SetStreamServiceSettings` 操作针对 OBS 当前主直播服务。`obs-multi-rtmp` 另外维护自己的推流目标与 `obs-multi-rtmp.json`。迁移某个目标时可在直播台设置中手动配置该平台，然后停止插件中的相同目标，避免两个发布者同时占用平台串流密钥。读取第三方配置可能涉及明文凭据，不应上传到问题单或公开日志。

目前沿用 OBS 内置 v5 接口和自定义 Dock。引入原生 Dock DLL 或调用第三方 `CallVendorRequest` 前，需要与具体插件版本核对已注册的方法、凭据格式、架构和 OBS ABI。上游标准接口中没有可用于导出全部插件目标的通用方法。[第三方插件源码](https://github.com/sorayuki/obs-multi-rtmp) · [目标配置实现](https://github.com/sorayuki/obs-multi-rtmp/blob/master/src/output-config.cpp)
