# YouTube 直播场次与聊天

要使用 YouTube 自己的聊天页面，在平台设置填写 11 位视频 ID、YouTube 直播链接或 `youtu.be` 短链接，点击「在 YouTube 打开原生聊天」。该链接在新窗口仅向官方 `www.youtube.com/live_chat` 传入视频 ID 和弹窗参数。阅读、登录和发言都在 YouTube 页面内完成，直播台不会读取页面内容。该入口可在未配置开发者项目时使用，聊天可用性取决于场次设置。[YouTube 实时聊天说明](https://support.google.com/youtube/answer/2524549)

使用主播自己的 Google Cloud 项目启用 YouTube Data API v3，完成桌面应用 OAuth 配置，然后授权拥有直播频道的 Google 账户。直播台默认请求 `youtube.readonly`。在控制台查找场次时，程序通过 `channels.list(mine=true)` 核对频道归属，分别枚举本频道正在直播和即将开播的场次，支持翻页。[配置步骤](platforms.md) · [官方场次列表](https://developers.google.com/youtube/data/reference/rest/v3/liveBroadcasts/list)

**场次选择。** 填入视频 ID 或直播链接会固定使用该场次。留空时，连接聊天及发送消息均查找当前已开播场次。只有一场符合条件的直播时才会自动选择；有多场时需从控制台指定一场。预约场次可以提前选定，聊天室开放后再接收消息。

**聊天读取。** 默认使用官方 gRPC `liveChatMessages.streamList`，携带最新续页标记重连。允许 REST 降级后，gRPC 服务不可用或未实现该方法时，会切换到 `liveChatMessages.list`。程序按响应的 `pollingIntervalMillis` 等待，遇到失效的续页令牌会从新页面恢复并按消息 ID 去重。Google 返回的权限和配额错误会在控制台提示处理。[gRPC 官方示例](https://developers.google.com/youtube/data/live/streaming-live-chat) · [官方 REST 轮询](https://developers.google.com/youtube/data/reference/rest/v3/liveChatMessages/list)

**公开聊天 API Key。** 选择此模式须填写自己的项目 API Key，并继续使用有效的主播 OAuth 授权验证频道归属。程序先检查视频属于授权频道且 `privacyStatus=public`，随后用 `x-goog-api-key` 请求公开聊天。此模式需要当前项目有可用配额。未列出、私密或属于其他频道的场次会在连接前被拒绝。密钥应通过平台设置存入凭据库。[官方认证方式](https://developers.google.com/youtube/data/live/streaming-live-chat)

**消息发送。** 主播显式启用发送并重新授权后，应用请求 `youtube.force-ssl`，可用 `liveChatMessages.insert` 向自己所选的活动聊天室发送文本。每次操作只提交一次；出现超时请在聊天室核对结果，避免重复发送。关闭发送开关立即禁用本机发送。若需收回已授予的权限，请在设置中撤销授权，再使用只读模式重新授权。[官方发送接口与权限](https://developers.google.com/youtube/data/reference/rest/v3/liveChatMessages/insert)

**推流参数。** 准备好 YouTube Studio 场次并绑定串流密钥后，允许读取推流设置。直播台从授权频道的 `liveBroadcasts` 获取该场次已绑定的 `boundStreamId`，再从同频道 `liveStreams` 读取当前 RTMP 接入点和串流名，优先 RTMPS。成功结果供本机凭据存储使用。没有绑定的场次会提示返回 Studio 完成设置。[liveBroadcast 资源](https://developers.google.com/youtube/data/reference/rest/v3/liveBroadcasts) · [liveStream 接入信息](https://developers.google.com/youtube/data/reference/rest/v3/liveStreams)

## 网页协议的接入条件

YouTube API 服务开发者政策 III.E.6 限制 API 客户端抓取 YouTube 应用和使用抓取所得的数据，III.D.1 和 III.D.3 规定了 API 项目与配额的使用要求。主播拥有频道或能在网页中看到聊天，并不能代替 YouTube 对应用访问方式的授权。此版本提供上面的官方接口。若项目取得 YouTube 明确授予的替代访问协议，需要记录授权主体、适用接口、展示范围、数据保留和请求速率，并以该协议完成独立的测试与发布审查。配额扩展可通过 Google 的合规审核与配额申请流程办理。[YouTube API 开发者政策](https://developers.google.com/youtube/terms/developer-policies) · [YouTube API 合规审核与配额扩展](https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits)
