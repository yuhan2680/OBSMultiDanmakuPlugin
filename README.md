# OBS 多平台直播台

**用一个窗口看多站弹幕，让 OBS 的一路画面同时发到多个直播间。**

直播台是一个在电脑上运行的独立小程序。打开后用浏览器操作，也可以把聊天放进 OBS 停靠面板，或在 Windows 上用透明悬浮窗。只看弹幕时，打开程序就能用，不用先启动 OBS。

[下载预览版](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/releases) · [连接直播间](docs/quick-connect.md) · [设置 OBS](docs/obs.md) · [反馈问题](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/issues)

![直播工作台中并排显示 YouTube、哔哩哔哩和 Twitch 的聊天，上方显示 OBS 输入与推流状态](docs/images/console-light.png)

*截图使用模拟消息和码率。[深色模式](docs/images/console-dark.png) · [窄屏视图](docs/images/console-mobile.png)*

## 下载与打开

在 [Releases](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/releases) 展开 **Assets**，下载适合电脑的文件。

| 电脑 | 下载文件 |
| --- | --- |
| 大多数 Windows 电脑 | `multistream-windows-amd64.exe` |
| Windows on ARM | `multistream-windows-arm64.exe` |
| Mac | Apple 芯片选 `multistream-darwin-arm64`，Intel 选 `multistream-darwin-amd64` |
| Linux | 按架构选 `multistream-linux-amd64` 或 `multistream-linux-arm64` |

想同时拿到使用说明和浏览器扩展，可以选择名称以 `windows-x64.zip` 或 `windows-arm64.zip` 结尾的便携包（如有）。先解压，再双击里面的主程序。只用直播台时，下载上表中的单个文件即可。

Windows 双击运行，浏览器会自动打开控制台。macOS 和 Linux 请先为文件添加执行权限，再从终端运行。程序无需放入 OBS 的插件目录。预览包未签名，可用同一版本的 `SHA256SUMS` 核对下载文件。

> 本页介绍 `main` 分支。早期预览版 v0.0.1 缺少新版界面和扩展平台。想体验最新版，可登录 GitHub，在[构建记录](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/workflows/check.yml)打开最近成功的主分支构建。在页面底部的 **Artifacts** 里按系统选择 `windows-standalone`、`macos-standalone` 或 `linux-standalone`。Windows 也可选 `windows-portable` 下载含说明和扩展的便携包。过期后可[从源码构建](docs/build.md)。

## 我想看弹幕

1. 复制观众打开直播间时使用的网址，粘贴到 **直播工作台** 的输入框。
2. 核对识别出的平台和房间。需要换接入方式时，在链接下方选择协议，再点 **连接聊天**。首次使用时按提示授权。
3. 继续粘贴其他平台的链接。用搜索框查用户名或消息，点击左侧房间名可以回到对应聊天栏。

