# Twitch 与哔哩哔哩聊天室

在控制台的目标设置中选择聊天协议，保存后连接该平台。模式更改或授权范围增加后需要重新授权。两种协议都按平台和房间标记来源，同一条消息保留平台提供的金额、币种或虚拟物品单位。控制台只在本次运行内保存最近 5,000 个已接收事件。

## Twitch

| 模式 | 配置 | 接收内容 |
| --- | --- | --- |
| 官方 EventSub | Public 应用 Client ID，主播本人 OAuth 授予 `user:read:chat`。房间留空可绑定授权账户，也可填自己的登录名或用户 ID 核对身份。 | 聊天、Bits、订阅与其他房间通知、公益捐款、撤回与清屏，附带平台返回的徽章、表情和回复引用。 |
| IRC 只读，访客 | 选择 IRC，填写频道登录名，确认已取得 Twitch 允许该客户端匿名读取的事先书面许可。该目标须无 Client ID 或历史登录凭据。 | 以访客身份尝试加入频道。可接收的标签与通知由服务器决定。拒绝登录或加入后，控制台会显示需要处理。 |
| IRC 只读，登录 | Public 应用 Client ID，主播本人 OAuth 授予 `chat:read`。 | 通过同一 WSS 连接读取自己频道的消息、徽章、表情、Bits、订阅、公益捐款、撤回与清屏。 |

加载 Twitch 表情包后，直播台按消息中的编号和位置显示图片。即使原生表情和普通文字同名，也只替换平台标注的部分。支持 `/me` 动作消息和带订阅通知的留言。每条最多显示 32 张图片，没有匹配图片或位置不完整时保留文字。此设置不会主动下载用户发送的链接。

