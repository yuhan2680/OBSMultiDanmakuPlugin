# 用直播间链接连接聊天和设置推流

直播台里有两个不同的入口。「粘贴直播间链接」接收观众在浏览器打开的直播间网址，用于选择平台和聊天房间。「平台推流地址」接收主播后台发放的 RTMP 或 RTMPS 地址。请把推流码只填在对应平台的推流设置中。

## 从观看链接连接聊天

AcFun、NicoNico、SHOWROOM、Kick、CHZZK、CiMe、SOOP、Altstream 和斗鱼支持链接直连。ShowLive.tw、抖音、TikTok 等可按权限使用浏览器扩展。[虎牙](huya.md)、[快手](interactive.md)、[TwitCasting](twitcasting.md)、[17LIVE](17live.md) 和 [Rumble](rumble.md) 的访客只读直连需在每次连接前确认本场已获书面许可。主播另可联动 17LIVE 官方 OBS 插件，或在 Rumble 房间内填写直播 API 网址。[查看所有平台的要求](platform-support.md)。

如果你从 AcFun 主播工具复制了 OBS 弹幕页地址，粘贴后点 **开启接收**，按[浏览器扩展说明](../extras/browser-chat/README.md)选取该页公开评论区。使用普通直播间链接可以只读直连。

1. 在直播台「聊天与弹幕」下，将观看链接粘贴到 **粘贴直播间链接**。每次粘贴一个网址，前后可以带分享文案。显示 **已识别** 后核对房间和接入协议，点击 **连接聊天**。
2. 如果平台设置弹出，按提示补充信息，点击 **保存并连接聊天**。YouTube 和 Twitch 需要新授权时，直播台会打开系统浏览器。返回直播台，可在原输入框下查看该房间的连接结果。

### 粘贴后自动连接

要连续添加多个平台，先勾选输入框下面的 **粘贴后自动连接**。将第一条观看链接粘贴到空白输入框，等它显示连接状态。网址会自动选中，可直接粘贴下一条。每次只粘贴一个房间。

![自动连接开关在网址输入框下方，图中用 AcFun 示例房间演示](images/paste-guest.png)

支持 **AcFun、NicoNico、SHOWROOM、Kick、斗鱼、SOOP、CHZZK、CiMe 和 Altstream** 的公开访客聊天。请先核对平台许可。自动连接沿用默认只读方式，不会打开登录页、取推流码或启用转推。

- 这个平台已有房间时，自动连接会停在预览。更换房间、使用主播授权或接入扩展时，先核对房间和协议，再点 **连接聊天**。AcFun 的 OBS 弹幕页和 ShowLive.tw 需手动操作。
- 输入示例、键盘打字或只替换部分文字都只会预览。识别期间离开输入框、切换标签页或窗口，会取消这一次自动连接。返回后可以点 **连接聊天**。
- 分享文案可以带中文或日文引号。若提示有多个网址，请单独复制要连接的那条观看链接。
- 这个开关只在当前页面生效。刷新或离开后开关复位。已添加的房间和手动添加一样保存在当前方案里。[独立联调](live-acceptance.md)使用临时方案。

### 常用观看链接

| 平台 | 可粘贴的观看链接 |
| --- | --- |
| YouTube | `youtube.com/watch?v=视频ID`、`youtube.com/live/视频ID`、`youtu.be/视频ID` 或独立聊天窗口 `youtube.com/live_chat?v=视频ID`。也支持 `youtube.com/@频道名/live`，确认后切换到网页只读模式。 |
| Twitch | `twitch.tv/频道登录名` 或 `twitch.tv/popout/频道登录名/chat`。 |
| 哔哩哔哩 | `live.bilibili.com/房间号`，或最终指向该直播间的 `b23.tv` 分享短链。 |

**连不上时怎样换协议**

