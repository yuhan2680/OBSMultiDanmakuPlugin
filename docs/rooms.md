# 更多平台

在 **直播工作台** 的链接框粘贴观众看到的完整网址。也可点 **更多平台**，选择网站后替换已选中的示例房间号。点击 **连接聊天** 会在工作台中添加独立的聊天栏。再次启动软件时，房间会保留，需要手动重新连接。

每个平台可连接一个房间。可以点击左侧平台名定位房间，按用户名或内容搜索，暂停滚动，打开独立 Windows 悬浮窗，或从「更多」导出 TXT、CSV、JSON。扩展聊天栏显示最近 500 条消息，所有来源共用 5,000 条的本机内存记录。切换房间会断开当前平台的旧连接并清理旧消息。移除房间会一并删除保存的房间标识。

## 只读直连

以下输入格式中的标识均为示例。请使用允许你读取的公开直播间。站点限制访问时请在原站查看，程序不接收这些站点的账号密码。

| 站点 | 链接示例 | 目前接收的内容 |
| --- | --- | --- |
| AcFun | `live.acfun.cn/live/123456` | 使用主播 UID。文字、礼物、守护团、关注和富文本。连接时会临时启动一个同名子进程，断开后结束。 |
| NicoNico 生放送 | `live.nicovideo.jp/watch/lv123456789` 或 `nico.ms/lv123456789` | 使用节目编号。支持个人直播和官方节目，读取实时评论、徽章和礼物点数。需要允许访客进入的直播节目。 |
| SHOWROOM | `www.showroom-live.com/r/room_name` 或 `www.showroom-live.com/room/profile?room_id=123` | 按时间显示最近的评论，再每 5 秒更新。高峰时超过站点返回窗口的评论可能遗漏。 |
| Kick | `kick.com/channel` 或 `kick.com/popout/channel/chat` | 公开聊天、撤回、订阅和赠送订阅。 |
| 斗鱼 | `www.douyu.com/123456` | 文字、徽章、礼物、酬勤、进房和开关播事件。请用数字房间号。 |

这些站点使用各自的公开网页协议，随站点变更可能失效。协议线索与依赖包括 [AcFun danmu](https://github.com/orzogc/acfundanmu)、[NicoNico 消息定义](https://github.com/n-air-app/nicolive-comment-protobuf)、[NDGRClient](https://github.com/tsukumijima/NDGRClient)、[SHOWROOM 评论](https://github.com/wlerin/showroom/blob/master/showroom/api/endpoints/live.py)、[Kick 消息](https://github.com/malithedeveloper/streamer-bot-kick-socket/blob/main/docs/WEBSOCKET-EVENTS.md) 和 [斗鱼弹幕](https://github.com/Kexiii/pydouyu)。

## 从浏览器接收公开评论

先安装[可选扩展](../extras/browser-chat/README.md)。在控制台粘贴链接，选择 **开启接收**，再点房间链接进入直播页。在扩展中选择本机控制台和有权读取的公开评论区，确认范围后开始导入。保持两个标签页打开。

| 站点 | 支持的页面格式 |
| --- | --- |
| ShowLive.tw | `showlive.tw/2024/viewfile.php?id=123456&webhost=showlive` |
| 抖音 | `live.douyin.com/123456` |
| 虎牙 | `www.huya.com/channel` |
| 快手 | `live.kuaishou.com/u/channel` |
| TikTok | `www.tiktok.com/@channel/live` |
| TwitCasting | `twitcasting.tv/channel` |

SHOWROOM 与 ShowLive.tw 是两个独立网站。[ShowLive.tw 的计费说明](https://showlive.tw/app_web_uniapp/consume.php)包含付费聊天。在没有获准公开评论区的页面，只能打开原站。扩展仅适用于页面上已经可见的公开文字，无法访问画布、跨域内嵌页面或封闭组件内的消息。普通评论按新增顺序导入，无法识别原站礼物金额和撤回。请勿选择付费内容、私聊、用户资料或输入框。

## 推流与聊天分开设置

获得该平台公开 RTMP(S) 服务器和有效推流密钥后，在房间的 **更多 → 添加推流目标** 中填入。该入口只预填平台名称，启用、删除、换房和断开聊天均不会修改已有的输出。详情见[自定义推流目标](media-targets.md)。
