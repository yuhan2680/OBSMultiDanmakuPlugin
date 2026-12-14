const englishCatalog: Record<string, string> = {
  表情目录: "Emote directory",
  公共表情包: "Global emotes",
  频道或指定集合: "Channel or set",
  加载指定表情: "Load selected emotes",
  "7TV 公开表情集链接或编号": "Public 7TV emote set link or ID",
  "YouTube 公开频道 ID": "Public YouTube channel ID",
  "FFZ 频道页面或登录名": "FFZ channel page or login",
  "BetterTTV 关联的 Twitch 数字编号": "Numeric Twitch ID linked to BetterTTV",
  表情集链接或公开编号不正确: "Check the set link or public ID",
  "允许向 {0} 查询「{1}」，仅用于 {2} 的本机显示？只填写你有权提供的公开资料。不会发送聊天或登录凭据。":
    "Look up “{1}” on {0} for local display in {2}? Only provide public details you have permission to share. No chat or login credentials will be sent.",
  "使用当前 Twitch 授权核对本人频道并加载频道表情？":
    "Verify your own channel and load its emotes using the current Twitch authorization?",
  "正在加载表情，请稍候…": "Loading emotes…",
  请确认向所选服务提供公开表情编号:
    "Confirm sharing the public reference with the selected service",
  "没有找到表情目录，请核对公开编号或频道":
    "Emote directory not found. Check the public ID or channel.",
  这个目录没有可显示的公开表情: "This directory has no eligible public emotes",
  "设置已变化，请重新核对聊天来源和保存权限":
    "Settings have changed. Reopen the chat controls and confirm the source and permission again.",
  "Kick 聊天约 23 小时后从内存清除。仅在拥有内容权利或获得 Kick 书面许可时保存，按许可期限删除文件。":
    "Kick chat expires from memory after about 23 hours. Save only if you own the rights or have written permission from Kick. Delete the file when your permission expires.",
  "Twitch 聊天会在约 23 小时后从内存清除。导出的文件需自行保管并按许可期限删除。":
    "Twitch chat is removed from memory after about 23 hours. Keep any exported files private and delete them when your permission expires.",
  "快手 · 获准的只读直连": "Kuaishou · Authorized read-only access",
  "无法核对快手公开直播、频道或访问权限":
    "Could not verify the Kuaishou public broadcast, channel or access rights",
  "快手评论未获准、已中断或场次改变，请重新核对许可":
    "Kuaishou comments were denied or interrupted, or the broadcast changed. Check permission again",
  "快手本场只读评论，断开后需重新确认":
    "Viewing Kuaishou comments for this broadcast. Confirm again after disconnecting",
  "Twitch 联播时，合并聊天仅供自己查看":
    "Keep combined chat private when simulcasting on Twitch",
  "在 OBS 预览中检查浏览器、窗口和显示器采集。请将其他平台的聊天、礼物和活动排除在 Twitch 画面之外。":
    "Check browser, window and display capture in OBS Preview. Keep chat, gifts and activity from other services off the Twitch broadcast.",
  "为 Twitch 观众提供同等的观看和互动体验。请勿引导他们去其他平台观看同一场直播。":
    "Give Twitch viewers equivalent quality and interaction. Do not direct them to watch the same stream elsewhere.",
  "查看 Twitch 联播规则": "Read Twitch simulcasting rules",
  "允许捕获可能让其他平台的聊天出现在 Twitch 画面中。请先检查 OBS 采集范围。仍要允许捕获吗？":
    "Other platforms’ chat could appear on Twitch. Check OBS capture sources first. Allow capture anyway?",
  "推流目标已更改，请关闭并重新打开目标设置。":
    "This output has changed. Close and reopen its settings.",
  免费试用: "Free trial",
  "累计 {0} 个月": "{0} mo total",
  "连续 {0} 个月": "{0} mo streak",
  "本次 {0} 个月": "{0} mo this time",
  "赠订 {0} 个月": "{0} mo gifted",
  "赠订 {0} 份": "Gift subs ×{0}",
  "{0} 人": "Viewers ×{0}",
  "徽章等级 {0} Bits": "{0} Bits badge",
  "连续 {0} 场": "Watch streak ×{0}",
  "{0} 频道积分": "{0} Channel Points",
  "{0} 个月": "{0} mo",
  "{0} 人获奖": "Winners ×{0}",
  "担任房管 {0} 个月": "{0} mo as a mod",
  "{0} 人获赠": "Recipients ×{0}",
  频道积分: "Channel Points",
  高亮消息: "Highlighted message",
  订阅专属发言: "Subscriber-only message",
  自定义奖励: "Custom reward",
  消息特效: "Message effect",
  放大表情: "Gigantified emote",
  公益捐款: "Charity",
  频道奖励: "Channel reward",
  互动特效: "Power-up",
  里程碑: "Milestone",
  "设置已更新，请重新粘贴直播链接或重新打开接入协议。":
    "Settings changed. Paste the room link again or reopen the chat protocol panel.",
  "虎牙 · 获准的只读直连": "Huya · Authorized read-only access",
  "虎牙直连仅限已获平台书面许可的本场公开直播，请核对后确认":
    "Huya direct access requires written permission for this public broadcast. Please verify before connecting.",
  "无法核对虎牙本场公开直播，请检查房间、开播状态和访问权限":
    "Could not verify this public Huya broadcast. Check the room, live status and access.",
  "虎牙连接已结束或场次有变化，请重新核对直播间和许可":
    "Huya disconnected or the broadcast changed. Verify the room and permission again.",
  "虎牙本场只读直连，断开后需重新确认":
    "Read-only access to this Huya broadcast. Reconfirm after disconnecting.",
  "TwitCasting · 获准的只读直连": "TwitCasting · Authorized read-only access",
  "无法核对 TwitCasting 的公开直播、频道或访问权限":
    "Could not verify the public TwitCasting broadcast, channel or access.",
  "TwitCasting 直连已中断或场次改变，请重新核对许可":
    "TwitCasting disconnected or the broadcast changed. Verify permission again.",
  "TwitCasting 本场只读直连，断开后需重新确认":
    "Read-only access to this TwitCasting broadcast. Reconfirm after disconnecting.",
  "请在房间旁点击「核对并连接」，确认本场已获平台书面许可":
    "Choose Verify and connect next to the room and confirm written permission for this broadcast.",
  只读直连须先确认本场已获平台书面许可:
    "Confirm the platform’s written permission for this broadcast before connecting.",
  "已获得 {0} 的书面许可，允许本工具直连房间 {1}，读取本场公开弹幕和礼物？没有许可请取消。":
    "Do you have written permission from {0} for this tool to connect directly to room {1} and read public comments and gifts during this broadcast? Cancel if you do not.",
  "17LIVE · 官方 OBS 插件联动": "17LIVE · Official OBS plugin",
  "17LIVE · 获准的只读直连": "17LIVE · Read-only with permission",
  "请核对 17LIVE 公开房间和本场书面许可":
    "Check the public 17LIVE room and written permission for this stream.",
  "17LIVE 访客连接中断，请重新核对本场直播":
    "17LIVE guest connection closed. Verify the current broadcast again.",
  "请在房间内粘贴本场 17LIVE 插件的 Chat URL，核对后连接":
    "Paste this session’s 17LIVE Chat URL in the room panel, verify it and connect.",
  "请检查 17LIVE 官方插件的本机 Chat URL":
    "Check the local Chat URL from the 17LIVE plugin.",
  "请核对 17LIVE 官方插件的本场 Chat URL，保持 OBS 聊天窗口打开：operator action required":
    "Check this session’s Chat URL and keep the official 17LIVE OBS chat open.",
  "17LIVE 插件连接或场次已改变，请重新核对并连接：operator action required":
    "17LIVE connection or session changed. Verify the room and reconnect.",
  "已连接 17LIVE 插件，等待本场聊天":
    "17LIVE plugin connected. Waiting for chat.",
  "来自本机 17LIVE 官方插件，房间已手动核对":
    "Via the 17LIVE OBS plugin. Room checked manually.",
  "切换 Twitch 聊天协议需要重新授权，请确认后重试。":
    "Changing the Twitch chat protocol requires a new authorization. Confirm the change and try again.",
  "请填写 Twitch 应用 Client ID 并授权。仅获得书面许可的客户端可使用访客 IRC。":
    "Enter your Twitch client ID and authorize. Guest IRC requires prior written permission for this client.",
  "AcFun 已终止当前访客连接，请到直播间核对访问权限：operator action required":
    "AcFun ended this guest connection. Check access in the live room.",
  "该斗鱼房间有访问限制，请在平台网页核对：operator action required":
    "This DouYu room is restricted. Check access on DouYu.",
  "分享文本里有多个网址，请一次只粘贴一个直播间链接":
    "Paste one live room link at a time.",
  "SHOWROOM 仅支持无需付费或年龄验证的公开直播，请在原站核对访问条件：operator action required":
    "This SHOWROOM stream requires payment or age verification. Check the viewing requirements on SHOWROOM.",
  赠送订阅: "Gifted a subscription",
  "SOOP 官方聊天室": "SOOP broadcaster chat",
  "Picarto · 官方机器人": "Picarto · Official bot",
  "Owncast · 官方签名回调": "Owncast · Signed webhooks",
  "Owncast · 匿名访客直连": "Owncast · Anonymous guest",
  "请核对 Owncast 域名，确认允许创建匿名访客并显示进出房提示":
    "Verify this Owncast domain and allow an anonymous guest with possible join and leave notices.",
  "请确认 Owncast 域名和创建匿名访客的权限":
    "Verify your Owncast domain and permission to create a guest.",
  "请使用允许匿名访客、无需登录的公开 Owncast 聊天室":
    "Use a public Owncast chat that allows anonymous guests without signing in.",
  "Owncast 访客已断开，重新核对后可再连接":
    "Owncast guest disconnected. Verify again to reconnect.",
  "Rumble · 官方直播 API": "Rumble · Live Stream API",
  "Picarto · 获准的只读直连": "Picarto · Read-only with permission",
  "Rumble · 获准的只读直连": "Rumble · Read-only with permission",
  "Rumble 聊天已断开，请在确认许可后重连":
    "Rumble chat disconnected. Confirm permission before reconnecting.",
  "请核对 Rumble 公开聊天室和本场书面许可":
    "Check the public Rumble chat and your written permission for this stream.",
  "请核对 Rumble 直播 API 网址、所选账号和直播间":
    "Check your Rumble Live Stream API URL, account and broadcast.",
  "Rumble 请求频率过高，请稍后再连接":
    "Rumble rate limit reached. Reconnect later.",
  "Rumble 直播 API 暂时无法访问":
    "Rumble Live Stream API is temporarily unavailable.",
  "请从 Rumble 账户设置复制完整的直播 API 网址":
    "Copy the entire Live Stream API URL from Rumble account settings.",
  "未能取得 Rumble 聊天室编号，请复制弹出聊天室或嵌入播放器链接":
    "Unable to identify Rumble chat. Copy the pop-up chat or embedded player link.",
  "Altstream · 官方实时事件": "Altstream · Official live events",
  "Altstream 公开频道链接或名称": "Public Altstream channel URL or name",
  "当前 Owncast 房间": "Current Owncast site",
  "当前 Kick 频道": "Current Kick channel",
  "当前 AcFun 直播间": "Current AcFun room",
  "当前 CHZZK 频道": "Current CHZZK channel",
  "当前 SHOWROOM 房间": "Current SHOWROOM room",
  "请先在当前 SHOWROOM 房间收到带图礼物":
    "Wait for a gift with artwork in the current SHOWROOM room.",
  "加载 SHOWROOM 房间「{0}」最近收到的礼物图？仅在获准时继续。最多向 SHOWROOM 图片服务请求 24 张公开图片，不发送房间号、评论或登录凭据。":
    "Load recent gift icons for SHOWROOM room “{0}”? Proceed only if permitted. Requests up to 24 public images from SHOWROOM without sending the room ID, messages or login credentials.",
  "请先接收当前 CHZZK 频道的原生表情":
    "Receive a native emote in the current CHZZK channel first.",
  "加载 CHZZK 频道「{0}」最近出现的表情？仅在获准时继续。最多向 Naver 图片服务请求 24 张图片，订阅表情的路径包含频道编号。不会发送聊天或登录凭据。":
    "Load recent emotes for CHZZK channel “{0}”? Proceed only if permitted. Requests up to 24 images from Naver. Subscription image paths include the channel ID. No chat content or login credentials are sent.",
  "请先接收当前 AcFun 直播间的富文本表情或带图礼物":
    "Wait for a rich-text emote or a gift with an image in this AcFun room.",
  "加载 AcFun 直播间「{0}」最近的富文本表情和礼物图？仅在获准时继续。合计最多请求 24 张公开图片，不发送房间号、弹幕或登录凭据。":
    "Load recent emotes and gift images for AcFun room “{0}”? Continue only if permitted. Requests up to 24 public images in total. No room ID, chat or login credentials are sent.",
  当前斗鱼直播间: "Current DouYu room",
  请先在当前斗鱼直播间收到带图礼物:
    "Wait for a gift with an image in this DouYu room.",
  "加载斗鱼直播间「{0}」最近收到的礼物图？仅在获准时继续。最多向斗鱼图片服务请求 24 张公开图片，不发送房间号、评论或登录凭据。":
    "Load recent gift images for DouYu room “{0}”? Continue only if permitted. Requests up to 24 public images from DouYu. No room ID, chat or login credentials are sent.",
  "当前 YouTube 直播": "Current YouTube live video",
  "请先在本场 YouTube 网页聊天中接收自定义表情":
    "Wait for a custom emote in this video's YouTube web chat.",
  "加载 YouTube 直播「{0}」的自定义表情？仅在获准时继续。最多向 YouTube 图片服务请求 24 张图片，不发送视频编号、聊天内容或账号凭据。":
    "Load custom emotes from YouTube video “{0}”? Continue only if permitted. Requests up to 24 images from YouTube. No video ID, chat content or account credentials are sent.",
  当前哔哩哔哩房间: "Current Bilibili room",
  请先接收当前哔哩哔哩房间的表情弹幕或带图礼物:
    "Wait for an emote or a gift with an icon in this Bilibili room first.",
  "加载哔哩哔哩房间「{0}」最近出现的表情和礼物图？最多向哔哩哔哩图片服务发送 24 个图片编号，不会发送房间号、弹幕或凭据。":
    "Load recent emotes and gift icons in Bilibili room “{0}”? Only up to 24 image IDs go to Bilibili’s image service. The room number, chat and credentials stay private.",
  "请先添加对应的 Kick 频道": "Add the matching Kick channel first.",
  "请先通过 Kick 官方事件或只读直连接收带原生表情的聊天":
    "Wait for a native emote in Kick's official events or public chat before loading.",
  "从 Kick 加载频道「{0}」最近出现的原生表情？最多向 Kick 图片服务发送 24 个表情编号，不会发送频道名、评论或凭据。":
    "Load recent native emotes for Kick channel “{0}”? Up to 24 emote IDs go to Kick’s image service. The channel name, messages and credentials stay here.",
  "请先添加对应的 Owncast 房间": "Add the matching Owncast room first.",
  "Altstream · 官方轮询": "Altstream · Official polling",
  "Altstream 仅能接收允许访问且无年龄限制的公开直播，请在原站核对频道":
    "Check the channel on Altstream. Only accessible public streams without age restrictions are supported.",
  "Altstream 请求过于频繁，请稍后再试":
    "Altstream rate limit reached. Try again later.",
  "Altstream 聊天连接中断": "Altstream chat disconnected",
  "Picarto 未开放此频道或机器人授权无效，请核对本人的公开频道与令牌":
    "Check that you own this public Picarto channel and your bot token is valid.",
  "Picarto 聊天连接中断": "Picarto chat disconnected",
  "Picarto 访客连接不可用，请核对本场许可与公开状态":
    "Picarto guest access is unavailable. Check permission and public access for this broadcast.",
  "Picarto 仅供实时显示，无法导出聊天记录":
    "Picarto chat is for live display only and cannot be exported.",
  "SOOP 未开放此房间或授权已失效，请核对频道与访问权限":
    "SOOP denied access or the grant expired. Check the channel and permissions.",
  送出星气球: "Sent Star Balloons",
  送出视频星气球: "Sent video Star Balloons",
  送出广告气球: "Sent Ad Balloons",
  "CiMe 官方事件": "CiMe official events",
  "VK Video Live · 获准的只读直连":
    "VK Video Live · Approved read-only connection",
  "VK Video Live · 官方聊天": "VK Video Live · Official chat",
  "VK Video Live 授权未完成，请核对 Client ID 与回调地址":
    "VK Video Live sign-in failed. Check the Client ID and callback URL.",
  "VK Video Live 未开放此权限，请核对频道与授权范围":
    "VK Video Live denied access. Check the channel and requested permissions.",
  "请使用当前 VK Video Live 频道的主播账号授权":
    "Authorize with the owner account for this VK Video Live channel.",
  "暂时无法连接 VK Video Live 官方接口":
    "The VK Video Live API is temporarily unavailable.",
  "VK Video Live 请求过于频繁，请稍后重试":
    "VK Video Live rate limit reached. Try again later.",
  "VK Video Live 聊天超过最近 200 条的读取范围，可能漏收，请重新连接":
    "VK Video Live chat exceeded the last 200 messages. Some may be missing. Reconnect to resume.",
  "VK Video Live 访客连接已结束，请核对公开频道与本场许可":
    "VK Video Live guest connection ended. Check the public channel and permission for this session.",
  "请重新授权 VK Video Live 并勾选读取推流码":
    "Select stream key access and authorize VK Video Live again.",
  "VK Video Live 只需要应用的 Client ID，请勿提供应用密钥或用户令牌":
    "VK Video Live only needs your app’s Client ID. Do not enter a client secret or access token.",
  "CiMe 授权未完成，请核对应用和回调地址":
    "CiMe authorization was not completed. Check the app and callback URL.",
  "CiMe 权限不足，请核对应用的读取权限并重新授权":
    "Check your CiMe app’s read permissions and authorize again.",
  "CiMe 主播账号与当前直播间不一致":
    "Your CiMe creator account does not match this room.",
  "CiMe 已连接，仅接收已授权的事件":
    "CiMe connected. Only authorized events will appear.",
  "CiMe 请求过于频繁，请稍后重试": "CiMe rate limit reached. Try again later.",
  "CiMe 会话已在使用": "CiMe session already in use",
  "主播授权已失效，请重新授权":
    "Your creator authorization is no longer valid. Sign in again.",
  "请先停用该路转推，再更换频道、协议或推流信息。":
    "Disable this output before changing the channel, protocol or ingest details.",
  "主播频道或授权已更改，请刷新后重试。":
    "The channel or authorization changed. Refresh and try again.",
  "请先读取主播推流信息并确认传输方式。":
    "Fetch the stream key and confirm the transport first.",
  "主播授权已到期，请重新授权":
    "Your creator authorization expired. Sign in again.",
  未知操作: "Unknown action",
  "授权失败，请检查应用设置并重新授权":
    "Authorization failed. Check the app settings and try again.",
  平台没有返回可用推流密钥: "The platform did not return a usable stream key.",
  "CHZZK 聊天已连接，部分赞助或订阅事件不可用。":
    "CHZZK chat is connected. Some donations or subscriptions are unavailable.",
  "CHZZK 聊天订阅超时": "CHZZK chat subscription timed out.",
  "CHZZK 聊天心跳超时": "The CHZZK chat server stopped responding.",
  "CHZZK 聊天连接已断开": "CHZZK chat disconnected.",
  "CHZZK 频道当前未开播": "This CHZZK channel is offline.",
  "CHZZK 房间受限或已关闭聊天，请在平台核对":
    "This CHZZK room is restricted or chat is off. Check on CHZZK.",
  "CHZZK 未授权所需权限，请核对应用和主播账号":
    "CHZZK authorization failed. Check the app and creator account.",
  "CHZZK 未授予该项权限，请核对应用范围":
    "This permission is missing. Check your CHZZK app scopes.",
  "CHZZK 授权频道与当前直播间不一致":
    "The authorized CHZZK channel does not match this room.",
  "暂时无法连接 CHZZK 官方接口":
    "Unable to reach the CHZZK API. Try again later.",
  "CHZZK 请求过于频繁，请稍后重试": "Too many CHZZK requests. Try again later.",
  "CHZZK 官方接口暂时不可用": "The CHZZK API is temporarily unavailable.",
  "CHZZK 官方事件": "CHZZK official events",
  订阅了频道: "Subscribed to the channel",
  "请先勾选读取 Twitch 推流密钥并重新授权":
    "Enable permission to read the Twitch stream key and authorize again.",
  此平台暂不提供已授权的推流信息接口:
    "Authorized stream key lookup is unavailable for this platform.",
  "请输入 1 至 500 个字符": "Enter 1 to 500 characters.",
  该平台当前授权的接收接口未提供发送能力:
    "The authorized connection for this platform cannot send messages.",
  请在此平台设置中启用发送权限并完成授权:
    "Enable sending in this platform's settings and authorize it.",
  请重新打开平台设置并确认直播间:
    "Reopen the platform settings and verify the room.",
  "请选择单个平台、文件格式并确认导出":
    "Select one platform and a file format, then confirm the export.",
  "请先填写 Kick 应用凭据": "Enter the credentials for your Kick app first.",
  "请先填写有效的 Kick Client ID 和 Client Secret。":
    "Enter a valid Kick Client ID and Client Secret.",
  "请先停用 Kick 转推，再更换频道或移除直播间。":
    "Disable the Kick output before changing or removing this channel.",
  "Kick 频道或推流信息已更改，请刷新后重试。":
    "The Kick channel or key changed. Refresh and try again.",
  "Kick 授权无效或已到期，请重新授权":
    "Your Kick authorization is invalid or expired. Sign in again.",
  "Kick 授权已取消或超时，请重新授权。":
    "Kick authorization was canceled or timed out. Please try again.",
  "Kick 取码失败，请核对应用与主播授权。":
    "Kick could not return your stream key. Check the app and creator permissions.",
  "Kick 未授予频道和推流码读取权限":
    "Kick did not grant channel and stream key access.",
  "暂时无法连接 Kick 频道服务": "The Kick channel service is unavailable.",
  "Kick 未返回频道信息，请检查授权范围和直播资格":
    "Kick returned no channel. Check your permissions and eligibility to stream.",
  "Kick 授权频道与当前直播间不一致，请核对账号":
    "The authorized Kick channel does not match this room. Check your account.",
  "Kick 未返回可用的安全推流地址与密钥，请检查权限或手动设置":
    "Kick did not return a valid RTMPS address and key. Check permissions or set up a manual output.",
  "授权已失效，请核对 OAuth 应用并重新授权":
    "Authorization failed. Check your OAuth app and try again.",
  "授权未获同意，请重新授权": "Permission was declined. Try signing in again.",
  "授权已取消或超时，请重新授权":
    "Authorization was canceled or timed out. Try again.",
  "无法打开系统浏览器，请检查默认浏览器":
    "Could not open your system browser. Check your default browser.",
  "Kick 部分礼物频道不可用，仍可接收聊天。":
    "Some Kick gift feeds are unavailable. Chat is still connected.",
  "TwitCasting 主播授权已到期，请重新授权":
    "Your TwitCasting creator grant expired. Authorize again.",
  "TwitCasting 主播授权已到期，请重新授权：operator action required":
    "Your TwitCasting creator grant expired. Authorize again.",
  "TwitCasting · 主播授权评论和礼物":
    "TwitCasting · Authorized comments and gifts",
  无法在系统浏览器中打开授权页:
    "Could not open authorization in your system browser.",
  "无法在系统浏览器中打开授权页：operator action required":
    "Could not open authorization in your system browser.",
  "请先保存 TwitCasting 应用凭据和频道：operator action required":
    "Save your TwitCasting app credentials and channel first.",
  "TwitCasting 未完成授权，请重新发起：operator action required":
    "TwitCasting access was not granted. Try again.",
  "TwitCasting 授权服务暂不可用：operator action required":
    "TwitCasting authorization is temporarily unavailable.",
  "TwitCasting 换取令牌失败，请核对应用密钥和回调地址：operator action required":
    "TwitCasting could not issue a token. Verify the app secret and callback URL.",
  "TwitCasting 授权账号或应用与当前频道不一致，请核对后重试：operator action required":
    "Check that your TwitCasting account and registered app match the selected channel.",
  "TwitCasting 无法获取推流信息，请检查 Broadcast 权限和直播资格：operator action required":
    "TwitCasting ingest unavailable. Check Broadcast permission and streaming eligibility.",
  "TwitCasting 没有返回可用的推流地址和密钥：operator action required":
    "TwitCasting did not return a usable ingest URL and key.",
  "TwitCasting 推流频道与当前授权不一致：operator action required":
    "TwitCasting returned a different channel from the one authorized.",
  "TwitCasting 未找到对应的授权资源，请核对权限：operator action required":
    "The authorized TwitCasting resource was not found. Check access.",
  "TwitCasting 配额已用尽，请稍后重试或手动选择浏览器扩展：operator action required":
    "TwitCasting quota reached. Retry later or choose the browser extension.",
  "请核对 TwitCasting 应用凭据和读取权限：operator action required":
    "Verify the TwitCasting app credentials and Read permission.",
  "仅支持公开的 TwitCasting 直播间：operator action required":
    "Only public TwitCasting broadcasts are supported.",
  "请配置 TwitCasting 只读应用：operator action required":
    "Configure a TwitCasting app with Read permission.",
  载入最新设置: "Reload settings",
  "设置已更新，请载入最新设置后再操作。":
    "Settings changed. Reload them before continuing.",
  "请等待设置保存完成。": "Wait for the current save to finish.",
  "载入最新设置将放弃当前未保存的修改。继续吗？":
    "Reloading will discard unsaved changes. Continue?",
  "更改应用 ID 或成功重新授权会清除旧授权取得的推流信息，并停用该路转推。请重新核对频道后再启用。继续吗？":
    "Changing the client ID or completing a new grant will remove stream settings from the previous grant and stop this output. Check the channel before enabling it again. Continue?",
  "已取消保存，授权与推流信息保持不变。":
    "Save cancelled. Authorization and stream settings are unchanged.",
  "已取消授权。": "Authorization cancelled.",
  "确认替换已保存的推流地址和密钥？正在运行的转推不会自动换台，请停用后再启用以使用新设置。":
    "Replace the saved stream URL and key? Live outputs keep their current destination. Disable and re-enable this output to apply the new settings.",
  "确认替换已保存的推流地址和密钥？正在运行的转推不会自动换台。如果需要重新授权，成功后会停用使用旧授权推流信息的目标，请核对后再启用。":
    "Replace the saved stream URL and key? Live outputs will not switch destinations automatically. A new grant stops outputs using the old grant’s stream settings. Check the channel before enabling the output again.",
  "授权取得 · 留空保留原值": "From OAuth · Leave blank to keep",
  "撤销此平台授权？将断开聊天并清除本机消息。如有自动取得的推流信息，会立即停用该路转推并清除自动取得的字段，即使平台暂时无法确认。手填值与旧版未标记的值会保留。":
    "Revoke access for this platform? Chat will disconnect and its local messages will be cleared. If stream settings came from OAuth, this output will stop and those fields will be removed immediately, even if the provider is unavailable. Manual entries and older unmarked values will be kept.",
  "无法读取授权令牌，未向平台申请撤销。请检查凭据库或前往平台账号设置：operator action required":
    "Could not read the token. No revocation request was sent. Check your credential store or the provider’s account settings.",
  "未收到平台的撤销确认，请检查网络后重试：operator action required":
    "The provider did not confirm revocation. Check your connection and try again.",
  "平台未确认撤销，请在平台账户的应用权限中检查：operator action required":
    "Revocation is unconfirmed. Check app permissions in the provider’s account settings.",
  "平台已回复，但本机令牌清理失败。请检查凭据库并手动清除：operator action required":
    "The provider responded, but local token removal failed. Check your credential store and clear the token manually.",
  "平台提示令牌已失效，本机令牌已清除。请在平台账号中核对授权：operator action required":
    "The provider reported an invalid token. The local token was removed. Check app access in your account.",
  请等待当前授权操作结束后再获取推流信息:
    "Wait for the current authorization request to finish before fetching stream settings.",
  核对并连接: "Verify and connect",
  "请在 TikFinity 核对频道，再点击房间旁的「核对并连接」":
    "Check the channel in TikFinity, then use Verify and connect next to the room.",
  "TikFinity · 第三方桌面工具": "TikFinity · Third-party desktop app",
  "已在本机 TikFinity 连接 @{0} 并获准读取本场互动？若频道不一致，请先在 TikFinity 中切换。":
    "Have you connected to @{0} in TikFinity Desktop with permission to receive these events? Switch to the correct channel there before continuing.",
  "请启动本机 TikFinity、核对频道并重新连接":
    "Start TikFinity Desktop, verify the channel and reconnect",
  "已连接本机 TikFinity，等待互动":
    "Connected to TikFinity Desktop. Waiting for events.",
  "TikFinity 已断开，请重新核对频道":
    "TikFinity disconnected. Recheck the channel.",
  "来自本机 TikFinity，频道已手动确认":
    "Receiving TikFinity events for a manually verified channel",
  "TikFinity 的频道或场次已更改，请核对后重新连接":
    "The TikFinity channel or broadcast has changed. Verify before reconnecting.",
  "本机接收 · 自有授权应用": "Local input · Your authorized app",
  "N Air · 官方工具 HTTP 联动": "N Air · HTTP integration",
  等待本场已配对的本机应用发送消息:
    "Waiting for events from the paired local app",
  已收到本机应用的消息: "Receiving local app events",
  请先连接对应的本机接收方式: "Connect the matching local input first",
  本机接收设置无效: "Invalid local input settings",
  无法开启本机接收端口: "Cannot open the local input port",
  本机接收服务已退出: "The local input has stopped",
  "本场配对已到期，请重新连接": "Pairing expired. Please reconnect.",
  "本机表情图片合计最多 12 MiB": "Local emotes can take up to 12 MiB in total",
  适用平台: "Use on",
  "为 {1} 加载 {0} 公共表情包？有缓存时会复用本机图片。":
    "Load the {0} global emotes for {1}? Cached images can be reused.",
  "虎牙 · 主播小程序": "Huya · Broadcaster mini app",
  "抖音 · 获批玩法互动": "Douyin · approved interactions",
  "快手 · 获批玩法互动": "Kuaishou · approved interactions",
  "已连接接收服务，等待已授权的互动消息":
    "Receiver ready. Waiting for an authorized event.",
  正在接收已授权的互动消息: "Receiving authorized events",
  "点击穿透时自动恢复置顶。按 Ctrl+Alt+F9 可手动恢复，独占全屏建议改为无边框。":
    "Click-through overlays restore their position automatically. Press Ctrl+Alt+F9 to bring them forward. Use borderless mode for games.",
  "置顶快捷键不可用。点击穿透时会自动恢复置顶，也可重新应用设置。":
    "The raise shortcut is unavailable. Click-through overlays recover automatically. You can also apply settings again.",
  "聊天已连接，部分互动事件未获订阅":
    "Chat connected. Some activity subscriptions were unavailable.",
  "请核对合作服务器和配对密钥：operator action required":
    "Check your partner server URL and pairing key.",
  "请核对合作服务器配对、房间授权和现有连接：operator action required":
    "Check the server pairing, room access and any other active connection.",
  "合作服务返回了错误的直播间：operator action required":
    "The partner server returned a different room.",
  "Kick 官方事件": "Kick official events",
  请填写合作服务器生成的配对密钥:
    "Enter the pairing key generated by your partner server.",
  "官方事件连接中断，正在恢复": "Restoring the event connection",
  "积压过多，已跳过部分旧事件":
    "Some older events were skipped while catching up.",
  实时评论与礼物: "Live comments and gifts",
  "官方 API v2": "Official API v2",
  只读直连: "Read-only direct",
  评论轮询: "Comment polling",
  浏览器扩展: "Browser extension",
  请配置本平台的官方接口凭据:
    "Configure this platform’s official API credentials.",
  消息已撤回: "Message deleted",
  该平台不支持所选聊天协议:
    "This platform does not support the selected protocol.",
  平台接口凭据格式无效: "Invalid API credentials format.",
  "直播间或协议已更改，请重新打开设置":
    "Room or protocol changed. Reopen settings.",
  "请同时填写本平台的两项凭据，或同时留空保留原值":
    "Enter both fields, or leave both empty to keep the current credentials.",
  合作应用开播: "Go live with an approved partner app",
  "仅适用于获得专项批准的合作应用。请使用自己的服务器，普通主播可直接粘贴上方推流地址。":
    "For approved partner apps with a private server. Most streamers can paste their stream URL above.",
  合作服务器: "Partner server",
  服务器配对密钥: "Server pairing key",
  "只用于本次配对，请勿填写 B 站应用密钥。":
    "For this pairing only. Never enter the Bilibili app secret here.",
  "我已取得本应用的专项开播许可，并信任此服务器。":
    "This app has Bilibili live approval and I trust this server.",
  在浏览器授权: "Authorize in browser",
  "请确认应用已获批，并填写服务器配对密钥":
    "Confirm approval and enter your server pairing key.",
  "正在连接合作服务器…": "Connecting to partner server…",
  "请在系统浏览器中确认哔哩哔哩账号。":
    "Confirm your Bilibili account in your browser.",
  "用哔哩哔哩手机客户端扫码确认本场，切勿分享二维码。":
    "Scan in the Bilibili mobile app. Keep this QR code private.",
  "扫码成功。请核对账号和分区，确认后平台会立即开播。":
    "Scan confirmed. Check the account and category. Confirming starts a real broadcast.",
  "正在向平台申请开播，请勿重复操作。": "Requesting a broadcast. Please wait.",
  "本场推流码仅在内存中保留。停止转推不会下播，结束本场或退出程序会请求下播。":
    "The stream key stays in memory. Stopping the relay leaves the broadcast open. Ending the show or exiting the app requests a stop.",
  "正在结束本场…": "Ending this broadcast…",
  授权未完成: "Authorization incomplete",
  请检查直播中心: "Check your Live Center",
  "合作开播 · 本场推流码已就绪": "Partner broadcast · Stream key ready",
  "合作开播 · 请打开设置查看": "Partner broadcast · Open settings",
  "本场直播状态已更改，请查看最新状态后重试":
    "The broadcast has changed. Check its current status and try again.",
  "启用本场哔哩哔哩输出？OBS 画面和声音将转发至 {0}。":
    "Enable Bilibili output for this broadcast? OBS video and audio will be sent to {0}.",
  "{0} · 分区 {1}": "{0} · Category {1}",
  本场开播二维码: "Broadcast approval QR code",
  确认开播并取得推流码: "Go live and fetch stream key",
  "立即在账号 {0}、分区 {1} 开播？取得推流码后仍需单独启用输出。":
    "Go live now as {0} in category {1}? You will enable the output separately.",
  暂停本场输出: "Pause output",
  启用本场输出: "Enable output",
  结束本场并下播: "End broadcast",
  取消本场授权: "Cancel this request",
  "停止本机哔哩哔哩输出并请求平台下播？":
    "Stop Bilibili output and request the platform to end the broadcast?",
  移除本场记录: "Dismiss this broadcast",
  "请先在直播中心确认已下播。仅移除合作记录，继续？":
    "Check Live Center first. This only removes the session record. Continue?",
  "未确认哔哩哔哩互动项目是否已启动，请在开放平台检查场次状态":
    "Bilibili did not confirm the project start. Check the Open Platform.",
  "上次互动场次未确认结束，请先在哔哩哔哩开放平台核对，再点击连接":
    "The previous Bilibili project may still be active. Check the Open Platform before connecting again.",
  "场次或设置已变化，请重新核对后再连接":
    "The project or settings changed. Check again before reconnecting.",
  "已经在哔哩哔哩开放平台确认上次互动场次已结束，继续连接吗？":
    "Have you checked the Bilibili Open Platform and confirmed the previous project has ended? Connect again?",
  "哔哩哔哩项目结束请求未确认，请在开放平台检查场次状态":
    "Bilibili did not confirm the end request. Check the project on the Open Platform.",
  "哔哩哔哩未返回有效场次编号，请在开放平台检查场次状态":
    "Bilibili did not return a valid project ID. Check the project on the Open Platform.",
  请先停用哔哩哔哩的手动推流目标: "Disable manual Bilibili output first.",
  请先结束或取消当前哔哩哔哩合作开播:
    "End or cancel the current Bilibili partner broadcast first.",
  "请填写合作服务器的 HTTPS 域名，不要包含路径、参数或账号":
    "Use the server's HTTPS origin without paths, parameters or credentials.",
  合作服务器端口无效: "Invalid partner server port.",
  "合作服务暂不可用，请检查服务器地址和网络连接":
    "Partner service unavailable. Check the server address and connection.",
  "合作会话已失效，请核对平台状态后重新授权":
    "Session expired. Check the platform before authorizing again.",
  "合作服务未接受操作，请核对配对密钥、审批与会话状态":
    "Partner service declined. Check pairing, approval and session state.",
  "无法打开哔哩哔哩授权页，请检查默认浏览器":
    "Could not open Bilibili authorization. Check your default browser.",
  "无法确认下播，请重试或在直播中心确认已下播再移除本场":
    "Could not verify the end. Retry or check Live Center before dismissing.",
  "开播状态未知，已停用本机输出。请在直播中心核对状态":
    "Broadcast status unknown. Local output disabled. Check Live Center.",
  "合作服务返回的场次不匹配，请核对直播中心":
    "Broadcast mismatch. Check Live Center.",
  "未能授权或开播，请核对账号、合作权限与身份验证":
    "Could not authorize or go live. Check the account, permissions and identity verification.",
  "开播结果未知，请在直播中心核对，勿重复开播":
    "Result unknown. Check Live Center before attempting another start.",
  "已开播，但推流地址无效或已更改，请结束本场":
    "The broadcast started but the ingest URL is invalid or changed. End this broadcast.",
  导出失败: "Export failed",
  暂停: "Pause",
  继续: "Resume",
  更多: "More",
  导出格式: "Export format",
  导出: "Export",
  断开: "Disconnect",
  连接: "Connect",
  斗鱼: "DouYu",
  抖音: "Douyin",
  虎牙: "Huya",
  快手: "Kuaishou",
  ニコニコ生放送: "Niconico Live",
  "正在读取 NicoNico 公开节目页": "Opening the public NicoNico program page",
  "正在连接 NicoNico 节目服务": "Connecting to the NicoNico program",
  "正在等待 NicoNico 评论流": "Waiting for NicoNico comments",
  "暂时无法读取直播间页面，请检查网络和链接，稍后自动重试":
    "Could not load the live page. Check the link and your connection. Retrying shortly.",
  "暂时无法读取平台数据，请检查网络，稍后自动重试":
    "Could not read the platform response. Check your connection. Retrying shortly.",
  "暂时无法连接聊天室，稍后自动重试":
    "Could not connect to chat. Retrying shortly.",
  "平台服务暂时不可用，稍后自动重试":
    "The platform is temporarily unavailable. Retrying later.",
  "平台限流，将按平台要求等待后重试":
    "Rate limited. Waiting for the platform’s retry window.",
  "无法识别这个直播间，请检查平台和观看链接":
    "Room not recognized. Check the platform and viewing link.",
  "请复制 YouTube 直播视频或频道链接":
    "Copy the YouTube live video or channel link.",
  "频道主页需使用网页只读模式，也可以粘贴本场视频链接。":
    "Channel pages use read-only web chat. You can also paste this broadcast’s video link.",
  请先选择对应的浏览器聊天室: "Select the matching browser chat room first.",
  等待扩展发送公开评论: "Waiting for the extension to send public comments",
  控制台连接已结束: "Console connection ended",
  "浏览器接收已结束，请重新开启":
    "Browser reception ended. Enable it again to resume.",
  已收到浏览器评论: "Receiving browser comments",
  未找到可用的聊天源: "No chat source is available.",
  请在浏览器中打开平台并选择获准读取的评论区:
    "Open the platform in your browser and select a comment section you have permission to read.",
  "直播间已更改，请重新选择": "The room changed. Select it again.",
  未知的聊天室操作: "Unknown chat room action.",
  "YouTube 公开聊天页格式无法识别，请检查原生聊天室或更新应用：operator action required":
    "YouTube changed its public chat page. Check native chat or update the app.",
  "YouTube 要求登录、同意或限制了网页访问，请在原生页面查看：operator action required":
    "YouTube requires sign-in or consent, or has restricted this page. Open native chat.",
  "YouTube 网页直播聊天已结束：chat ended": "YouTube live web chat ended.",
  "YouTube 网页暂时限流：平台限流":
    "YouTube is temporarily rate-limiting web chat.",
  "未找到 YouTube 频道、直播或聊天页，请检查链接：operator action required":
    "YouTube channel, stream or chat page not found. Check the link.",
  "YouTube 拒绝了网页聊天参数，请检查直播后重新连接：operator action required":
    "YouTube rejected the web chat request. Check the stream and reconnect.",
  "请填写直播视频 ID 或频道主页：operator action required":
    "Enter the live video ID or channel page.",
  "频道当前没有可读取的公开直播：等待平台开播":
    "Waiting for a public live stream on this channel.",
  "频道直播尚未开始：等待平台开播": "Waiting for this channel to go live.",
  "频道当前没有可读取的直播：等待平台开播":
    "Waiting for an available stream on this channel.",
  "该视频没有直播聊天：operator action required":
    "This video has no live chat.",
  "公开直播未提供聊天，请检查 YouTube 原生聊天室：operator action required":
    "The public stream does not provide chat. Check the native YouTube chat.",
  "Niconico 未开放该节目的匿名访问，请检查节目权限：operator action required":
    "Niconico has not enabled anonymous access for this program. Check its permissions.",
  "Niconico 返回的直播协议格式无效：operator action required":
    "Niconico returned an unsupported live chat format.",
  "Niconico 节目已结束：chat ended": "This Niconico program ended.",
  "请输入以 lv 开头的 Niconico 节目 ID：operator action required":
    "Enter a Niconico program ID beginning with lv.",
  "Niconico 暂时限制请求频率：平台限流":
    "Niconico is temporarily rate-limiting requests.",
  "未找到该节目或评论场次已过期：operator action required":
    "Program not found or chat session expired.",
  "Niconico 节目尚未开播：等待平台开播":
    "Waiting for the Niconico program to begin.",
  "请填写斗鱼直播间的数字房间号：operator action required":
    "Enter DouYu’s numeric room ID.",
  "斗鱼拒绝了本次弹幕连接，请核对房间及平台访问条件：operator action required":
    "DouYu declined the chat connection. Check the room and its access requirements.",
  "平台未返回有效的公开聊天数据，请检查房间或使用平台网页：operator action required":
    "No valid public chat data was returned. Check the room or open it on the platform.",
  "无法获取 AcFun 公开弹幕，请确认主播正在直播并检查网络：operator action required":
    "Could not receive public AcFun chat. Check that the channel is live and your network is available.",
  "请分别填写主播本人有效的单个 Cookie 值：operator action required":
    "Enter one valid cookie value from the broadcaster’s own session in each field.",
  "当前地址不能接收直播间 Cookie：operator action required":
    "The current address cannot receive room cookies.",
  "主播网页会话已失效，请重新提供本人的登录凭据：operator action required":
    "The broadcaster’s web session expired. Provide fresh credentials from your own account.",
  "登录账号与配置的主播房间不匹配：operator action required":
    "This account does not match the configured broadcaster’s room.",
  聊天选项: "Chat options",
  最近输入码率: "Recent input bitrate",
  总发送速率: "Total outbound bitrate",
  "私有混合视图。{0} 的消息由本机直播台单独标注。":
    "Private combined view. Messages from {0} are labeled separately by the console.",
  跳到工作区: "Skip to workspace",
  控制台导航: "Console navigation",
  打开导航: "Open navigation",
  关闭导航: "Close navigation",
  工作区: "Workspace",
  直播工作台: "Live workspace",
  平台设置: "Platform settings",
  控制台设置: "Console preferences",
  直播状态: "Live status",
  聊天连接: "Chat connections",
  推流输出: "Stream outputs",
  管理推流目标: "Manage destinations",
  路: "live",
  等待房间连接: "Waiting for a room",
  正在接收聊天: "Receiving chat",
  "已启用 {0} 个推流目标": "{0} destinations enabled",
  本机私有视图: "Private local view",
  消息分栏: "Chat columns",
  平台输出: "Platform outputs",
  跟随控制台: "Match console",
  礼物: "Gift",
  醒目留言: "Highlighted message",
  会员: "Member",
  订阅: "Subscription",
  超级贴纸: "Super Sticker",
  暂无消息: "No messages yet",
  "可选。仅使用你本人用于此直播间的账号 Cookie。":
    "Optional. Use the cookie from your own account for this room.",
  "可选。使用同一浏览器会话中的设备 Cookie。":
    "Optional. Use the device cookie from the same browser session.",
  "网页模式只读公开直播聊天，无需 OAuth 或 API Key。可填写直播视频 ID、@频道、channel/UC…、c/名称或 user/名称。":
    "Web mode reads public live chat without OAuth or an API key. Enter a live video ID, @handle, channel/UC…, c/name or user/name.",
  "直播视频 ID 或频道": "Live video ID or channel",
  "网页只读 · YouTube": "Read-only web chat · YouTube",
  "如 Google 项目提供客户端密钥，请在此填写。":
    "Enter the client secret here if your Google project provides one.",
  "直播间已更改，请重新打开平台设置。":
    "The live room changed. Reopen platform settings.",
  "在 Twitch 开发者控制台登记此回调地址：{0}":
    "Register this redirect URL in the Twitch developer console: {0}",
  "频道或直播间已更改，请重新打开平台设置":
    "The channel or live room changed. Reopen platform settings.",
  "设置窗口已更改，请重新执行此操作。":
    "The settings window changed. Repeat this action.",
  "已识别 YouTube 直播；请保存桌面 OAuth 应用信息，随后将在浏览器授权并连接聊天":
    "YouTube stream recognized. Save your desktop OAuth app credentials to authorize in your browser and connect to chat.",
  "请在浏览器授权 YouTube 账号，完成后自动连接聊天":
    "Authorize your YouTube account in the browser to connect to chat automatically.",
  "已识别 Twitch 频道；请保存 Public OAuth 应用 Client ID，随后将在浏览器授权并连接聊天":
    "Twitch channel recognized. Save your public OAuth app’s client ID to authorize in your browser and connect to chat.",
  "请在浏览器授权 Twitch 账号，完成后自动连接聊天":
    "Authorize your Twitch account in the browser to connect to chat automatically.",
  "已识别哔哩哔哩直播间；请完成房间 Web 接入设置后继续连接":
    "Bilibili room recognized. Complete its Web access settings to connect.",
  "已识别哔哩哔哩直播间；请完成开放平台应用和主播身份码设置后继续连接":
    "Bilibili room recognized. Enter your Open Platform app credentials and the broadcaster’s identity code to connect.",
  "请粘贴 YouTube 当前直播视频、哔哩哔哩直播间或 Twitch 频道链接":
    "Paste a current YouTube live video, Bilibili room or Twitch channel link.",
  "请复制 YouTube 当前直播的视频链接（watch、live 或 youtu.be），而非频道主页":
    "Copy the current live video link from YouTube (watch, live or youtu.be).",
  "哔哩哔哩短链接无效，请复制完整直播间地址":
    "Invalid Bilibili short link. Copy the full room URL.",
  "暂时无法展开哔哩哔哩短链接，请重试或粘贴完整直播间地址":
    "Could not expand the Bilibili short link. Try again or paste the full room URL.",
  "该短链接未指向可用直播间，请复制完整直播间地址":
    "This short link does not point to an available room. Copy the full room URL.",
  此平台未提供浏览器授权设置:
    "This platform does not support browser authorization here.",
  请选择获取推流信息或连接聊天:
    "Choose stream key retrieval or chat connection.",
  "请先在平台设置中填写 OAuth Client ID":
    "Enter the OAuth client ID in platform settings first.",
  "无法获取推流信息，请检查频道授权和推流设置":
    "Could not retrieve the ingest settings. Check channel authorization and stream settings.",
  粘贴直播间链接: "Paste a live stream link",
  "YouTube、Twitch 或哔哩哔哩直播链接":
    "YouTube, Twitch or Bilibili live stream link",
  "{0} · 房间 {1} · {2}": "{0} · Room {1} · {2}",
  已识别: "Recognized",
  粘贴后自动连接: "Connect on paste",
  "仅本页生效，只连接新平台的公开聊天。":
    "This page only. Connects to public chat on new platforms.",
  请核对房间和接入协议后手动连接:
    "Check the room and chat protocol, then connect manually.",
  "正在读取推流地址和密钥…": "Retrieving the ingest URL and stream key…",
  "正在连接聊天…": "Connecting to chat…",
  "授权操作已完成。": "Authorization complete.",
  "平台设置未完成。": "Platform setup could not finish.",
  推流地址和密钥已保存: "Ingest URL and stream key saved",
  无法识别直播间链接: "Could not recognize this live stream link",
  已取消连接: "Connection canceled",
  "请补充平台设置后继续连接。":
    "Complete platform settings to continue connecting.",
  "自动取流需平台合作接入。请粘贴创作中心的推流地址。":
    "Automatic key retrieval requires a platform partner integration. Paste the ingest URL from the creator center.",
  打开哔哩哔哩直播中心: "Open Bilibili’s live creator center",
  授权并获取推流码: "Authorize and retrieve stream key",
  保存并连接聊天: "Save and connect to chat",
  "确认 YouTube 私有合组许可": "Confirm private YouTube grouping",
  "结束 YouTube 私有合组许可": "End private YouTube grouping",
  "YouTube 频道 {0} · OAuth 客户端 {1}":
    "YouTube channel {0} · OAuth client {1}",
  "我是 YouTube 根据内容许可协议认可的同一内容所有者，该协议涵盖此频道在本客户端的私有聊天合组。":
    "I am the content owner recognized by YouTube under a licensing agreement that covers private chat grouping for this channel in this client.",
  "只有我本人查看。控制台和混合悬浮窗已排除在推流、录屏和屏幕共享之外。":
    "Only I will view this. The console and mixed overlays are excluded from streaming, recording and screen sharing.",
  核对频道并启用一小时: "Verify channel and enable for one hour",
  "当前 YouTube 频道或连接已更改，请重新核对":
    "The current YouTube channel or connection changed. Verify it again.",
  "请确认内容所有者协议涵盖此频道的私有合组，并确认仅限本人查看":
    "Confirm your content licensing agreement covers private grouping for this channel and only you can view it.",

  请等待授权操作完成后再发送消息:
    "Wait for authorization to finish before sending a message.",
  "频道或授权已更改，请重新打开发送面板":
    "The channel or authorization has changed. Reopen the message panel.",
  "请先启用 Twitch 发送权限并完成授权，再回复此消息。":
    "Enable Twitch sending and finish authorization before replying to this message.",
  "访客 IRC：我已取得 Twitch 对此客户端匿名读取该频道的事先书面许可。":
    "Guest IRC: I have Twitch’s prior written permission for this client to read this channel anonymously.",
  "Web 直连或开播查询：我已取得哔哩哔哩对本客户端读取该房间数据的书面许可。":
    "Web chat or live status: I have Bilibili’s written permission for this client to read data from this room.",
  "我的开放平台应用已获准在个人客户端接入该主播的直播间。":
    "My Open Platform app is approved for personal-client access to this broadcaster’s room.",
  "房间 Web 接入与开播查询需要哔哩哔哩对本客户端的书面许可，请在设置中确认：operator action required":
    "Bilibili’s written permission is required for this client to read web chat or check live status. Confirm it in settings.",
  "访客 IRC 需要事先取得 Twitch 书面许可，请在设置中确认，或使用登录 IRC：operator action required":
    "Guest IRC requires prior written permission from Twitch. Confirm it in settings or use authenticated IRC.",
  "私有混合视图。BL 和 TW 来自其他平台，由本机直播台展示。":
    "Private combined view. BL and TW identify information from other platforms, displayed by this console.",
  "仅限已授权内容所有者私下查看。请确认控制台不在推流或录屏采集范围内。":
    "For the authorized content owner’s private use. Confirm that the console is excluded from your stream and recording.",
  合并为一个私有悬浮窗: "Merge into one private overlay",
  按平台拆为两个私有悬浮窗: "Split into two private overlays by platform",
  导入本机表情: "Import a local emote",
  原始表情代码: "Original emote code",
  "本机图片（最多 64 KiB）": "Image file (up to 64 KiB)",
  "本机表情须使用有效代码和 64 KiB 以内的位图":
    "Choose a valid emote code and a raster image up to 64 KiB.",
  "每个平台最多导入 64 个本机表情":
    "You can import up to 64 local emotes per platform.",
  表情服务拒绝访问: "The emote service denied access.",
  请先确认加载表情包: "Confirm that you want to load this emote pack.",
  "选择 OBS 连接二维码图片（本机读取）":
    "Select an OBS connection QR image (decoded locally)",
  "二维码图片须小于等于 4 MiB": "The QR image must be 4 MiB or smaller.",
  "已从图片填入端口与密码。请确认后绑定 OBS。":
    "Port and password filled in. Check them, then pair OBS.",
  "请使用清晰的 OBS 连接二维码 PNG 或 JPEG 图片":
    "Use a clear PNG or JPEG of the OBS connection QR code.",
  "请选择 PNG 或 JPEG 图片": "Select a PNG or JPEG image.",
  正在读取另一张二维码图片: "Another QR image is being decoded.",
  "OBS 正在初始化，请稍后重试": "OBS is starting. Try again in a moment.",
  "在 YouTube 打开原生聊天": "Open native chat on YouTube",
  哔哩哔哩: "Bilibili",
  未启动: "Not started",
  "等待 OBS 接入": "Waiting for OBS",
  正在接收: "Receiving",
  等待输入: "Waiting for input",
  已停用: "Disabled",
  连接中: "Connecting",
  正在推流: "Streaming",
  等待重连: "Waiting to reconnect",
  需要处理: "Action required",
  正在停止: "Stopping",
  未连接: "Disconnected",
  已连接: "Connected",
  正在授权: "Authorizing",
  已结束: "Ended",
  已停止: "Stopped",
  "操作失败，请检查连接后重试。":
    "Operation failed. Check the connection and try again.",
  "无法连接本地直播台，请检查应用是否正在运行。":
    "Cannot reach the local console. Check that the app is running.",
  "本地服务返回了无效响应。": "The local service returned an invalid response.",
  "会话已过期，请从应用重新打开控制台。":
    "Your session has expired. Reopen the console from the app.",
  "操作失败（HTTP {0}）": "Request failed (HTTP {0})",
  设置: "Settings",
  启用: "Enable",
  停止转推: "Stop relay",
  启动转推: "Start relay",
  推流地址已保存: "Stream address saved",
  待设置推流地址: "Stream address required",
  "已重试 {0} 次": "Retried {0} times",
  "明文 RTMP 连接": "Unencrypted RTMP connection",
  停用: "Disable",
  "{0} 路输出预计占用 {1} 上行，建议可用上行至少 {2}。":
    "{0} outputs need about {1} of upload bandwidth. Allow at least {2}.",
  "6 Mbps × 3 路输出约需 18 Mbps 上行，建议预留至 24 Mbps。各平台的开播状态请在创作中心确认。":
    "Three 6 Mbps outputs use about 18 Mbps. Allow 24 Mbps of upload bandwidth. Check each creator dashboard to confirm you are live.",
  本机已连接: "Local connection active",
  "连接中断 · 等待重连": "Connection lost · Reconnecting",
  "已复制到剪贴板。": "Copied to clipboard.",
  "浏览器未允许复制，请选中内容后手动复制。":
    "Clipboard access was denied. Select the text and copy it manually.",
  复制: "Copy",
  已复制: "Copied",
  "OBS 接入设置": "OBS input settings",
  "在 OBS 的「设置 → 直播」选择「自定义」服务，使用下方服务器和本地推流密钥。视频选择 H.264，音频选择 AAC-LC，建议关键帧间隔 2 秒。":
    "In OBS, open Settings → Stream and choose Custom. Enter the server and local stream key below. Use H.264 video and AAC-LC audio. A two-second keyframe interval is recommended.",
  服务器: "Server",
  本地推流密钥: "Local stream key",
  "已隐藏，重新生成后可复制": "Hidden. Generate a replacement to copy it.",
  生成并替换密钥: "Generate replacement key",
  "生成新密钥后，OBS 需更新推流密钥。继续生成？":
    "OBS will need the new stream key. Generate it now?",
  重新生成密钥: "Regenerate key",
  "新密钥仅在本次打开设置时可复制。":
    "The new key is available to copy while this settings panel is open.",
  本地接入端口: "Local input port",
  "修改端口前请停止转推。": "Stop the relay before changing the port.",
  新密钥仅用于本次运行: "Keep the new key for this session only",
  "已保存 · 留空保留原值": "Saved · Leave blank to keep",
  尚未设置: "Not set",
  "请在系统浏览器中完成平台授权。":
    "Finish authorization in your system browser.",
  " 设置": " settings",
  推流: "Streaming",
  显示名称: "Display name",
  启动转推时启用此目标: "Enable this output when the relay starts",
  平台推流地址: "Platform stream address",
  "从该平台创作中心复制 RTMP 或 RTMPS 地址。":
    "Copy the RTMP or RTMPS address from the platform’s creator dashboard.",
  平台推流密钥: "Platform stream key",
  弹幕与聊天: "Live chat",
  "官方 EventSub": "Official EventSub",
  "IRC 只读直连": "Read-only IRC",
  官方开放平台: "Official Open Platform",
  "获准的直播间 Web 直连": "Authorized room WebSocket",
  "官方 YouTube Data API": "Official YouTube Data API",
  接入协议: "Connection protocol",
  自动等待自己频道开播并连接聊天:
    "Wait for my channel to go live and connect chat automatically",
  直播间号: "Room ID",
  "选填。填写后将核对主播身份码授权的直播间。":
    "Optional. If provided, the room must match the one authorized by the broadcaster code.",
  "开放平台应用 ID": "Open Platform app ID",
  主播身份码: "Broadcaster identity code",
  "获准直连的 WSS 地址（可选）": "Authorized WSS address (optional)",
  "配套的短期房间令牌（可选）": "Matching short-lived room token (optional)",
  去哔哩哔哩获取主播身份码: "Get a broadcaster identity code from Bilibili",
  "我有权监看此房间，并已确认所选协议和凭据可用于个人客户端。":
    "I have permission to monitor this room and have confirmed this protocol and these credentials are permitted for my personal client.",
  "直播视频 ID 或链接": "Live video ID or URL",
  "自己的 Twitch 频道": "My Twitch channel",
  "Google 桌面应用客户端 ID": "Google desktop app client ID",
  "Twitch 公开客户端 ID": "Twitch public client ID",
  "Google 桌面应用客户端密钥": "Google desktop app client secret",
  "允许我主动发送聊天（需重新授权）":
    "Allow manual chat messages (reauthorization required)",
  允许读取本频道的推流接入点与密钥:
    "Allow reading this channel’s ingest address and stream key",
  "gRPC 不可用时改用官方 REST 轮询":
    "Use official REST polling when gRPC is unavailable",
  "公开自有直播使用项目 API Key 读取（仍核对 OAuth 归属）":
    "Use the project API key to read my public broadcast (OAuth still verifies ownership)",
  查找我的直播场次: "Find my broadcasts",
  没有找到正在直播或预约的场次: "No active or scheduled broadcasts found",
  使用此场次: "Use this broadcast",
  从平台读取推流信息: "Fetch stream settings from platform",
  请先勾选允许读取推流信息: "Enable access to stream settings first.",
  新输入的凭据和授权令牌仅用于本次运行:
    "Keep new credentials and authorization tokens for this session only",
  保存并授权: "Save and authorize",
  设备码授权: "Authorize with device code",
  撤销授权: "Revoke authorization",
  清除此平台凭据: "Clear platform credentials",
  "清除此平台已保存的推流和聊天凭据？":
    "Clear the saved stream and chat credentials for this platform?",
  "设置已保存。": "Settings saved.",
  本机控制台暂时不可用: "Local console unavailable",
  "退出直播台并停止所有转推和弹幕连接？":
    "Quit the console and stop all relays and chat connections?",
  已退出: "Exited",
  "直播台已退出，可以关闭此页面。":
    "The app has exited. You can close this page.",
  本机控制台配对链接: "Local console pairing link",
  "在已登录的直播工具 → OBS 联动中复制一次性配对链接。":
    "In an authenticated console, copy a one-time pairing link from Stream tools → OBS integration.",
  配对此窗口: "Pair this window",
  请使用本机控制台生成的配对链接:
    "Use a pairing link generated by the local console",
  链接缺少一次性配对码: "The link has no one-time pairing code",
  "哔哩哔哩 + Twitch": "Bilibili + Twitch",
  "已绑定本机 OBS · 端口 {0}{1}": "Paired with local OBS · Port {0}{1}",
  " · 推流联动已开启": " · Stream synchronization enabled",
  "尚未绑定 OBS": "OBS is not paired",
  操作失败: "Operation failed",
  该分组暂不支持桌面悬浮窗:
    "This group does not support a desktop overlay yet.",
  "已打开桌面悬浮窗。Ctrl+Alt+F8 切换点击穿透与编辑。":
    "Desktop overlay opened. Press Ctrl+Alt+F8 to switch between click-through and edit mode.",
  "绑定本机 OBS": "Pair local OBS",
  "在 OBS 的「工具 → WebSocket 服务器设置」启用服务器。绑定期间，密码只保存在本次连接使用的内存中。":
    "In OBS, enable the server under Tools → WebSocket Server Settings. The password stays in memory for this connection.",
  "WebSocket 端口": "WebSocket port",
  "WebSocket 密码": "WebSocket password",
  "或粘贴 OBS 连接二维码内容（obsws://…）":
    "Or paste the contents of the OBS connection QR code (obsws://…)",
  "绑定时开启本机转推待命，并跟随 OBS 推流启停":
    "Arm the local relay on pairing and follow OBS stream starts and stops",
  "绑定 OBS": "Pair OBS",
  "已连接本机 OBS。": "Connected to local OBS.",
  解除绑定: "Unpair",
  检查编码设置: "Check encoder settings",
  "视频 {0}，音频 {1}，关键帧间隔 {2} 秒。":
    "Video {0}, audio {1}, keyframe interval {2} s.",
  未知: "Unknown",
  "写入 OBS 推流设置": "Write OBS stream settings",
  "将当前 OBS 推流服务替换为本机转推地址与密钥？":
    "Replace the current OBS stream service with the local relay address and key?",
  "已将本机服务器和密钥写入当前 OBS。":
    "The local server and key have been written to OBS.",
  "OBS 已关闭时": "When OBS is closed",
  "Windows 标准安装可先预览当前配置，再备份并写入推流设置。":
    "On a standard Windows installation, preview the active profile, then back up and update its stream settings.",
  "预览当前 OBS Profile": "Preview active OBS profile",
  "当前 Profile 为「{0}」。备份原配置后写入本机推流地址和密钥？":
    "The active profile is “{0}”. Back up its settings and write the local stream address and key?",
  "已写入。备份文件：": "Settings saved. Backup file: ",
  "OBS 浏览器停靠窗口": "OBS browser dock",
  "在 OBS 的「停靠窗口 → 自定义浏览器停靠窗口」中添加本机控制台地址。首次打开时粘贴一次性配对链接。":
    "Add the local console address under Docks → Custom Browser Docks in OBS. Paste a one-time pairing link the first time you open it.",
  复制本机控制台地址: "Copy local console address",
  复制一次性配对链接: "Copy one-time pairing link",
  "桌面悬浮窗目前支持 Windows，其他系统可使用浏览器聊天视图。":
    "Desktop overlays are available on Windows. Use the browser chat view on other systems.",
  聊天来源: "Chat source",
  "编辑模式（可拖动、缩放、滚动）": "Edit mode (move, resize, scroll)",
  "允许捕获此窗口（可能出现在直播或录屏中）":
    "Allow capture of this window (it may appear on stream or in recordings)",
  暗色半透: "Translucent dark",
  浅色阅读: "Light reading",
  高对比: "High contrast",
  恢复上次位置: "Restore last position",
  显示器: "Monitor",
  主题: "Theme",
  "窗口不透明度（20–100%）": "Window opacity (20–100%)",
  "字号（10–40）": "Font size (10–40)",
  "系统快捷键已被占用，可在这里切换编辑模式。":
    "The shortcut is already in use. You can switch edit mode here.",
  "默认请求 Windows 将窗口排除在捕获之外。开播前请核对 OBS 预览。Ctrl+Alt+F8 切换编辑模式。":
    "By default, Windows is asked to exclude the overlay from capture. Check your OBS preview before going live. Press Ctrl+Alt+F8 to switch edit mode.",
  "观众可能看到私有聊天。确认允许捕获这个窗口？":
    "Viewers may see private chat. Allow capture of this window?",
  "已应用悬浮窗设置。": "Overlay settings applied.",
  "悬浮窗已关闭。": "Overlay closed.",
  应用设置: "Apply settings",
  打开悬浮窗: "Open overlay",
  关闭此窗口: "Close this window",
  启动与聊天: "Startup and chat",
  启动应用时自动进入转推待命: "Arm the relay when the app starts",
  启动转推时连接已启用目标的聊天:
    "Connect chat for enabled outputs when the relay starts",
  "收到 OBS 音视频时连接已启用目标的聊天":
    "Connect chat for enabled outputs when OBS audio and video arrive",
  保存自动化选项: "Save automation settings",
  "自动化选项已保存。": "Automation settings saved.",
  运行诊断: "Diagnostics",
  "导出的 JSON 仅含软件环境、连接状态、吞吐与重试次数。":
    "The exported JSON contains the software environment, connection states, throughput and retry counts.",
  下载脱敏诊断: "Download redacted diagnostics",
  桌面与版本: "Desktop and version",
  "Windows 登录后最小化启动本程序":
    "Start minimized when signing in to Windows",
  "检查 GitHub 新版本": "Check GitHub for updates",
  "当前 {0}，最新发布 {1}。 ": "Installed {0}, latest release {1}. ",
  查看发布说明: "View release notes",
  直播方案: "Streaming profiles",
  当前方案: "Active profile",
  切换方案: "Switch profile",
  "切换会断开当前聊天与 OBS 绑定，并清空当前会话消息。继续？":
    "Switching will disconnect chat, unpair OBS and clear this session’s messages. Continue?",
  新建或导入方案: "Create or import a profile",
  新方案名称: "New profile name",
  "从非敏感设置 JSON 导入（可选）":
    "Import a JSON settings file without credentials (optional)",
  "新方案使用独立凭据。导入后需要重新确认平台访问与发送权限。":
    "Each profile has its own credentials. Review platform access and sending permissions again after importing.",
  创建方案: "Create profile",
  请填写方案名称: "Enter a profile name",
  "设置文件超过 64 KiB": "The settings file exceeds 64 KiB",
  "新方案已创建。": "Profile created.",
  "导出当前方案（不含凭据）": "Export active profile (no credentials)",
  发送到自己的频道: "Send to my channel",
  "先在平台设置中启用发送权限并重新授权。":
    "Enable sending in the platform settings and authorize again first.",
  所有已授权平台: "All authorized platforms",
  发送目标: "Send to",
  消息: "Message",
  "回复的 Twitch 消息 ID（可选）": "Twitch message ID to reply to (optional)",
  发送消息: "Send message",
  请填写消息: "Enter a message",
  "确认将这条消息发送到 {0}？": "Send this message to {0}?",
  已发送: "Sent",
  发送失败: "Send failed",
  导出本场聊天: "Export session chat",
  平台: "Platform",
  格式: "Format",
  我有权在本地保存该频道当前保留的消息:
    "I have permission to save this channel’s retained messages locally",
  下载聊天文件: "Download chat file",
  请先确认保存权限: "Confirm you have permission to save these messages",
  无法导出当前消息: "Could not export these messages",
  直播工具: "Stream tools",
  关闭: "Close",
  "OBS 联动": "OBS integration",
  桌面悬浮窗: "Desktop overlay",
  自动化与诊断: "Automation and diagnostics",
  聊天操作: "Chat actions",
  编辑推流目标: "Edit stream output",
  添加推流目标: "Add stream output",
  目标名称: "Output name",
  "公网 RTMP(S) 地址或完整推流 URL":
    "Public RTMP(S) address or full stream URL",
  推流密钥: "Stream key",
  "单独填写或从完整 URL 提取": "Enter separately or extract from a full URL",
  启用此目标: "Enable this output",
  新凭据仅用于本次运行: "Keep new credentials for this session only",
  保存: "Save",
  取消: "Cancel",
  保存失败: "Save failed",
  删除: "Delete",
  "删除此推流目标及其凭据？": "Delete this output and its credentials?",
  最近输出码率: "Recent output bitrate",
  检查接入点: "Check ingest endpoint",
  " 握手成功，耗时 ": " handshake succeeded in ",
  "近两分钟峰值 ": "Peak in the last two minutes: ",
  " 推流中断或队列积压，请检查输出状态。":
    " stream interrupted or queue building up. Check the output.",
  " 推流告警": " stream alert",
  "请在本机直播台查看连接与队列状态。":
    "Check connection and queue status in the local console.",
  "明文 RTMP": "Unencrypted RTMP",
  " · 队列 ": " · Queue ",
  " · 积压重置 ": " · Queue resets ",
  " 次 · 写出 P95 ≤ ": " · Write P95 ≤ ",
  " · 近期重试 ": " · Recent retries ",
  添加自定义目标: "Add custom output",
  推流健康与接入点检查: "Stream health and ingest checks",
  推流异常时播放提示音并使用已授权的桌面通知:
    "Play a sound and use authorized desktop notifications for stream issues",
  推流目标设置: "Output settings",
  样式字段数量不匹配: "Unexpected number of style fields",
  样式字段缺失或类型不符: "Missing style field or incorrect type",
  样式数值超出可选范围: "Style value is outside the allowed range",
  颜色需使用六位十六进制值: "Use a six-digit hexadecimal color",
  样式选项无效: "Invalid style option",
  "请输入本机字体名称，最多 64 个字符":
    "Enter a local font name of up to 64 characters",
  清空: "Clear ",
  "的本场聊天记录？": "’s retained chat for this session?",
  "本机接收 ": "Received locally ",
  " · 平台发送 ": " · Sent by platform ",
  回复: "Reply",
  匿名: "Anonymous",
  "平台徽章 ": "Platform badge ",
  "平台表情 ": "Platform emote ",
  断开聊天: "Disconnect chat",
  连接聊天: "Connect chat",
  恢复滚动: "Resume scrolling",
  暂停滚动: "Pause scrolling",
  聊天记录: "Chat history",
  实时飞屏: "Flying comments",
  悬浮窗: "Overlay",
  分栏与来源: "Columns and sources",
  至少保留一个来源: "Keep at least one source",
  "1 份": "1 part",
  "2 份": "2 parts",
  "3 份": "3 parts",
  "4 份": "4 parts",
  列宽: "Column width",
  上移: "Move up",
  下移: "Move down",
  静音: "Mute",
  高亮: "Highlight",
  本次筛选与提醒: "Session filters and alerts",
  屏蔽词或用户名: "Blocked words or usernames",
  高亮关键词: "Highlight keywords",
  "匹配正则（支持字符类、点、首尾锚点，无重复量词）":
    "Regex filter (character classes, dot and anchors, no quantifiers)",
  该表达式不在支持范围内: "Unsupported expression",
  "正则可用字符类、点和首尾锚点；请检查语法并移除量词、分组或分支。":
    "Use character classes, dot or anchors. Check the syntax and remove quantifiers, groups or alternatives.",
  折叠连续相同消息: "Collapse consecutive identical messages",
  高亮或付费消息播放提示音: "Play a sound for highlights or paid messages",
  此浏览器无法播放提示音: "This browser cannot play alert sounds",
  此浏览器不支持声音提醒: "This browser does not support audio alerts",
  使用系统本地语音朗读高亮或付费消息:
    "Read highlights or paid messages using a local system voice",
  需要安装并启用支持本地合成的系统语音:
    "Install and enable a voice that supports local synthesis",
  样式与预览: "Styles and preview",
  暗黑半透: "Translucent dark",
  游戏高对比: "Game high contrast",
  预览: "Preview",
  主播: "Broadcaster",
  欢迎来到直播间: "Welcome to the stream",
  "字体、颜色与消息布局": "Fonts, colors and message layout",
  "请输入 1 至 64 个字符的本机字体名称":
    "Enter a local font name of 1 to 64 characters",
  本机字体: "Local font",
  "字号（px）": "Font size (px)",
  字重: "Font weight",
  行高: "Line height",
  "消息间距（px）": "Message spacing (px)",
  "整体不透明度（%）": "Overall opacity (%)",
  "背景不透明度（%）": "Background opacity (%)",
  "圆角（px）": "Corner radius (px)",
  每组可见条数: "Visible messages per group",
  "停留秒数（0 为常驻）": "Display time in seconds (0 keeps messages)",
  "飞屏速度（px/s）": "Flying speed (px/s)",
  最多轨道数: "Maximum lanes",
  "飞屏区域高度（%）": "Flying area height (%)",
  正文色: "Message color",
  用户名色: "Username color",
  时间戳色: "Timestamp color",
  背景色: "Background color",
  "YouTube 标识": "YouTube badge",
  哔哩哔哩标识: "Bilibili badge",
  "Twitch 标识": "Twitch badge",
  展示模式: "Display mode",
  消息列表: "Message list",
  实时滚屏弹幕: "Flying comments",
  文字对齐: "Text alignment",
  靠左: "Left",
  居中: "Center",
  靠右: "Right",
  边框: "Border",
  无: "None",
  实线: "Solid",
  虚线: "Dashed",
  紧凑间距: "Compact spacing",
  显示房间: "Show room",
  显示时间: "Show timestamps",
  显示栏标题: "Show column titles",
  显示栏内操作: "Show column controls",
  栏阴影: "Column shadow",
  文字描边: "Text outline",
  文字阴影: "Text shadow",
  消息进入动效: "Animate new messages",
  "样式文件不能超过 16 KiB": "The style file must be 16 KiB or smaller",
  "请选择版本 1 的直播台样式 JSON":
    "Select a version 1 console style JSON file",
  样式已导入: "Style imported",
  无法读取样式文件: "Could not read the style file",
  导出样式: "Export style",
  导入样式: "Import style",
  不支持该正则语法: "Unsupported regex syntax",
  全部平台: "All platforms",
  筛选平台: "Filter by platform",
  分栏: "Columns",
  "合并哔哩哔哩与 Twitch": "Merge Bilibili and Twitch",
  聊天分组: "Chat grouping",
  搜索消息或用户名: "Search messages or usernames",
  聊天视图设置: "Chat view settings",
  视图设置: "View settings",
  全部操作: "Bulk actions",
  连接全部: "Connect all",
  断开全部: "Disconnect all",
  清空全部: "Clear all",
  多平台直播台: "Multistream Console",
  正在连接本机: "Connecting to local service",
  许可证: "Licenses",
  退出应用: "Quit app",
  "OBS 输入": "OBS input",
  读取中: "Loading",
  编码: "Codec",
  输入码率: "Input bitrate",
  持续时间: "Duration",
  推流目标: "Stream outputs",
  "在各平台的创作中心准备直播，并填入推流地址和密钥。":
    "Prepare your broadcast in each platform’s creator dashboard, then enter its stream address and key.",
  输出状态: "Output status",
  发送速率: "Send rate",
  累计发送: "Total sent",
  操作: "Actions",
  聊天与弹幕: "Live chat",
  "本机私有视图 · 仅供主播监控。": "Private local view for the broadcaster.",
  "关闭此页面后，转推与弹幕连接将继续运行。":
    "Relays and chat connections keep running when this page closes.",
  保存设置: "Save settings",
  "请在浏览器中启用 JavaScript 以操作本地控制台。":
    "Enable JavaScript to use the local console.",
  关闭设置: "Close settings",
  界面语言: "Interface language",
  控制台外观: "Console appearance",
  跟随系统: "System",
  浅色: "Light",
  深色: "Dark",
  已完成: "Completed",
  等待开播: "Waiting to go live",
  本机设置: "Local settings",
  "下次打开控制台时仍使用此选择。":
    "Your selection applies the next time you open this console.",
  "OBS 未返回可识别的输出模式，请在“设置 → 输出”检查直播编码和关键帧间隔。":
    "OBS returned an unknown output mode. Check the streaming encoder and keyframe interval in Settings → Output.",
  "当前视频编码与转推不兼容，请在 OBS“设置 → 输出 → 直播”选择 H.264。":
    "This video encoder is incompatible. Select H.264 in OBS Settings → Output → Streaming.",
  "无法从视频编码器名称确认 H.264，请检查 OBS 直播编码。":
    "Check the streaming encoder in OBS. Its name does not confirm H.264.",
  "OBS 配置使用 AAC；实际 AAC-LC 配置以接入后的音频流为准。":
    "OBS is configured for AAC. The incoming audio stream determines the AAC profile.",
  "当前音频编码与转推不兼容，请选择 AAC-LC。":
    "The current audio codec is incompatible. Select AAC-LC.",
  "无法确认 AAC-LC，请检查 OBS 直播音频编码。":
    "Check that the OBS streaming audio encoder uses AAC-LC.",
  "无法确定关键帧间隔，请在 OBS“设置 → 输出 → 高级 → 直播”确认设置为 2 秒。":
    "Check that the keyframe interval in OBS Settings → Output → Advanced → Streaming is 2 seconds.",
  "当前配置文件中的关键帧间隔不是 2 秒。请在 OBS 高级输出的直播编码器中设为 2 秒。":
    "Set the keyframe interval to 2 seconds in the OBS advanced streaming encoder settings.",
  "OBS WebSocket 连接已结束，请重新绑定":
    "The OBS WebSocket connection ended. Pair OBS again.",
  "授权完成，可以连接聊天": "Authorized. You can now connect chat.",
  授权已撤销: "Authorization revoked.",
  "直播已结束，等待下一场": "The stream ended. Waiting for the next broadcast.",
  等待平台开播: "Waiting for the channel to go live.",
  "聊天连接中断，稍后自动重连": "Chat disconnected. Reconnection is scheduled.",
  请检查授权与频道: "Check the account authorization and channel.",
  "需要 JSON 请求": "A JSON request is required.",
  请求内容无效或过大: "The request is invalid or too large.",
  "操作校验失败，请刷新控制台": "Refresh the console and retry.",
  平台限流: "The platform is rate limiting requests.",
  表情包: "Emote packs",
  "手动加载后，图片保存在本次运行的内存里。Windows 私有悬浮窗会显示静态表情，允许采集时保留文字。":
    "Images you load stay in memory for this session. Private Windows overlays show still emotes. Overlays with capture enabled keep the original text.",
  加载公共表情包: "Load global emotes",
  清除本机表情包: "Clear cached emotes",
  "已缓存 {0} 个表情，{1} 个未载入。": "Cached {0} emotes. Skipped {1}.",
  "确认在本机从 {0} 下载公共表情目录与图片？":
    "Download the global emote catalog and images from {0}?",
  本机表情缓存为空: "The local emote cache is empty.",
  表情服务目前不可用: "The emote service is currently unavailable.",
  "请求受限，请稍后再试": "Requests are rate limited. Try again later.",
  请等待当前表情同步完成: "An emote sync is already running.",
  表情来源无效: "Unknown emote service.",
  部分表情服务暂时不可用: "Some emote services are unavailable.",
  "清除后显示原始表情文字。":
    "Clearing the cache restores the original emote text.",
  "应用当前聊天视图样式（含透明背景和飞屏）":
    "Apply the current chat style, including transparency and flying messages",
  常见故障排查: "Troubleshooting",
  "端口占用时，先停止转推，再在 OBS 接入设置中更换端口，并同步更新 OBS。":
    "If the input port is in use, stop the relay, choose another port in OBS input settings and update OBS to match.",
  "凭据保存失败时，解锁系统凭据库，或勾选仅用于本次运行后重新输入。":
    "If saving credentials fails, unlock the system keyring or select session-only storage and enter them again.",
  "OAuth 回调失败时，核对平台注册的回调地址、端口和平台路径，再从此控制台重新授权。":
    "If an OAuth callback fails, check the registered redirect address, port and platform path, then authorize again from this console.",
  "YouTube 配额用尽时，在 Google Cloud 检查当前项目的配额和重置时间。REST 和 gRPC 共用项目配额。":
    "If YouTube quota is exhausted, check the project quota and reset time in Google Cloud. REST and gRPC use the same quota.",
  "当前直播方案已更改，请重新打开设置":
    "The active profile changed. Reopen settings.",
  所有已连接且授权的平台: "All connected, authorized platforms",
  "聊天已断开，消息未发送": "Chat disconnected before the message was sent.",
  "只读直连可见的字段取决于房间权限。平台拒绝连接时，请核对授权或手动选择官方协议。":
    "A read-only connection shows the fields permitted for this room. If the platform refuses the connection, check your permission or select its official protocol.",
  自动等待哔哩哔哩开播需要直播间号:
    "A Bilibili room ID is required to wait for the broadcast.",
  "自动检测 Twitch 开播需要主播 OAuth 授权，访客 IRC 可手动连接":
    "Twitch live detection requires broadcaster OAuth. Connect guest IRC manually.",
  "GitHub 最新发布 {0}。 ": "Latest GitHub release: {0}. ",
  "每天首次打开控制台时检查 GitHub 新发布":
    "Check GitHub for new releases when opening the console, at most once a day",
  本机数据使用与撤销授权: "Local data use and revoking access",
  哔哩哔哩直播: "Bilibili Live",
  默认方案: "Default profile",
};
