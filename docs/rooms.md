# 更多平台

在 **直播工作台** 的链接框粘贴观众看到的完整网址。也可点 **更多平台**，选择网站后替换已选中的示例房间号。点击 **连接聊天** 会在工作台中添加独立的聊天栏。再次启动软件时，房间会保留，需要手动重新连接。

可以粘贴含换行符的分享文案，每次只放一个网址。YouTube 独立聊天窗口的 `live_chat?v=…` 链接也可用。同一个链接中若出现多个房间参数或不同的房间号，请从观看页重新复制。

勾选[粘贴后自动连接](quick-connect.md#粘贴后自动连接)，可连续添加支持访客聊天的新平台。看到“等待重连”时无需重复粘贴。平台要求稍后重试时，请等候或点击断开。需要逐场核对许可的连接会停止，重新确认后才能继续。

在 **更多平台** 中输入平台名、别名或域名，例如 `Ａ站` 或 `17.live`。可以同时筛选可直连、官方接入、工具联动或授权取码。只剩一个结果时按回车可选中，输入法选字时不会触发。筛选不改变已保存的协议。详见[各平台接入条件](platform-support.md)。

每个平台可连接一个房间。可以点击左侧平台名定位房间，按用户名或内容搜索，暂停滚动，打开独立 Windows 悬浮窗，或从「更多」选择 TXT、CSV、JSON。点「导出」后核对平台和房间，确认保存权限再下载。Picarto 仅供实时查看。扩展聊天栏显示最近 500 条消息，所有来源共用 5,000 条的本机内存记录。切换房间会断开当前平台的旧连接并清理旧消息。移除房间会一并删除保存的房间标识。

Kick 的直连与官方接入、CiMe 官方接入和 Altstream 支持在消息列表选择 **只看奖励**。可继续用搜索框查找名称或积分。重新选择 **全部消息** 可恢复原列表。该筛选只影响当前平台的列表。

Kick 聊天约 23 小时后从内存清除。仅在有权保存时下载聊天文件，遵守[保存期限与删除要求](release-audit.md#kick-消息与保存权限)。

每个房间的消息列表下方可以选择「只看聊天」「隐藏进房等动态」或「礼物与会员」。醒目留言在聊天和礼物两种视图中都显示。选择按平台保存在当前浏览器，只影响这一栏，不会改变悬浮窗和导出内容。暂停期间仍会移除已撤回的消息。

## 选择接收方式

粘贴扩展房间链接后，等到显示 **已识别**，可在链接下方先选协议再连接。已添加的房间可直接展开 **接入协议**。选好后点击 **应用设置**，再点房间旁的连接按钮。更改会断开旧连接并清空本房间记录，程序会为当前方案记住选择。遇到限流、权限不足或站点改版时，请核对平台规则，再决定是否手动改用另一种方式。

- **TikTok** 可选择第三方 [TikFinity 桌面版](tikfinity.md)，在电脑上核对本场账号后接收评论、礼物和订阅等互动。
- **N Air** 支持 NicoNico 主播从官方工具的 HTTP 联动功能接收评论、礼物文字和应援。[配对方式](local-input.md)
- **17LIVE** 主播可打开[官方 OBS 插件的聊天窗口](17live.md)，在本机确认房号和本场地址后接收评论、礼物和互动。另有需要本场书面许可的访客只读连接。
- **本机接收** 允许已有平台授权的应用将本场消息投递到临时回环端口。所有扩展平台均支持该输入。平台不会因启用本机接收而授予额外权限。[字段与示例](local-input.md)
- **浏览器扩展** 支持下列全部扩展房间，只接收你选中的公开区域。窗口中可选礼物、醒目留言、会员、徽章和撤回标识。如何匹配取决于网页实际显示的信息。
- **Kick 官方事件** 需要有公网回调的自有应用。选择这个协议后，在本机填写可信的 HTTPS 服务器地址和配对密钥。支持公开聊天、徽章、原生表情、回复、关注、订阅、赠订和 KICKs 礼物。服务端还可启用已通过的频道奖励。[部署与权限说明](kick-partner.md)。如需为自己的频道[授权取推流码](kick-ingest.md)，可以直接使用房间卡片里的主播工具。
- **抖音与快手** 可在自有获批直播玩法内接收本场指令、礼物、点赞和会员等互动。只接收已获授权的事件。请先核对[接入条件和绑定方式](interactive.md)。快手在取得本场书面许可后可另选只读直连，支持评论和礼物文字。
- **TwitCasting 官方 API v2** 支持使用应用凭据读取公开评论。主播可追加浏览器授权，用自己的频道接收礼物或取得临时推流信息。应用须有对应权限。[设置、码率和授权说明](twitcasting.md)
- **CHZZK 官方事件** 需要主播授权，可读本频道的聊天、赞助和订阅。获取推流码需另申请权限。[设置和明文传输提示](chzzk.md)
- **CiMe 官方事件** 按应用的读取权限接收聊天、打赏、周边购买、奖励与订阅。可单独撤销应用授权。[权限说明](cime.md)
- **SOOP 官方聊天室** 需要主播自己的应用签发的访问令牌。仅本次运行使用，切换主播或退出会清除。[操作步骤](soop.md)
- **Picarto 官方机器人** 需要用自己的频道账号[生成令牌](picarto.md)。仅连接无年龄限制的公开直播，聊天约五分钟后清除。 已获本场书面许可时，也可手动切到访客只读模式。
- **Altstream** 使用免登录的官方实时接口。连接不稳定时，可改用官方轮询，每三秒查看一次近期评论。[接入说明](altstream.md)
- **[Rumble](rumble.md)** 默认用主播的直播 API，每 10 秒检查新留言。带密钥的网址只填到「接入协议」。只读直连需要逐场核对书面许可。
- **[Owncast](owncast.md)** 默认接收同机服务器的签名回调。也可以逐次确认，以匿名访客接入自己管理或已获站主许可的公开聊天室。
- **[VK Video Live](vklive.md)** 只需应用的 Client ID 与浏览器授权。默认接收新的公开聊天，取码需要主播单独勾选。
- **SHOWROOM** 默认接收实时评论和礼物。可在 **接入协议** 中改成仅轮询近期评论。
- **虎牙** 可用浏览器扩展，或通过自己获准的[主播小程序](../extras/huya/README.md)接收发言人同意分享的弹幕、徽章和等级。已获平台书面许可的场次也可[只读直连](huya.md)。

## 只读直连

以下输入格式中的标识均为示例。请使用允许你读取的公开直播间。站点限制访问时请在原站查看，程序不接收这些站点的账号密码。

| 站点 | 链接示例 | 目前接收的内容 |
| --- | --- | --- |
| AcFun | `live.acfun.cn/live/123456` | 使用主播 UID。支持评论、礼物连击、投蕉、守护团、房管和粉丝徽章、[富文本表情](chat-protocols.md#频道或指定集合)、关注、点赞、进房及分享。连接时会临时启动一个同名子进程，断开后结束。 |
| NicoNico 生放送 | `live.nicovideo.jp/watch/lv123456789` 或 `nico.ms/lv123456789` | 限允许访客进入的公开直播。连接时依次显示读取节目页、连接节目服务和等待评论流。可读实时评论、徽章、礼物、应援、表情文字、会员和关注通知。应援的「合計」指整场累计，只有旧版消息可单列当次点数。收到带本场标识的新增用户屏蔽时，只清理能精确匹配该用户的既有评论。 |
| SHOWROOM | `www.showroom-live.com/r/room_name` 或 `www.showroom-live.com/room/profile?room_id=123` | 限无需付费或年龄验证的公开场次。先显示本场近期评论，再接收实时评论和礼物。可手动[加载礼物图](chat-protocols.md#频道或指定集合)。点数是目录里每件礼物的标称值，未知礼物保留编号。另可选择每 5 秒轮询评论，高峰时可能遗漏。两种方式均显示等级，换场后停止。 |
| Kick | `kick.com/channel` 或 `kick.com/popout/channel/chat` | 公开聊天、徽章、原生表情、回复、撤回、清屏、订阅、赠订、频道奖励及 KICKs 礼物。礼物依赖平台提供对应的附加频道。 |
| CHZZK（치지직） | `chzzk.naver.com/live/0123456789abcdef0123456789abcdef` | 使用完整频道标识。支持公开聊天、徽章、[原生表情](chzzk.md#显示原生表情)、赞助、订阅和可匹配的撤回。 |
| CiMe（씨미） | `ci.me/@channel/live` 或 `ci.me/@channel` | 公开直播中的昵称、文字、徽章、打赏、订阅、赠订和撤回。[主播事件和自动取码](cime.md) |
| SOOP（숲） | `play.sooplive.com/channel` 或 `play.sooplive.com/channel/123456789` | 文字、星气球、视频和广告气球、订阅、赠订及 OGQ 表情标识。带编号的链接只连指定场次。[接入条件](soop.md) |
| 斗鱼 | `www.douyu.com/123456` | 也可用 `/room/share/123456` 或含 `rid` 的活动页。确认房间对访客开放后连接，未开播会等待重试。接收文字、徽章、礼物、酬勤、进房和开关播事件。可手动加载房间礼物图和全站道具图。礼物名称未查到时显示编号。数量、连击与平台原单位的单件标价分开显示，标价不能用来判断实付金额。 |
| [虎牙](huya.md) | `www.huya.com/123456` 或 `www.huya.com/channel` | 需要逐场确认书面许可。接收公开评论、贵族等级与礼物名称和数量，发现换场时断开。 |
| [TwitCasting](twitcasting.md) | `twitcasting.tv/channel` 或 `twitcasting.tv/c:channel` | 需要逐场确认平台书面许可。公开评论、等级、礼物、付费标记和附言。 |
| [VK Video Live](vklive.md) | `live.vkvideo.ru/streamer`、`live.vkplay.ru/streamer` 或 `vkplay.live/streamer` | 需逐场确认书面许可。实验性访客连接，按频道接收新消息、提及、表情名称和徽章。 |

这些站点使用各自的公开网页协议，随站点变更可能失效。协议线索与依赖包括 [AcFun danmu](https://github.com/orzogc/acfundanmu)、[NicoNico 消息定义](https://github.com/n-air-app/nicolive-comment-protobuf)、[NDGRClient](https://github.com/tsukumijima/NDGRClient)、[SHOWROOM 评论](https://github.com/wlerin/showroom/blob/master/showroom/api/endpoints/live.py)、[实时订阅格式](https://qiita.com/TYoichiro/items/535137094d6ca413b10f)、[Kick 消息](https://github.com/malithedeveloper/streamer-bot-kick-socket/blob/main/docs/WEBSOCKET-EVENTS.md)、[Kick 的分频道事件记录](https://github.com/AnisAbdellatif/kicksdk/blob/main/docs/KICK.md)、[CHZZK 客户端](https://github.com/kimcore/chzzk)、[CHZZK 消息格式](https://github.com/hypn4/chzzk-python/blob/main/docs/unofficial-chat-websocket-protocol.md)、[斗鱼弹幕](https://github.com/Kexiii/pydouyu)、[房间礼物目录](https://gift.douyucdn.cn/api/gift/v3/web/list?rid=9999)和[全站道具目录](https://webconf.douyucdn.cn/resource/common/prop_gift_list/prop_gift_config.json)。

## 从浏览器接收公开评论

**AcFun 官方 OBS 弹幕页** 使用 [AcFun 主播工具](https://live.acfun.cn/settings/help)生成的 `live.acfun.cn/room/主播UID` 链接。粘贴后选择 **开启接收**，点房间号打开官方弹幕页，在浏览器扩展中选择有权读取的公开区域。只读直连请用 `live.acfun.cn/live/主播UID`。两种链接的范围不同。

上述只读直连平台也可选用浏览器扩展。下表列出其他支持的直播页。

先安装[可选扩展](../extras/browser-chat/README.md)。在控制台粘贴链接，选择 **开启接收**，再点房间链接进入直播页。在扩展中选择本机控制台和有权读取的公开评论区，确认范围后开始导入。保持两个标签页打开。

| 站点 | 支持的页面格式 |
| --- | --- |
| ShowLive.tw | `showlive.tw/2024/viewfile.php?id=123456&webhost=showlive` |
| 17LIVE | `17.live/ja/live/27080104`、`17.live/zh-Hant/live/12345678` 等带语言代码的数字直播间链接 |
| [Picarto](picarto.md) | `picarto.tv/Artist` 或 `picarto.tv/chatpopout/Artist`，使用扩展时请先切换接入协议 |
| [Altstream](altstream.md) | `altstream.online/channel` 或 `altstream.online/channel/chat`，默认使用官方实时接口 |
| [Rumble](rumble.md) | 观看页、`rumble.com/embed/v…/` 或 `rumble.com/chat/popup/数字`。扩展只用弹出聊天室 |
| [Owncast](owncast.md) | `https://stream.example.org/embed/chat/readonly`，只替换域名，不加参数 |
| 抖音 | `live.douyin.com/123456` |
| [快手](interactive.md) | `live.kuaishou.com/u/channel` |
| TikTok | `www.tiktok.com/@channel/live` |

SHOWROOM 与 ShowLive.tw 是两个独立网站。[ShowLive.tw 的计费说明](https://showlive.tw/app_web_uniapp/consume.php)包含付费聊天。在没有获准公开评论区的页面，只能打开原站。扩展仅适用于页面上已经可见的公开文字，无法访问画布、跨域内嵌页面或封闭组件内的消息。可见事件的类型、币种与撤回标识需另行指定选择器。页面只移除旧行时，程序不会推定消息被撤回。请勿选择付费内容、私聊、用户资料或输入框。

## 推流与聊天分开设置

获得该平台公开 RTMP(S) 服务器和有效推流密钥后，在房间的 **更多 → 添加推流目标** 中填入。该入口只预填平台名称，启用、删除、换房和断开聊天均不会修改已有的输出。详情见[自定义推流目标](media-targets.md)。