想连续添加几个直播间？勾选 **粘贴后自动连接**，再逐个粘贴链接。AcFun、Kick、斗鱼等 [9 个平台](docs/quick-connect.md#粘贴后自动连接)支持这个选项。已有房间不会被替换，刷新页面后自动连接选项会关闭。

**更多平台** 支持按名称或域名搜索。用 **可直连**、**官方接入**、**工具联动** 或 **授权取码** 筛选，再把示例中的房间号换成你的。[查看 23 个平台的接入条件](docs/platform-support.md)。

想在聊天里看到表情？在 **视图设置 → 表情包** 选择来源。哔哩哔哩、YouTube 网页直连、Kick、AcFun 和 CHZZK 先等一条带原生表情的消息，再点 **加载指定表情**。哔哩哔哩、AcFun、斗鱼和 SHOWROOM 收到带图礼物后，可用同一入口加载礼物图。也可加载 Twitch 频道、[7TV、BetterTTV、FFZ 等表情集](docs/chat-protocols.md#频道或指定集合)或导入自己的图片。Windows [私有悬浮窗](docs/overlay.md#在悬浮窗里看表情)也会显示这些表情，动图只显示第一帧。

每个平台可同时保留一个房间，换房会清除这个平台上一间房的本机消息。连接聊天不会开播。

| 平台 | 如何接收聊天 |
| --- | --- |
| YouTube Live | 登录自己的频道，或选择网页只读模式，支持直播视频和频道链接。[模式说明](docs/youtube-modes.md) |
| 哔哩哔哩 | 使用开放平台身份码或获准的 Web 只读连接，支持直播间短号和分享链接。[接入说明](docs/chat-protocols.md) |
| Twitch | 使用主播授权，或配置只读 IRC。[接入说明](docs/chat-protocols.md) |
| Kick | 直接粘贴频道链接，也可选用自己部署的[官方事件接收服务](docs/kick-partner.md)。主播可[授权取得推流码](docs/kick-ingest.md)。 |
| NicoNico 生放送 | 粘贴节目链接，也可以从 [N Air](docs/local-input.md) 接收评论。 |
| AcFun、SHOWROOM、斗鱼 | 直接粘贴公开直播间链接。斗鱼请用数字房间号。AcFun 官方 OBS 弹幕页也可用[扩展接收](extras/browser-chat/README.md)。[支持的链接和事件](docs/rooms.md) |
| TwitCasting | 可选浏览器扩展、官方接口或获书面许可的只读直连。主播可[授权收礼物并取推流码](docs/twitcasting.md)。 |
| CHZZK（치지직） | 公开房间可直接粘贴直播链接。主播可[授权接收聊天、赞助和订阅并取码](docs/chzzk.md)。 |
| CiMe（씨미） | 粘贴频道或直播链接。主播可[授权接收打赏、订阅并读取推流码](docs/cime.md)。服务器地址从 CiMe 工作室复制。 |
| SOOP（숲） | 粘贴频道或场次链接，接收聊天和气球。已有授权的主播可接入[官方聊天室](docs/soop.md)。 |
| Picarto | 贴上自己的公开频道链接，按提示[获取机器人令牌](docs/picarto.md)查看实时评论、Chips 和订阅。访客直连需要平台书面许可。 |
| [Altstream](docs/altstream.md) | 粘贴公开频道链接就能接收新评论和互动。免登录，长连接不稳定时可切换为轮询。 |
| [Rumble](docs/rumble.md) | 粘贴观看链接，主播可用自己的直播 API 网址接收评论和付费留言。只读直连需要平台书面许可。 |
| [Owncast](docs/owncast.md) | 使用自建站的只读聊天页。本机可接收官方签名回调，远程公开站点可按许可用匿名访客连接。 |
| [VK Video Live](docs/vklive.md) | 支持新旧频道链接。浏览器授权后只看公开聊天。主播可以另外申请读取推流码。 |
| 抖音 | 可用浏览器扩展。已有获批直播玩法的开发者还可接收[本场互动和匹配的指令](docs/interactive.md)。 |
| [快手](docs/interactive.md) | 默认用浏览器扩展，支持获批直播玩法。取得本场书面许可后可试用只读评论和礼物提示。 |
| [虎牙](docs/huya.md) | 默认用浏览器扩展。可选获批的主播小程序，取得平台书面许可后也可直连本场弹幕和礼物。 |
| TikTok | 浏览器扩展，或在同一台电脑用 [TikFinity 桌面版](docs/tikfinity.md)接收互动。 |
| [17LIVE](docs/17live.md) | 主播可联动官方 OBS 插件查看评论和礼物。可选浏览器扩展，获平台书面许可后也可只读直连。 |
| ShowLive.tw | 安装[可选浏览器扩展](extras/browser-chat/README.md)，在已获许可的公开页面选择评论区，接收新增文字。 |

如果你已有获准的直播应用，以上扩展平台也可以[在本机配对接收互动](docs/local-input.md)。

网页只读连接可能因站点改版、地区或登录限制而中断。请在平台许可范围内使用。浏览器扩展需要保留控制台和直播页，勿选择私聊或付费区域。

## 我想同时开播

1. 在 **推流目标** 启用要直播的平台。已有推流地址和密钥可以直接填写。使用其他平台时，选择 **添加推流目标**，最多添加 8 个公网 RTMP 或 RTMPS 地址。
2. 打开工作台的 **OBS 输入** 设置，生成本机密钥。在 OBS 的 **设置 → 直播 → 自定义** 填入本机服务器地址和本机密钥。默认地址是 `rtmp://127.0.0.1:1935/live`。也可以使用 [OBS 联动](docs/obs.md) 自动填写。
3. 编码选择 H.264 视频和 AAC-LC 音频。先在直播台点击 **启动转推**，再在 OBS 点击 **开始直播**。到各平台的创作后台核对画面、声音和直播可见范围。

**想让工作台自动取码？** 有自己的应用时，可通过浏览器授权 [YouTube 和 Twitch](docs/quick-connect.md)、[Kick](docs/kick-ingest.md)、[TwitCasting](docs/twitcasting.md)、[CHZZK](docs/chzzk.md)、[CiMe](docs/cime.md) 或 [VK Video Live](docs/vklive.md)。B 站一般从直播中心复制本场凭据，[获批合作应用](docs/bilibili-partner.md)还可扫码确认开播并取码。

程序直接转发 OBS 的编码数据。每增加一个目标，都会多用一份上传带宽。一路 6 Mbps 的直播同时发往三个平台，建议预留约 24 Mbps 的稳定上传带宽。开播前请核对各平台的联播规则。

**第一次试播？** 在 Windows 便携包中双击 `实播联调.cmd`，用临时方案试播。连接真实目标仍会按平台设置播出，请先核对可见范围。退出后可打开生成的 HTML 记录。

在 OBS 循环播放[测试片](docs/media/sync.mp4)并录下播放器画面和声音。单段录屏用 `音画检查.cmd`。要对比本机和三家平台，双击 `播放器比对.cmd`。已有两份 JSON 报告时，可用 `联调复核.cmd` 对照测量和人工观察。[试播与退出检查](docs/live-acceptance.md)

## 常见问题

- **关掉网页后还在推流吗？** 会。Windows 可以从托盘重新打开控制台。要结束所有连接，请点击 **退出应用**。
- **弹幕会出现在直播画面里吗？** 控制台供主播自己看。Windows 悬浮窗默认请求排除录屏，建议用无边框窗口模式并先在 OBS 预览。按 `Ctrl+Alt+F8` 切换编辑和鼠标穿透，按 `Ctrl+Alt+F9` 恢复置顶。[采集与全屏限制](docs/overlay.md)
- **显示已连接却没有聊天？** 先确认房间已开播且有新消息。浏览器扩展还需点击 **开启接收**，再到直播页选中评论区。若显示需要处理，请按房间下方的提示检查权限。
- **密钥和聊天存在哪里？** 密钥默认存在系统凭据库，也可选择仅本次使用。最近 5,000 条消息保存在内存中，手动导出后才会生成聊天文件。[数据与隐私](internal/localui/privacy.md)

## 参与项目

欢迎在 [Issues](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/issues) 提供系统版本、平台、复现步骤和脱敏诊断。请隐藏账号、Cookie、推流码、授权令牌和一次性链接。

[开发与构建](docs/build.md) · [测试记录](docs/acceptance.md) · [待办计划](TODO.md) · [GPLv3 许可证](LICENSE)