官方模式使用 `channel.chat.message`、`channel.chat.notification`、`channel.chat.message_delete`、`channel.chat.clear` 和 `channel.chat.clear_user_messages` 五个订阅。附带的消息 ID 可用于同频道回复或撤回匹配。服务端迁移时沿用原订阅。IRC 通过 `twitch.tv/tags` 和 `twitch.tv/commands` 获取标签。正文保留 Twitch 表情文字，鼠标悬停可查看随消息提供的表情 ID 或 IRC 位置标签。[EventSub 聊天事件](https://dev.twitch.tv/docs/eventsub/reference/chat/) · [Twitch IRC](https://dev.twitch.tv/docs/chat/irc/)

两种模式都能按平台实际下发的字段显示订阅等级、赠订份数、Raid 人数、频道积分奖励和观看里程碑。Shared Chat 消息会标注来源类型。匿名赠礼隐藏赠礼人，获赠者升级时仍可正常发言。续订连续月数只显示公开值。Bits 徽章表示累计等级，不会额外触发一次 Cheer。

公益捐款按平台给出的整数、小数位和币种显示，缺少任一项时不推算金额。官方连接还可识别消息特效和放大表情。两种方式都可处理整房或指定用户清屏。IRC 的部分字段可能变动，可参考[匿名与赠订](https://github.com/twurple/twurple/blob/c487a28ae1e9e76c59dc085a52fbe6242e16d45b/packages/chat/src/ChatClient.ts)、[批量赠订](https://github.com/Chatterino/chatterino2/blob/26653b802a514ead7380e98f86e9f85b79f64d4b/tests/snapshots/IrcMessageHandler/sub-mysterygift.json)、[公益捐款](https://github.com/MahdiBM/TwitchIRC/blob/4596899d8c88b3516e2526ec4f24983b6f9ee5f9/Tests/TwitchIRCTests/IncomingMessageTests/UserNoticeTests.swift)及[频道奖励](https://github.com/twurple/twurple/blob/c487a28ae1e9e76c59dc085a52fbe6242e16d45b/packages/chat/src/commands/ChatMessage.ts)的公开实现或样例。

自动检测开播需要主播本人授权，程序通过 Helix 查询已核对的频道。匿名 IRC 可手动连接。勾选发送后重新授权 `user:write:chat`，再从本机手动发送或回复。Twitch Shared Chat 正在运行时，使用用户令牌发送的消息会按 Twitch 的共享聊天规则分发。[Get Streams](https://dev.twitch.tv/docs/api/reference/streams/#get-streams) · [Send Chat Message](https://dev.twitch.tv/docs/api/reference/chat/#send-chat-message)

获取 Twitch 推流目的地需要单独启用并授权 `channel:read:stream_key`。程序从公共接入点列表取可用的官方 RTMPS 模板，再向 Helix 请求已授权主播的密钥。[接入点列表](https://dev.twitch.tv/docs/video-broadcast/reference/ingest/) · [Get Stream Key](https://dev.twitch.tv/docs/api/reference/streams/#get-stream-key)

Twitch 的 IRC 开发者文档介绍 OAuth 登录。访客登录未列入该文档，开发者协议要求在使用未列入开发者文档的服务前取得 Twitch 书面许可。持有适用许可的操作者可在本机直接启用访客模式。登录 IRC 使用已公布的流程和账号授权。[IRC 认证](https://dev.twitch.tv/docs/chat/irc/) · [Twitch 开发者协议](https://legal.twitch.com/en/legal/developer-agreement/)

## 哔哩哔哩

**开放平台模式**用于已获批应用和主播授权场次。填写应用 ID、开放平台密钥和该主播的身份码，连接后创建互动场次，维持场次及 WebSocket 心跳，结束时释放场次。可选房间号用于核对房间。接收弹幕、礼物数量及平台原始单位、醒目留言金额及撤回、大航海和开播事件。下播或互动结束会关闭连接。金额显示沿用源单位，例如醒目留言的 CNY，付费礼物按平台的单价与个数展示。[开放平台文档](https://open-live.bilibili.com/document/849b924b-b421-8586-3e5e-765a72ec3840) · [场次与心跳接口](https://open-live.bilibili.com/document/eba8e2e1-847d-e908-2e5c-7a1ec7d9266f)

官方模式使用身份码启动互动项目。房间号可留空，由场次中的 `anchor_info.room_id` 确定。如果填写房间号，请使用实际长房间号。短号与返回值不一致时，程序会结束已建场次并提示修改。主播也可选择本机 OBS 收到推流时启动聊天。授权项目订阅到点赞、进房、勋章或表情弹幕时，控制台显示相应事件或标签。下播及互动结束通知会关闭连接。[场次与身份码](https://open-live.bilibili.com/document/eba8e2e1-847d-e908-2e5c-7a1ec7d9266f) · [直播间消息数据](https://open-live.bilibili.com/document/f9ce25be-312e-1f4a-85fd-fef21f1637f8)


**启动或结束状态不明时**，先到[哔哩哔哩开放平台](https://open-live.bilibili.com/document/eba8e2e1-847d-e908-2e5c-7a1ec7d9266f)核对互动项目。确认上次已结束，再在直播台点击「连接聊天」并确认。若平台仍显示运行中，请先处理旧项目。此操作只影响互动项目，不替你结束直播。

程序只把明确成功的结束响应记为确认。启动请求已发出却没有可靠答复、没有返回可用场次编号、结束超时或平台未确认时，当前方案会暂停自动启动官方聊天。切到其他方案再切回来不会自动清除提示。提示只留在本次运行，重开程序后也请核对不确定的旧场次。

**使用主播身份发送聊天**。截至 2026 年 12 月 7 日，直播创作者服务中心公开的是互动场次、心跳和直播间事件；通用 OAuth 直播能力的消息文档列出收到弹幕时的推送。在这两套公开文档中，未查到允许随身客户端代表主播向直播间发言的接口及对应写入权限。本工具保留只读，主播可通过哔哩哔哩直播间回复。[互动场次与心跳](https://open-live.bilibili.com/document/eba8e2e1-847d-e908-2e5c-7a1ec7d9266f) · [通用应用接入指引](https://openhome.bilibili.com/doc/4/19350a57-2e2d-43cf-3e6d-c7de132b24b6) · [直播间数据通知](https://openhome.bilibili.com/doc/4/c7b549c9-d5d6-0331-b510-465ed4107e01)

**Web 只读模式和开播状态查询**供拥有房间、已取得哔哩哔哩书面许可在该客户端读取房间数据的操作者使用。选择 Web 模式后，在本机确认许可；该模式的可选开播查询同样适用。开放平台应用审批、主播身份码和公开可见的房间各有适用范围；接入网页服务时须核对授权覆盖的客户端、房间和数据。填写数字房间号后，自动发现通过房间信息解析短号，仅在直播中从导航接口取得当次签名参数并发出一次带 [WBI 签名](https://janson20.github.io/bilibili-api-collect-mirror/docs/misc/sign/wbi.html)的 `getDanmuInfo` 请求，并使用服务返回的房间令牌与 WSS 节点。签名参数缺失、平台要求登录、验证或限制访问时，控制台提示检查许可并停止。[哔哩哔哩开放平台开发者服务协议](https://open.bilibili.com/agreement/developer-service)

获准的接入服务已签发房间短期令牌时，可填写实际长房间号、与令牌匹配的 `wss://…chat.bilibili.com/sub` 节点和令牌。匿名方式直接向该节点鉴权。令牌过期后需提供新签发的凭据。

Web 模式默认使用访客身份。许可涵盖登录读取时，可在设置中分别手动输入主播本人的 `SESSDATA` 和可选的 `buvid3` 值。登录时，程序核对当前账号 UID 与房间所有者 UID，随后使用房间令牌连接弹幕节点。`SESSDATA` 仅发送到哔哩哔哩账户查询及弹幕发现 HTTPS 接口。`buvid3` 也可作为设备标识随房间鉴权包提交。开播探测继续读取公开房间状态。凭据失效、房间归属不符或平台拒绝时，控制台会提示处理。用户名按平台实际返回的内容显示。

两种 Web 接入方式都使用 30 秒 WebSocket 心跳和有界 zlib/Brotli 解包。可显示弹幕及其表情标识、粉丝勋章和房管身份、礼物及原始单位、醒目留言与撤回、大航海、进房、关注、分享、点赞和上下播事件。`INTERACT_WORD_V2`、`SEND_GIFT_V2` 的 Protobuf 消息与旧版 JSON 消息按相同的来源和房间展示。协议回归使用本地样例和模拟房间服务。[Web 消息模型参考](https://github.com/xfgryujk/blivedm/tree/dev/blivedm/models)

- **弹幕和回复**。网页弹幕有稳定编号时按房间去重，保留可见的回复对象和匹配正文的表情代码。开放平台支持回复对象与荣耀等级。两种模式都处理醒目留言下线。当前无法确认普通弹幕的撤回通知。
- **礼物和大航海**。开放平台按连击编号和累计次数更新同一条礼物，乱序计数不会覆盖更高次数。单价和实际价值有差异时分开标明。盲盒只显示平台给出的信息，短期大航海保留完整时长。网页普通礼物和新版批量礼物用交易编号的摘要去重，聊天和导出中不显示原始交易编号。
- **匿名身份**。网页标记为神秘用户时，隐藏账号、昵称和徽章。新版进房消息中的房间编号必须与当前连接一致。未提供的金额和身份不做推断。

对应字段可查阅[互动消息](https://github.com/m42vin/bilibili-live-bridge/blob/363e4ca5a8008b18f196c8648414be519c424fe1/docs/open-live/websocket-commands.md)、[网页弹幕](https://github.com/pskdje/bilibili_live_message_stream/blob/edd286a78c94fc1b9623695b5767bccc8d52e19d/docs/cmd/DANMU_MSG.md)、[批量礼物](https://github.com/pskdje/bilibili_live_message_stream/blob/edd286a78c94fc1b9623695b5767bccc8d52e19d/protobuf/bilibili/live/gift/v1.proto)和[进房等互动](https://github.com/pskdje/bilibili_live_message_stream/blob/edd286a78c94fc1b9623695b5767bccc8d52e19d/protobuf/bilibili/live/xuserreward/v1.proto)。

## 私有表情显示

在「聊天与弹幕 → 视图设置 → 表情包」选择 Twitch、7TV、BetterTTV 或 FrankerFaceZ，再点击「加载公共表情包」。Twitch 使用已授权的 User Access Token 获取全局表情目录。其他三项查询所选服务的公共全局目录。程序只在点击并确认时批量下载，服务端可看到本机公网 IP 和该次同步请求。图片请求只包含目录中的资源 ID。浏览器从本机内存读取图片，聊天正文、房间、用户名和令牌都不会发送给图片服务。[Twitch Global Emotes](https://dev.twitch.tv/docs/api/reference/chat/#get-global-emotes) · [7TV 公共目录](https://7tv.io/v3/emote-sets/global) · [BetterTTV 开发者](https://betterttv.com/developers) · [FrankerFaceZ 公共目录](https://www.frankerfacez.com/developers)

加载前先选表情来源和适用平台。Twitch 可加载全部四种公共包。[7TV](https://github.com/SevenTV/Extension) 还支持 Kick 和 YouTube，[BetterTTV](https://betterttv.com/developers) 也可用于 YouTube。启用第二个平台时复用已有公共图片，不重复请求。只替换明确选中的平台，其他房间的原文保持不变。每个公共包一次最多处理 192 项和 8 MiB 图像，仅采用校验过的位图。Twitch 原生表情还会核对消息携带的表情 ID。7TV、BTTV、FFZ 采用各自在全局目录内的完整代码，FFZ 公共包仅读取默认集合。加载失败时保留原有缓存与可读文本。切换直播方案、更换平台账号或房间、重新授权或清除凭据时，程序会取消旧目录同步并清空该会话的公共包、指定集合和本机导入图片。旧图片地址随即失效。还可以在视图设置中手动清除缓存，程序退出时自动释放。

### 频道或指定集合

把表情目录从 **公共表情包** 切到 **频道或指定集合**，选择适用平台。按表格填写，再点 **加载指定表情** 并确认。只填写你有权向该服务提供的公开资料，不粘贴令牌、Cookie 或含登录参数的链接。

| 表情来源 | 用在哪个聊天栏 | 需要填写什么 |
| --- | --- | --- |
| [Twitch 频道表情](https://dev.twitch.tv/docs/api/reference/chat/#get-channel-emotes) | Twitch | 无需填编号。用当前账号授权核对本人频道，支持订阅、关注和 Bits 表情。 |
| [7TV 表情集](https://github.com/SevenTV/SevenTV/blob/main/apps/api/src/http/v3/rest/emote_sets.rs) | Twitch、YouTube、Kick | 在 7TV 打开集合，粘贴 `https://7tv.app/emote-sets/集合编号` 或编号。只采用公开列出的表情。 |
| [BetterTTV](https://betterttv.com/developers) | Twitch、YouTube | 填该服务关联的 Twitch 数字编号或以 `UC` 开头的 YouTube 频道 ID。可用频道和共享表情，保留别名。 |
| [FrankerFaceZ](https://api.frankerfacez.com/docs/) | Twitch、YouTube | 填 FFZ 频道页链接、Twitch 登录名，或为 YouTube 填以 `UC` 开头的频道 ID。只加载对应房间选定的公开集合。 |
| [Altstream 频道表情](altstream.md) | Altstream | 输入公开频道名或频道链接。仅加载该站认可路径中的前 12 项，聊天中的 `:表情名:` 可直接和文字相连。 |
| [Owncast 站点表情](owncast.md) | Owncast | 自动填入已添加的房间域名。核对后加载最多 32 张，支持嵌在句中的 `:表情名:`。 |
| [Kick 原生表情](kick-partner.md#加载原生表情) | Kick | 频道自动填入。从该频道最近收到的原生聊天中按编号加载，最多 24 张。 |
| 哔哩哔哩表情和礼物图 | 哔哩哔哩 | 先等一条带图的表情弹幕或礼物，选择「哔哩哔哩」，核对自动显示的实际房间号。可加载当前房间最近 24 张图。 |
| YouTube 网页自定义表情 | YouTube | 在获准读取的公开聊天中收到自定义表情后，选择「YouTube」，核对实际视频 ID，加载本场最近 24 张可识别的图片。 |
| AcFun 富文本表情和礼物图 | AcFun | 在只读直连中收到表情或带图礼物后，选择「AcFun」，核对自动填入的主播 UID。两种图片合计最多 24 张。 |
| 斗鱼礼物图 | 斗鱼 | 在直连模式收到带图礼物后，选择「斗鱼」，核对当前数字房间号。优先匹配房间礼物，房间目录里没有的道具再查全站目录。 |
| [CHZZK 原生表情](chzzk.md#显示原生表情) | CHZZK | 官方或只读直连收到带表情的聊天或赞助后，核对频道编号和图片使用权限。最多加载最近的 24 张。 |
| SHOWROOM 礼物图 | SHOWROOM | 在「实时评论与礼物」收到礼物后，选择「SHOWROOM」并核对房间。只加载最近的 24 种礼物图，名称和数量会保留。 |

哔哩哔哩官方互动可读表情弹幕和礼物自带的图标。获准的网页连接还会检查正文中的小表情，批量礼物逐项匹配。图片显示在礼物名前，保留数量、盲盒和连击说明。确认后，程序按图片编号从固定的哔哩哔哩图片服务获取图片，不会访问观众发来的链接。图片缺失或加载失败时保留文字。再次加载需间隔 10 分钟，缓存约一小时后清除。可随时点 **清除本机表情包**。

AcFun 按原消息中的位置和图片编号显示表情，即使两张图名字相同，也可以分开显示。请在有权使用时手动确认。表情来自 `ty2.a.kwimgs.com`，礼物小图来自 `static.yximgs.com`。普通文字、浏览器导入和本机转入的消息不会触发图片请求。[表情检查](acceptance.md#acfun-富文本表情)

斗鱼礼物图来自 `gfs-op.douyucdn.cn`。AcFun 和斗鱼都按当前房间和实际礼物匹配，保留原名、数量和原始单位。图片缺失或失效时仍能看到文字。每个平台一次最多加载 24 张，间隔至少 10 分钟，约一小时后清除。[礼物图检查](acceptance.md#acfun-和斗鱼礼物图)

SHOWROOM 只从 `static.showroom-live.com` 读取与目录编号匹配的公开礼物图。请确认拥有使用权限。轮询与浏览器扩展不能加载图片。普通评论、目录中的投票项和隐藏项不参与。图片约一小时后从内存清除。[实测范围](acceptance.md#showroom-实时礼物)

第三方目录只接收手动指定的公开标识，程序不会从平台授权中提取账号交给第三方。每种来源在每个平台保留一个指定集合，最多 192 项和 4 MiB 图片。本机导入优先，同一来源的指定集合优先于公共包。未找到目录时请核对编号和开放状态，限流后等待服务恢复。可用性见[实测范围](acceptance.md#频道表情和公共目录)。

### 自己导入图片

所有平台都支持导入拥有使用权的本机图片。在「导入本机表情」选择平台、填写原始代码并选择 PNG、JPEG、GIF 或 WebP，单张限 64 KiB 和 384 × 384 像素，每个平台最多 64 项，全部导入图片合计最多 12 MiB。程序按平台匹配完整代码，同一个代码可对应不同的图片。方括号包围的本机代码也能紧贴中文或连续出现，如 `你好[微笑][微笑]`。每条最多显示 32 张，加载失败时还原代码。登记只影响本机显示，导出或复制消息仍使用源文本。平台专属、订阅专属及频道自定义表情可通过此方式补充。

## YouTube 私有合组 G4

所有发行版默认将 YouTube 聊天独立显示。YouTube 开发者政策 III.E.2.a 将聚合例外限定于 YouTube 根据内容许可协议认可的同一内容所有者，并要求聚合结果只能由该所有者查看。III.E.4.h 要求明确区分非 YouTube 数据。Twitch 的联播说明允许主播私下查看聚合聊天工具。[YouTube 开发者政策](https://developers.google.com/youtube/terms/developer-policies) · [Twitch 联播 FAQ](https://help.twitch.tv/s/article/simulcasting-guidelines?language=en_US)

1. 用 Google OAuth 连接自己的 YouTube 直播。官方聊天连接成功后，点击聊天工具栏的「确认 YouTube 私有合组许可」，核对显示的频道和 OAuth 客户端。公开 API Key 模式保留独立栏。
2. 只有在你属于上述内容所有者、协议覆盖该频道在本客户端的私有合组、且只有你本人能看到时，才确认两项声明。请检查 OBS 采集范围、录屏和屏幕共享，特别是浏览器控制台。点击「核对频道并启用一小时」后，程序会用该 OAuth 客户端刷新令牌，再通过 Google 核对当前账号拥有该频道及当前直播。协议适用范围由内容所有者本人确认，频道归属由官方 API 核对。
3. 选择 YouTube 与 Twitch、哔哩哔哩或两者的组合。每条消息保留来源，混合视图显示非 YouTube 数据说明。原生 Windows 混合窗强制启用采集排除。浏览器打开合组前，请在该浏览器确认实际观看范围。
4. 点击「结束 YouTube 私有合组许可」可立即恢复独立展示。许可仅在当前直播连接的内存中有效，最长一小时。撤权、重连、切换账号或直播方案都会结束合组并清除之前的混合记录。继续合组需要再次确认并通过 Google 核对。方案导入不会携带许可，导出聊天也不包含授权标记。

本机对 YouTube API 事件采用最多 5,000 条的全局滚动缓冲，并在长期运行时按 29 天期限清理。手动清空和收到的消息撤回也会刷新本机视图。原生窗口当前显示原始表情文字，图片表情位于浏览器控制台及 Dock 中。

## 保存本场聊天

在聊天工具中选择当前平台和文件格式，再确认保存权限。允许导出的扩展平台也会出现在这里。Picarto 仅供实时显示。切换平台、格式、账号或房间后请重新核对。如果还有其他控制台窗口，设置更新后请重新打开聊天工具。只有手动下载才会写出文件，请按获准的用途和期限保管、删除。

程序约每 15 秒检查内存保留时间。Twitch 聊天和官方表情会在约 23 小时后清除，本机图片分开管理。电脑休眠后，重新打开聊天、读取图片和导出时也会复核时间。其他控制台窗口会同步已清除的表情缓存。

## 验证范围

协议回归使用本机 HTTP、TLS 和 WebSocket 服务，覆盖 OAuth 权限核对、事件解码、服务拒绝、频道归属、撤回、开播和写操作的响应处理。真实主播账号授权、平台临时令牌签发、实播消息到达与发送回执仍需由拥有账号和平台权限的主播执行。[实播验收记录](acceptance.md)