如果遇到配额不足、授权未完成等错误，先看链接下的提示。可以补齐设置，或在平台允许时手动选择另一种接收方式，再点 **连接聊天**。程序不会因出错自行换协议。预览时还没有修改设置，另一窗口改过设置后需要重新粘贴，以免覆盖新设置。扩展房间的 **接入协议** 面板如提示设置已更新，请关闭再打开，核对新设置后再保存。

- **YouTube** 网页模式只读公开聊天。切换后不能发送消息，也会关闭自动等待开播。
- **哔哩哔哩** 的开放平台模式需要获批应用和主播身份码。换房后需要为新房间确认 Web 直连许可，旧房间的专用连接地址和短期令牌会清除。
- **Twitch** 切换 EventSub 和 IRC 需要不同的登录权限。如果有旧登录，确认切换会断开当前聊天并清除本机登录授权。取消切换会保留原连接。手填的推流码不受影响，重新授权成功后需重新核对通过授权取得的推流信息。访客 IRC 只适用于已获书面许可的客户端，需手动连接。

要同时配置音视频转推，在 YouTube 或 Twitch 平台设置的「推流」区域点击 **授权并获取推流码**。已有推流凭据时先确认替换。直播台在完成后显示「推流地址和密钥已保存」，密钥保存在本机系统凭据库，勾选「新输入的凭据和授权令牌仅用于本次运行」时保存在内存。准备就绪后再启用该目标并启动转推。

**更换账号或直播场次时**，先停用对应的推流目标。重新授权成功或更换应用 ID 会清除旧授权自动取得的推流地址和密钥，并停用使用这些字段的目标。已手工修改过的字段和旧版没有来源标记的值会保留。用同一授权重新获取推流信息时，运行中的转推仍然使用本场设置，停用并重新启用后才会切换。请先核对频道和直播场次。

如果在另一个窗口改了设置，直播台会自动同步。当前窗口还有未保存的修改时，先记下需要保留的内容，再点 **载入最新设置**。同意后会丢弃当前草稿。重新生成 OBS 密钥后，记得更新 OBS 的直播设置。

## YouTube

