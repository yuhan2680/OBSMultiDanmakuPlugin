# YouTube 直播场次与聊天

要使用 YouTube 自己的聊天页面，在平台设置填写 11 位视频 ID、YouTube 直播链接或 `youtu.be` 短链接，点击「在 YouTube 打开原生聊天」。该链接在新窗口仅向官方 `www.youtube.com/live_chat` 传入视频 ID 和弹窗参数。阅读、登录和发言都在 YouTube 页面内完成，直播台不会读取页面内容。该入口可在未配置开发者项目时使用，聊天可用性取决于场次设置。[YouTube 实时聊天说明](https://support.google.com/youtube/answer/2524549)

使用主播自己的 Google Cloud 项目启用 YouTube Data API v3，完成桌面应用 OAuth 配置，然后授权拥有直播频道的 Google 账户。直播台默认请求 `youtube.readonly`。在控制台查找场次时，程序通过 `channels.list(mine=true)` 核对频道归属，分别枚举本频道正在直播和即将开播的场次，支持翻页。[配置步骤](platforms.md) · [官方场次列表](https://developers.google.com/youtube/data/reference/rest/v3/liveBroadcasts/list)

**场次选择。** 填入视频 ID 或直播链接会固定使用该场次。留空时，连接聊天及发送消息均查找当前已开播场次。只有一场符合条件的直播时才会自动选择；有多场时需从控制台指定一场。预约场次可以提前选定，聊天室开放后再接收消息。

**聊天读取。** 默认使用官方 gRPC `liveChatMessages.streamList`，携带最新续页标记重连。允许 REST 降级后，gRPC 服务不可用或未实现该方法时，会切换到 `liveChatMessages.list`。程序按响应的 `pollingIntervalMillis` 等待，遇到失效的续页令牌会从新页面恢复并按消息 ID 去重。Google 返回的权限和配额错误会在控制台提示处理。[gRPC 官方示例](https://developers.google.com/youtube/data/live/streaming-live-chat) · [官方 REST 轮询](https://developers.google.com/youtube/data/reference/rest/v3/liveChatMessages/list)


使用 OAuth 时，若 [YouTube 返回身份验证失败](https://developers.google.com/youtube/v3/docs/errors)，只读 GET 和 gRPC 聊天会尝试一次[续期](https://developers.google.com/identity/protocols/oauth2/native-app)。[聊天](https://developers.google.com/youtube/v3/live/docs/liveChatMessages/streamList)从最近的游标继续。连续被拒、权限不足或配额用完时，请按提示检查应用与频道。此步骤不会重发评论，也不用于公开 API Key 的聊天连接。

**会员和礼物。** 实时接口与轮询都能显示主播、管理员、会员和认证徽章，保留会员等级、里程碑月份与留言、赠送份数及获赠关联。鼠标悬停在发言人上可查看徽章。付费贴纸优先展示图片说明，有确切金额时保留原币种和精度。礼物沿用平台给出的 Jewels 与连击次数，不按次数再乘一次。

**删除和隐藏。** 平台返回 `tombstone` 时，本机按原编号移除该条消息，并在当前缓存内拦截重放。平台可能直接略过已删除的付费消息，页面上暂时缺少某条记录不能视作撤回。收到明确的永久隐藏事件时，直播台只清理同一场、同一协议下该用户在操作时刻及之前的普通评论。临时禁言不触发清屏。[官方消息字段](https://developers.google.com/youtube/data/reference/rest/v3/liveChatMessages) · [直播聊天管理](https://support.google.com/youtube/answer/10888907?hl=zh-Hans)

**公开聊天 API Key。** 选择此模式须填写自己的项目 API Key，并继续使用有效的主播 OAuth 授权验证频道归属。程序先检查视频属于授权频道且 `privacyStatus=public`，随后用 `x-goog-api-key` 请求公开聊天。此模式需要当前项目有可用配额。未列出、私密或属于其他频道的场次会在连接前被拒绝。密钥应通过平台设置存入凭据库。[官方认证方式](https://developers.google.com/youtube/data/live/streaming-live-chat)

**消息发送。** 主播显式启用发送并重新授权后，应用请求 `youtube.force-ssl`，可用 `liveChatMessages.insert` 向自己所选的活动聊天室发送文本。每次操作只提交一次；出现超时请在聊天室核对结果，避免重复发送。关闭发送开关立即禁用本机发送。若需收回已授予的权限，请在设置中撤销授权，再使用只读模式重新授权。[官方发送接口与权限](https://developers.google.com/youtube/data/reference/rest/v3/liveChatMessages/insert)

**推流参数。** 准备好 YouTube Studio 场次并绑定串流密钥后，允许读取推流设置。直播台从授权频道的 `liveBroadcasts` 获取该场次已绑定的 `boundStreamId`，再从同频道 `liveStreams` 读取当前 RTMP 接入点和串流名，优先 RTMPS。成功结果供本机凭据存储使用。没有绑定的场次会提示返回 Studio 完成设置。[liveBroadcast 资源](https://developers.google.com/youtube/data/reference/rest/v3/liveBroadcasts) · [liveStream 接入信息](https://developers.google.com/youtube/data/reference/rest/v3/liveStreams)

## 网页公开聊天（非官方，只读）

YouTube 服务条款对自动访问要求事先取得 YouTube 书面许可，API 服务开发者政策 III.E.6 也限制 API 客户端抓取数据。项目应按实际取得的协议确定适用接口、频道、使用和分发范围。请选择已获许可的场次。使用官方接口时，项目的配额问题通过 Google 的审核和扩展流程处理。[YouTube 服务条款](https://www.youtube.com/static?template=terms) · [YouTube API 开发者政策](https://developers.google.com/youtube/terms/developer-policies) · [配额扩展](https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits)

1. 在 YouTube 平台设置中显式选择网页直连模式，填写公开直播视频 ID、观看链接或频道主页。支持 `@handle`、`/channel/UC…`、`/c/…` 和 `/user/…` 形式的频道主页。
2. 点击连接聊天。频道输入会打开该频道的 `/live` 页面，视频输入会打开对应观看页。程序检查直播状态和公开可见性，按页面提供的 continuation 和等待时间，读取 `youtubei/v1/live_chat/get_live_chat` 的后续消息。此模式使用匿名网页上下文，主播账号授权仅供官方模式使用。
3. 普通聊天保留用户名、文本和表情。Super Chat 与贴纸保留网页显示的原始金额，包括币种符号。会员加入、里程碑与赠送会员按会员活动显示。礼物显示网页提供的名称或文字与原始单位。带有相同消息编号、相同赠礼人和递增次数的连击会更新原记录。撤回可按消息编号或作者匹配，重新连接前的消息也能匹配。断开后，程序会取消进行中的请求与轮询等待。
4. 看到自定义表情的文字简码后，可到「视图设置 → 表情包」选 YouTube，核对当前场次的视频 ID，再点「加载指定表情」。每次最多加载最近 24 张图片，保存在内存中约一小时。切换直播后需重新加载。手打的同名简码保留原文。

若频道尚未开播，控制台将等待重试。若页面要求登录或同意、直播为非公开、聊天已关闭，或页面结构与当前版本不兼容，控制台将提示处理。网页模式不会自动接管官方模式的失败连接。若出现限流，程序遵守网页返回的等待时间。可在原生聊天室中核对当前场次的状态。[YouTube 原生直播聊天](https://support.google.com/youtube/answer/2524549)

本地协议测试使用构造的匿名页面和聊天响应，覆盖频道到视频的跳转、读取续页、金额与会员事件、撤回、拒绝访问、限流及中止。网页协议可能随 YouTube 更新而变化，真实频道还需在获准范围内联调。[YouTube.js 聊天实现](https://github.com/LuanRT/YouTube.js/blob/main/src/parser/youtube/LiveChat.ts) · [yt-dlp 网页聊天实现](https://github.com/yt-dlp/yt-dlp/blob/master/yt_dlp/downloader/youtube_live_chat.py) · [公开的 Jewels 连击样例](https://github.com/ReSpOnSeSC2/sc2tools/blob/1c850f9997cc5a59730c47d56566e6a691d67384/apps/api/__tests__/multichat.test.js) · [礼物文字样例](https://github.com/GuiCraftBR-eu/YT-Chatterino/blob/8f14c2580770c2eb63c50b1fe52bc1dad360e87a/tests/v232.cpp)
