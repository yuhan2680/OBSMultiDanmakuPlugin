# Twitch 与哔哩哔哩聊天室

在控制台的目标设置中选择聊天协议，保存后连接该平台。模式更改或授权范围增加后需要重新授权。两种协议都按平台和房间标记来源，同一条消息保留平台提供的金额、币种或虚拟物品单位。控制台只在本次运行内保存最近 5,000 个已接收事件。

## Twitch

| 模式 | 配置 | 接收内容 |
| --- | --- | --- |
| 官方 EventSub | Public 应用 Client ID，主播本人 OAuth 授予 `user:read:chat`。房间留空可绑定授权账户，也可填自己的登录名或用户 ID 核对身份。 | 聊天、Bits、订阅与其他房间通知、单条消息删除，附带平台返回的徽章、表情和回复引用。 |
| IRC 只读，访客 | 选择 IRC，填写频道登录名，确认已取得 Twitch 允许该客户端匿名读取的事先书面许可。该目标须无 Client ID 或历史登录凭据。 | 以访客身份尝试加入频道。可接收的标签与通知由服务器决定。拒绝登录或加入后，控制台会显示需要处理。 |
| IRC 只读，登录 | Public 应用 Client ID，主播本人 OAuth 授予 `chat:read`。 | 通过同一 WSS 连接读取自己频道的消息、徽章、表情、Bits、订阅及单条撤回。 |