1. 在自己的 Google Cloud 项目启用 **YouTube Data API v3**，配置 OAuth 同意屏幕，创建类型为 **Desktop app** 的客户端。外部项目处于测试状态时，将主播的 Google 账号加入测试用户。在平台设置填入该桌面客户端的 ID。客户端密钥为选填项，可使用项目提供的值。[Google 桌面应用 OAuth](https://developers.google.com/identity/protocols/oauth2/native-app)
2. 在 YouTube Studio 准备直播并绑定串流密钥，复制这场直播的观看链接。授权时选拥有该场直播的频道。Google 浏览器回调使用本次授权临时分配的 `http://127.0.0.1:<端口>`。只读聊天和读取已有推流配置使用 `youtube.readonly`。开启发言后使用 `youtube.force-ssl`。[YouTube 广播查询](https://developers.google.com/youtube/v3/live/docs/liveBroadcasts/list) · [直播流查询](https://developers.google.com/youtube/v3/live/docs/liveStreams/list)
3. 程序核对授权频道、直播视频和已绑定的流，读取该流的接入地址及 `streamName`，优先保存 RTMPS。留空视频 ID 时，会查找授权频道正在进行或已预约的直播。有多场时需指定本场。如果提示场次尚未绑定流，在 YouTube Studio 绑定后重新读取。

## Twitch

1. 在 Twitch Developer Console 注册 **Public** 客户端，添加默认回调 `http://localhost:17863/oauth/twitch` 并保存。若启动直播台时更改了控制台端口，请将实际端口对应的完整回调地址一起注册。在 Twitch 设置中填写 Client ID。[Twitch 应用注册](https://dev.twitch.tv/docs/authentication/register-app/) · [公开客户端 PKCE](https://dev.twitch.tv/docs/authentication/getting-tokens-oauth/)
2. 使用主播自己的频道链接，勾选允许读取推流信息。系统浏览器会请主播授权。官方聊天使用 `user:read:chat`，读取推流密钥另需 `channel:read:stream_key`。已授权聊天后才增加取码权限时，需要重新同意授权。[Twitch scopes](https://dev.twitch.tv/docs/authentication/scopes/)
3. 程序用 Helix 核对账号和目标频道，获取主播自己的串流密钥，并从接入点列表选择可用 RTMPS 地址。完成后可在本机启用这个推流目标。[Twitch Get Stream Key](https://dev.twitch.tv/docs/api/reference/#get-stream-key) · [Twitch 接入点](https://dev.twitch.tv/docs/video-broadcast/reference/ingest/)

## Kick

粘贴主播频道，在房间卡片里展开 **Kick 主播取码**。用自己的应用登记显示的本机回调地址，点 **授权并获取推流码**，核对频道后再启用。无须部署聊天事件服务器。推流信息只保留在内存。[Kick 授权与取码](kick-ingest.md)

## TwitCasting

粘贴频道链接并选择官方 API，填写你自己的应用凭据即可接收公开评论。主播可在房间卡片里登录授权、收礼物、获取临时推流码。平台返回的推流地址也包含签名，请勿分享。开启前先核对码率和平台提供的传输方式。[TwitCasting 主播工具](twitcasting.md)

## CHZZK

粘贴带 `/live/` 的完整链接即可尝试读取公开弹幕。主播使用自己的应用时，选择 **CHZZK 官方事件**，登记卡片上的回调地址并授权。获取密钥后仍需另行确认启用。OBS 默认服务器使用明文 RTMP。[官方权限和操作步骤](chzzk.md)

## CiMe

粘贴 `ci.me/@频道名/live` 即可尝试接收公开聊天。主播可在 **接入协议** 选择 **CiMe 官方事件**。取码前请从工作室复制不含密钥的服务器地址。[权限与操作步骤](cime.md)

## SOOP

粘贴 `play.sooplive.com/频道名` 连接当前直播。只想看某一场时保留链接末尾的场次号。官方聊天室限已有授权的主播使用。[接入步骤](soop.md)

## 哔哩哔哩

使用官方聊天时，配置获批互动应用的凭据和主播身份码。使用 Web 模式时，先核对该模式的接入条件。[聊天协议与准入条件](chat-protocols.md)

要转推音视频，在平台设置点击 **打开哔哩哔哩直播中心**，使用有第三方推流权限的主播账号取得本场地址和推流码。平台给出一条带签名的完整 RTMP(S) 地址时，可一次粘贴到「平台推流地址」。平台分栏显示时，请分别粘贴地址和推流码，保留签名参数。[官方开播指南](https://live.bilibili.com/blackboard/era/u4EPvXpDYUMv7hYJ.html)

哔哩哔哩的官方「一键开播」用于经过专项审核的合作应用。普通账号完成 OAuth 后，获批应用还须为每场直播申请授权链接，让主播二次确认。平台随后把一次性 `live_token` 发送到登记的厂商服务器，本机的回环监听器无法接收这项服务器通知。厂商使用该令牌调用 `startLive` 才会开播并取得 `push_url`。`live_key` 标识本次场次，供结束直播等操作使用。已获批的运营方可[部署独立回调服务](bilibili-partner.md)。主播在设置中展开 **合作应用开播**，授权、扫码并明确确认开播后，直播台会自动取得本场推流信息。[一键开播准入](https://openhome.bilibili.com/doc/4/2e018d85-a96e-9deb-dcd6-478fb06cb5b2) · [每场授权](https://openhome.bilibili.com/doc/4/5827c4a4-aab6-235e-624b-a47248d712e3) · [厂商回调](https://openhome.bilibili.com/doc/4/68757db2-f8bf-eab2-0b09-4bafe1d65264) · [开始直播](https://openhome.bilibili.com/doc/4/cafd6cf4-be34-d2c6-4d43-ca309b7ad346)
