# 平台接入指南

想直接连接聊天，可查看[粘贴观看链接](quick-connect.md)和[更多平台](rooms.md)。也可以按平台对照[聊天方式、取码条件与事件](platform-support.md)。

在本机直播台打开相应平台的「设置」。只转推音视频时，填写「平台推流地址」和「平台推流密钥」即可。接收聊天时，再配置该平台的「弹幕与聊天」，也可以仅连接聊天。

填写完整 RTMP(S) URL 可自动拆分节点、串流名和查询签名。显式填写独立串流密钥适用于末尾仍是应用路径的地址。OBS 自动绑定、账号授权读取平台推流信息、通用目标与连通性检查分别见 [OBS 联动](obs.md)、[YouTube 模式](youtube-modes.md)、[Twitch 与哔哩哔哩协议](chat-protocols.md) 和[推流目标](media-targets.md)。

## OBS 与平台推流

1. 打开「OBS 接入设置」，复制服务器地址，生成并复制本地推流密钥。在 OBS 的「设置 → 直播」选择「自定义」，粘贴这两项。默认服务器是 `rtmp://127.0.0.1:1935/live`。OBS 输出选择一路 H.264 视频和一路 AAC-LC 音频，建议使用两秒关键帧间隔。
2. 在各平台后台为本次直播选择标题、分区或可见性，取得平台签发的地址和密钥，填入本机对应平台。平台提供 RTMPS 时优先复制其安全地址。下表中的占位符仅说明格式。

   | 平台 | 在哪里取值 | 本机填写方式 |
   | --- | --- | --- |
   | YouTube | YouTube Studio 的直播控制室，打开或安排本次直播，在推流设置中选择 RTMPS | 地址栏粘贴控制室显示的服务器，如 `rtmps://a.rtmps.youtube.com/live2`。密钥栏粘贴该场直播选用的串流密钥。[RTMPS 设置](https://support.google.com/youtube/answer/10364924) |
   | 哔哩哔哩 | 使用有开播权限的主播账号，在直播中心的「开播设置」获取本场的推流地址和推流码 | 把服务器及应用路径完整放在地址栏，如 `rtmp://<平台分配的节点>/<应用路径>`。推流码连同其 `?` 后面的签名参数原样放在密钥栏。过期后回到开播设置重新复制。[官方开播指南](https://live.bilibili.com/blackboard/era/u4EPvXpDYUMv7hYJ.html) |
   | Twitch | 在 Creator Dashboard 的 Settings → Stream 获取自己的推流密钥，在官方接入节点列表选 `url_template_secure` | 例如将 `rtmps://ingest.global-contribute.live-video.net/app` 放在地址栏。模板末尾的 `/{stream_key}` 去掉，实际密钥单独粘贴到密钥栏。[接入节点与模板](https://dev.twitch.tv/docs/video-broadcast/reference/ingest/) · [查看推流密钥](https://help.twitch.tv/s/article/twitch-stream-key-faq?language=en_US) |

3. 勾选「启动转推时启用此目标」并保存，点击「启动转推」，然后在 OBS 中开始推流。看到某平台「正在推流」后，去该平台控制室检查预览、声音和当前观众可见性，按平台流程完成开播。结束时也在各平台确认直播状态。三路 6 Mbps 直播约需 18 Mbps 持续上行，另需预留网络余量。

若平台只给出形如 `rtmps://节点/应用/串流名?签名参数` 的完整推流 URL，可以将整个 URL 粘贴到地址栏，密钥栏保持未设置。有旧密钥时，优先使用分栏形式填写新的地址和密钥。编辑密码框时留空会保留旧值。「清除此平台凭据」会一并清除该平台推流和聊天凭据。

## YouTube 聊天

1. 在自己的 Google Cloud 项目中启用 **YouTube Data API v3**。打开 Google Auth Platform，填写应用名称和联系邮箱，设置受众。如果外部应用处于测试状态，将本次授权的 Google 账号加入测试用户。在数据访问权限中选择 `https://www.googleapis.com/auth/youtube.readonly`。[启用 API](https://developers.google.com/youtube/data/getting-started) · [同意屏幕与测试用户](https://developers.google.com/workspace/guides/configure-oauth-consent)
2. 在 Google Auth Platform 的 Clients 中创建 OAuth 客户端，应用类型选 **Desktop app（桌面应用）**。将客户端 ID 填入本机设置，项目提供的桌面客户端密钥可以选填。如果下载了配置文件，可读取 `installed.client_id` 及可选的 `installed.client_secret`。授权时程序会临时监听 `127.0.0.1` 的空闲端口接收回调。[桌面 OAuth 流程](https://developers.google.com/identity/protocols/oauth2/native-app)
3. 在「直播视频 ID 或链接」填本次直播的 11 位视频 ID，或对应的 `youtube.com/watch?v=…`、`youtube.com/live/…`、`youtu.be/…` 的 HTTPS 链接。点击「保存并授权」，在系统浏览器里选择拥有该视频的频道并确认只读权限。回到对应聊天栏，点击「连接聊天」。
4. 程序核对视频所属频道，读取当前聊天室 ID，并通过官方 gRPC 接口接收消息。预约直播尚无聊天室时会等待重试。若提示聊天室不可用，请在 YouTube Studio 确认直播聊天已开启。遇到配额错误，请在该 Cloud 项目检查配额。个人项目向其他用户分发时，另行确认 OAuth 验证、配额与展示政策。[直播聊天接口](https://developers.google.com/youtube/data/live/streaming-live-chat) · [YouTube API 开发者政策](https://developers.google.com/youtube/terms/developer-policies)

## Twitch 聊天

1. 使用已验证邮箱并启用双重验证的账号登录 Twitch Developer Console。在 Applications 中注册应用，填写名称和类别，客户端类型选 **Public**。将 `http://localhost:17863/oauth/twitch` 作为 OAuth Redirect URL 添加并保存。端口、路径和结尾斜杠须与这里的地址一致。打开该应用的 Manage 页面复制 Client ID。[注册应用](https://dev.twitch.tv/docs/authentication/register-app/)
2. 在本机「Twitch 公开客户端 ID」粘贴 Client ID，「自己的 Twitch 频道」填登录名或数字用户 ID。也可留空，程序会使用授权账户自己的频道。点击「保存并授权」，在浏览器确认 `user:read:chat` 权限。公开客户端使用 PKCE，配置时只需 Client ID。[Twitch OAuth 授权流程](https://dev.twitch.tv/docs/authentication/getting-tokens-oauth/)
3. 若常规授权无法使用注册的回调地址，可点「设备码授权」。在打开的 Twitch 激活页核对账号和授权请求，完成后回到本机，点击「连接聊天」。看到「已连接」表示本机已用该账户建立 `channel.chat.message` 订阅。程序通过 Helix 核对账号归属，连接期间定期验证令牌，并在 Twitch 通知迁移时切换连接。[令牌验证](https://dev.twitch.tv/docs/authentication/validate-tokens/) · [EventSub WebSocket](https://dev.twitch.tv/docs/eventsub/handling-websocket-events/)

Twitch 的 [EventSub 通知](https://dev.twitch.tv/docs/chat/irc-migration/)与 [IRC 消息](https://dev.twitch.tv/docs/chat/irc/)均支持单条撤回、清空整间聊天和清除指定用户的消息。缺少用户编号的禁言通知不会触发全房清屏。暂停滚动时仍会应用撤回，已导出的文件不受影响。

## 哔哩哔哩弹幕

1. 在直播开放平台申请开发者入驻。审核通过后，按平台指引取得个人开发者的 Access Key ID 和 Access Key Secret。在创作者服务中心创建项目，并从「我的项目 → 项目详情」复制数字项目 ID，即本机的「开放平台应用 ID」。[个人开发者入驻](https://open-live.bilibili.com/open-register-form/personal) · [接入快速开始](https://open-live.bilibili.com/document/849b924b-b421-8586-3e5e-765a72ec3840)
2. 先向平台确认该项目获准在主播自己的电脑上持有开发者凭据、执行签名并接收弹幕事件。只有该模式和权限获批，才勾选设置中的客户端模式确认框。若项目要求远端签名或尚在审核，可先使用哔哩哔哩媒体转推。[平台接入文档](https://open-live.bilibili.com/document/849b924b-b421-8586-3e5e-765a72ec3840)
3. 用自己的主播账号打开互动应用中心，找到「身份码」并复制到「主播身份码」。需要核对目标房间时，在「直播间号」填平台返回的实际数字房间号。保存应用 ID、两项开发密钥、身份码和批准状态，然后在哔哩哔哩聊天栏点击「连接聊天」。[互动应用中心](https://play-live.bilibili.com/) · [身份码与项目 ID 常见问题](https://open-live.bilibili.com/document/5dffc297-6fd2-41ff-bd45-6e8b89e2a68e)
4. 程序使用签名请求开启互动场次，按返回的房间和 WebSocket 地址连接，接收官方文本弹幕。断开时会尝试结束场次。若提示结束未确认，请在开放平台检查上一场次，再重新连接。若主播刷新了身份码或轮换了开发密钥，请更新本机对应字段。[项目开启、心跳与结束](https://open-live.bilibili.com/document/eba8e2e1-847d-e908-2e5c-7a1ec7d9266f)

## Kick

[网页只读与官方事件](rooms.md)供聊天使用。要取得主播本人频道的推流码，在直播间卡片选择 **Kick 主播取码**，使用本机回调。程序不保存这个流程的应用密钥和令牌。[设置与停止方法](kick-ingest.md)

## TwitCasting

在频道卡片中配置应用。公开评论只需应用读取权限，接收礼物需主播本人授权，取得临时推流信息还需 Broadcast 权限。仅从当前会话读取已核对频道的推流信息。开启明文 RTMP 前须另行确认。[设置与限制](twitcasting.md)

## CHZZK

网页只读连接适用于允许访客读取的公开房间。官方模式需要主播核对自己的频道，再授权聊天和可选的赞助、订阅。推流码只在申请了单独权限后按需读取。当前内置服务器为明文 RTMP，需要确认后才会启用。[主播设置和停止方法](chzzk.md)

## CiMe

粘贴频道或直播链接可尝试连接公开聊天。主播用官方事件时，先授权，再填写工作室给出的服务器地址，按需取码并单独启用。支持在本机清除或向平台撤销授权。[接入与权限](cime.md)

## SOOP

粘贴公开直播链接即可尝试接收评论和气球。主播可以改用官方聊天室并填入本频道令牌。凭据只用于当前会话。换频道后需重新设置。[接入条件与支持的事件](soop.md)

## 凭据、断开与撤销

- **只为本次使用凭据**。在设置中勾选「新输入的凭据和授权令牌仅用于本次运行」后再保存或授权。默认使用 Windows 凭据管理器。平台推流地址（含签名参数）、推流密钥、OAuth 令牌和主播身份码均作为凭据保存。如果系统凭据库不可用或令牌过长，可勾选仅本次使用后重试。
- **停止接收聊天**。在对应聊天栏断开。退出整个应用会结束媒体与聊天连接，并释放内存中的聊天记录。关闭浏览器标签页后程序仍会运行。三栏显示各平台来源，仅供主播私下查看。同时直播时按 Twitch 的联播条款安排观众体验。[Twitch 服务条款](https://legal.twitch.com/en/legal/terms-of-service/)
- **撤销 Google 或 Twitch 授权**。在平台设置点「撤销授权」并确认。直播台立即断开本机聊天、清空该路消息、关闭读取推流信息的选项。若使用过授权取得的推流地址或密钥，还会停用这一路转推，并清除仍标为「授权取得」的字段。手填字段和旧版没有来源标记的值会保留。完全手填的转推目标需自行停用。
- **核对平台结果**。若网络失败，已执行的本机清理不会回滚，令牌保留以便重试。若令牌已失效或无法读取，请到[Google 账号连接](https://myaccount.google.com/connections)或 [Twitch 账号连接](https://www.twitch.tv/settings/connections)核对并解除授权。点「清除此平台凭据」可移除当前方案中该平台的全部本机凭据并停用目标。要让平台推流码失效，请在对应的创作后台重置。
- **撤回哔哩哔哩连接**。断开弹幕，确认项目场次结束，按需清除本机平台凭据。若需使主播身份码失效，在互动应用中心刷新。若涉及开发者密钥或项目权限，到开放平台按项目流程管理。[身份码说明](https://open-live.bilibili.com/document/5dffc297-6fd2-41ff-bd45-6e8b89e2a68e)

完成真实平台验证时，在各平台原生直播间分别核对画面、声音和一条测试聊天。能连接平台后台、取得令牌和通过本地协议测试，分别验证了不同步骤。观众端可见性和账号权限取决于本次直播的实际结果。

## 联播与对外分发

2026-12-12 复核了 Twitch [联播常见问题](https://help.twitch.tv/s/article/simulcasting-guidelines?language=en_US)和服务条款第 11 节。联播时应维持 Twitch 观众的互动与观看质量，不得引导其离开 Twitch 前往其他平台的同场直播，也不得在 Twitch 播出画面中叠加其他平台的活动。控制台、Dock 和混合弹幕窗供主播私下监控。发送功能每次由操作者选择目的地并确认。公开播出前仍须检查实际节目源与频道适用的其他协议。[Twitch Simulcasting](https://legal.twitch.com/en/legal/terms-of-service#11-simulcasting)

Google 要求应用按其开发者政策说明数据的取得、展示、保留和删除方式。YouTube 默认使用独立栏。符合协议条件的同一内容所有者可在本机确认私下观看，并通过当前官方 OAuth 客户端及频道归属核对，启用限时私有合组。个人测试项目的 OAuth 同意和正式面向他人的应用审核分别记录。B 站开放平台对具体应用的批准也需要由发布者核对。[YouTube 开发者政策](https://developers.google.com/youtube/terms/developer-policies) · [哔哩哔哩开放平台](https://open-live.bilibili.com/)