官方模式使用 `channel.chat.message`、`channel.chat.notification` 和 `channel.chat.message_delete` 三个订阅。附带的消息 ID 可用于同频道回复或撤回匹配。服务端迁移时沿用原订阅。IRC 通过 `twitch.tv/tags` 和 `twitch.tv/commands` 获取标签。正文保留 Twitch 表情文字，鼠标悬停可查看随消息提供的表情 ID 或 IRC 位置标签。[EventSub 聊天事件](https://dev.twitch.tv/docs/eventsub/reference/chat/) · [Twitch IRC](https://dev.twitch.tv/docs/chat/irc/)

自动检测开播需要主播本人授权，程序通过 Helix 查询已核对的频道。匿名 IRC 可手动连接。勾选发送后重新授权 `user:write:chat`，再从本机手动发送或回复。Twitch Shared Chat 正在运行时，使用用户令牌发送的消息会按 Twitch 的共享聊天规则分发。[Get Streams](https://dev.twitch.tv/docs/api/reference/streams/#get-streams) · [Send Chat Message](https://dev.twitch.tv/docs/api/reference/chat/#send-chat-message)

获取 Twitch 推流目的地需要单独启用并授权 `channel:read:stream_key`。程序从公共接入点列表取可用的官方 RTMPS 模板，再向 Helix 请求已授权主播的密钥。[接入点列表](https://dev.twitch.tv/docs/video-broadcast/reference/ingest/) · [Get Stream Key](https://dev.twitch.tv/docs/api/reference/streams/#get-stream-key)

Twitch 的 IRC 开发者文档介绍 OAuth 登录。访客登录未列入该文档，开发者协议要求在使用未列入开发者文档的服务前取得 Twitch 书面许可。持有适用许可的操作者可在本机直接启用访客模式。登录 IRC 使用已公布的流程和账号授权。[IRC 认证](https://dev.twitch.tv/docs/chat/irc/) · [Twitch 开发者协议](https://legal.twitch.com/en/legal/developer-agreement/)

## 哔哩哔哩

**开放平台模式**用于已获批应用和主播授权场次。填写应用 ID、开放平台密钥和该主播的身份码，连接后创建互动场次，维持场次及 WebSocket 心跳，结束时释放场次。可选房间号用于核对房间。接收弹幕、礼物数量及平台原始单位、醒目留言金额及撤回、大航海和开播事件。下播或互动结束会关闭连接。金额显示沿用源单位，例如醒目留言的 CNY，付费礼物按平台的单价与个数展示。[开放平台文档](https://open-live.bilibili.com/document/849b924b-b421-8586-3e5e-765a72ec3840) · [场次与心跳接口](https://open-live.bilibili.com/document/eba8e2e1-847d-e908-2e5c-7a1ec7d9266f)

官方模式下，自动连接使用身份码启动互动项目。房间号可留空，程序读取官方场次返回的主播房间号，可按平台推送的开播、下播和互动结束事件管理连接。授权项目能收到哪些通知由平台配置；场次建立前，没有独立的官方公开状态探针。也可以选择在本机 OBS 收到推流输入时启动聊天。[场次与身份码](https://open-live.bilibili.com/document/eba8e2e1-847d-e908-2e5c-7a1ec7d9266f)

**使用主播身份发送聊天**。截至 2026 年 12 月 7 日，直播创作者服务中心公开的是互动场次、心跳和直播间事件；通用 OAuth 直播能力的消息文档列出收到弹幕时的推送。在这两套公开文档中，未查到允许随身客户端代表主播向直播间发言的接口及对应写入权限。本工具保留只读，主播可通过哔哩哔哩直播间回复。[互动场次与心跳](https://open-live.bilibili.com/document/eba8e2e1-847d-e908-2e5c-7a1ec7d9266f) · [通用应用接入指引](https://openhome.bilibili.com/doc/4/19350a57-2e2d-43cf-3e6d-c7de132b24b6) · [直播间数据通知](https://openhome.bilibili.com/doc/4/c7b549c9-d5d6-0331-b510-465ed4107e01)

**Web 只读模式和开播状态查询**供拥有房间、已取得哔哩哔哩书面许可在该客户端读取房间数据的操作者使用。选择 Web 模式后，在本机确认许可；该模式的可选开播查询同样适用。开放平台应用审批、主播身份码和公开可见的房间各有适用范围；接入网页服务时须核对授权覆盖的客户端、房间和数据。填写数字房间号后，自动发现通过房间信息解析短号，仅在直播中查询一次普通 `getDanmuInfo`，并使用服务返回的房间令牌与 WSS 节点。平台要求登录、签名、验证或限制访问时，控制台提示检查许可并停止。[哔哩哔哩开放平台开发者服务协议](https://open.bilibili.com/agreement/developer-service)

如果获准的接入服务已签发该房间的短期令牌，可直接成对填写规范长房间号、与令牌匹配的 `wss://…chat.bilibili.com/sub` 节点和令牌。此路径直接向指定官方节点验证。令牌过期后需补充新签发的凭据。两种连接都使用匿名只读房间身份、30 秒 WebSocket 心跳及有界 zlib/Brotli 解包，保留平台返回的脱敏名称。可接收弹幕、礼物、醒目留言及撤回、大航海与上下播事件。

## 私有表情显示

在「聊天与弹幕 → 视图设置 → 表情包」选择 Twitch、7TV、BetterTTV 或 FrankerFaceZ，再点击「加载公共表情包」。Twitch 使用已授权的 User Access Token 获取全局表情目录。其他三项查询所选服务的公共全局目录。程序只在点击并确认时批量下载，服务端可看到本机公网 IP 和该次同步请求。图片请求只包含目录中的资源 ID。浏览器从本机内存读取图片，聊天正文、房间、用户名和令牌都不会发送给图片服务。[Twitch Global Emotes](https://dev.twitch.tv/docs/api/reference/chat/#get-global-emotes) · [7TV 公共目录](https://7tv.io/v3/emote-sets/global) · [BetterTTV 开发者](https://betterttv.com/developers) · [FrankerFaceZ 公共目录](https://www.frankerfacez.com/developers)

公共包用于 Twitch 聊天栏及飞屏。每来源一次最多处理 192 项和 8 MiB 图像，仅采用校验过的位图。Twitch 原生表情还会核对消息携带的表情 ID。7TV、BTTV、FFZ 采用各自在全局目录内的完整代码，FFZ 仅读取默认集合。加载失败时保留原有缓存与可读文本。切换直播方案、更换平台账号或房间、重新授权或清除凭据时，程序会取消旧目录同步并清空该会话的公共包和本机导入图片。旧图片地址随即失效。还可以在视图设置中手动清除缓存，程序退出时自动释放。

三个平台都支持导入拥有使用权的本机图片。在「导入本机表情」选择平台、填写原始代码并选择 PNG、JPEG、GIF 或 WebP，单张限 64 KiB 和 384 × 384 像素，每个平台最多 64 项。程序按来源逐词匹配代码，不同平台可以使用同码异图。登记只影响本机显示，导出或复制消息仍使用源文本。平台专属、订阅专属及频道自定义表情可通过此方式补充。

## YouTube 私有分组的发布门禁 G4

通用发行版将 YouTube 放在独立栏。YouTube 开发者政策 III.E.2 限定了可聚合数据的内容所有者和观看者，III.E.3 约束已授权数据的访问，III.E.4.h 要求在同一界面突出区分非 YouTube 信息，并限制衍生数据及指标。Twitch 的联播说明允许主播私下使用聚合聊天工具。OBS 显示器采集、共享屏幕或外部录屏都可能改变实际观看者，使用混合浏览器视图前须核对采集范围。[YouTube 开发者政策](https://developers.google.com/youtube/terms/developer-policies) · [Twitch 联播 FAQ](https://help.twitch.tv/s/article/simulcasting-guidelines?language=en_US)

获准的专用发行版需要由发布方在受控构建中审核 YouTube 认可的内容所有者许可协议，以及 YouTube 关于该所有者私有跨来源聊天室展示、实际受众、客户端、频道和有效期的书面授权。核验记录由发布方保存。`internal/chat/private-view-grants.json` 默认的 `grants` 数组为空。专用构建的单项记录只包含下列核验索引，不包含协议原文、用户令牌或密钥。

| 字段 | 应核对的值 |
| --- | --- |
| `channel`、`oauthClient` | 协议涵盖的准确 YouTube 频道 ID 和该发行版的 OAuth 客户端 ID |
| `ownerAgreementReference` | 记录 YouTube 已认可该内容所有者及相关频道的正式协议索引 |
| `youtubeWrittenPermissionReference` | 书面批准本机控制台与排除采集的原生悬浮窗所用跨来源展示的核验记录索引 |
| `scope` | 经上述核验的固定范围 `owner-only:youtube+bilibili+twitch:chat:desktop-and-console` |
| `expires` | 许可截止时间，RFC 3339 格式 |

配置导入、浏览器偏好及普通界面确认均不能创建许可。专用构建在批准范围内重新向 Google 刷新该客户端的 OAuth 令牌，使用同一授权核对 `channels.list(mine=true)` 与当前视频的频道，并等待官方聊天实际连接。公开 API Key 读取只提供独立栏。核对成功后，主播可在本次连接中选择 YouTube + Bilibili、YouTube + Twitch 或三路合并。私有分组按接收顺序显示，逐条标记来源并附非 YouTube 数据说明。不会生成跨源人数、流水或其他合计指标。

会话标记绑定当次连接和视频，最多一小时，且不能超过书面授权期限。重新授权、重连、授权过期或切换账号会撤销之前的标记和混合历史，恢复独立栏。只有下一次实际核对成功才可重新选择混排。会话标记和平台归属凭据不进入导出文件。Windows 原生混合窗复用同一决定，并要求排除采集；请实际检查所用 OBS 采集方式。控制台可在 Chrome/OBS Dock 中打开，浏览器本身不会被程序强制排除采集。

本机对 YouTube API 事件采用最多 5,000 条的全局滚动缓冲，并在长期运行时按 29 天期限清理。手动清空和收到的消息撤回也会刷新本机视图。原生窗口当前显示原始表情文字，图片表情位于浏览器控制台及 Dock 中。

## 验证范围

协议回归使用本机 HTTP、TLS 和 WebSocket 服务，覆盖 OAuth 权限核对、事件解码、服务拒绝、频道归属、撤回、开播和写操作的响应处理。真实主播账号授权、平台临时令牌签发、实播消息到达与发送回执仍需由拥有账号和平台权限的主播执行。[实播验收记录](acceptance.md)
