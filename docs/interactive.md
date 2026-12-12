# 抖音、快手玩法互动与快手只读评论

如获准读取公开评论，可使用[浏览器扩展](../extras/browser-chat/README.md)。快手还有逐场确认的只读入口。对于已获批直播玩法的开发者，文末介绍怎样接收玩法互动。玩法只能看到本场获准的事件，评论一般限于匹配的指令。

先核对[抖音互动能力规则](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/operation/rules/abilities)、[指令评论范围](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/jierushuoming/hudongshuju/pinglunshuju)或[快手服务协议](https://open.kuaishou.com/miniPlayDocs/Settlementpreparation/serviceagreement)。确认获准将数据用于本场玩法的主播界面，并满足告知、授权和数据处理要求。不要向第三方提供接口、复用其他应用数据或将消息转发到其他直播间。若授权不涵盖这项用途，请保持关闭。

## 快手的只读评论

快手主播可在 **快手 · 获准的只读直连** 试用本场公开评论与礼物文字。先核对[快手开放平台协议](https://open.kuaishou.com/platform/protocol)第 4.4 条和自己的授权范围。只在平台已明确书面许可自动读取本场内容时使用。仅有玩法权限或能打开网页，都不足以证明具备这项许可。

1. 粘贴 `https://live.kuaishou.com/u/频道名` 形式的实际直播链接，选择只读直连。默认选项仍为浏览器扩展。
2. 选择 **核对并连接**，确认本场许可。程序以未登录访客身份核对频道、场次和公开状态，随后读取增量评论。它不读取玩法密钥、登录 Cookie 或推流码。
3. 首次成功后会显示已连接。新评论按接口建议的间隔刷新，最短 3 秒。程序约每 90 秒在下一次刷新前复核直播状态。遇到换场、拒绝、验证或连接失败会停止，恢复前请重新核对许可。

该入口使用 `live.kuaishou.com` 的公开页面和 `livev.m.chenzhongtech.com` 的移动评论接口。对重叠评论按本场消息编号去重。没有编号时，按时间、作者和内容区分，同一毫秒的相同发言可能合并。已标为不可见的内容不会显示。接口没有提供可靠的撤回通知、礼物数量和金额。站点改版、地域限制或要求登录都可能导致它不可用。

实现参照[公开房间结构](https://github.com/wzgrx/PureLive/blob/dd13848fc75c8e8ffdb5cc60ffded30ddff1f933/packages/live_core/lib/src/sites/kuaishou/kuaishou_api.dart)、[评论字段](https://github.com/wzgrx/PureLive/blob/dd13848fc75c8e8ffdb5cc60ffded30ddff1f933/packages/live_danmaku/lib/src/sites/kuaishou.dart)和[合成样例](https://github.com/wzgrx/PureLive/blob/dd13848fc75c8e8ffdb5cc60ffded30ddff1f933/fixtures/kuaishou/danmaku/S17-synthetic/cases.json)。已做[本机测试](acceptance.md)，真实场次仍待获准验证。

## 主播怎么连接玩法互动

1. 在工作台粘贴 `live.douyin.com/123456` 或 `live.kuaishou.com/u/channel` 形式的实际直播链接，选择对应的 **获批玩法互动**。
2. 填写自己应用的 HTTPS 接收服务地址与独立配对密钥。建议勾选仅本次使用。桌面无需应用密钥、身份绑定码或 Cookie。
3. 应用设置，再连接房间。服务接通后，直到本场第一条有效互动到达，仍会显示等待状态。核对场次、上游任务和设备时钟，再检查玩法是否命中指令。
4. 结束时断开房间，并在原玩法完成本场结束流程。换场后重新绑定，检查服务器的场次设置。

## 开发者部署

`go build -o partner ./cmd/partner` 可构建独立接收程序。每个平台分别运行一次 `./partner -generate-key`，将输出安全保管。用服务器的密钥管理工具注入环境变量，避免写入命令历史、代码、录屏或工单。

| 变量 | 填写内容 |
| --- | --- |
| `PARTNER_ORIGIN` | 应用登记的 HTTPS 源，例如 `https://live.example.org`，不含路径 |
| `DOUYIN_APPROVED`、`DOUYIN_WEB_ROOM` | 获准后设为 `true`，另填分享页的数字房号 |
| `DOUYIN_ROOM_ID` | 本次直播的真实场次 ID，按平台返回值填写，勿用网页房号猜测 |
| `DOUYIN_PUSH_SECRET`、`DOUYIN_PAIR_KEY` | 平台签名用的应用密钥、该服务单独生成的配对密钥 |
| `KUAISHOU_APPROVED`、`KUAISHOU_WEB_ROOM` | 获准后设为 `true`，另填链接 `/u/` 后面的账号 |
| `KUAISHOU_APP_ID`、`KUAISHOU_APP_SECRET` | 获准应用的 ID 与密钥 |
| `KUAISHOU_ROOM_CODE`、`KUAISHOU_AUTHOR_OPEN_ID` | 本场的绑定码和对应主播标识，仅保留在服务器 |
| `KUAISHOU_PAIR_KEY` | 快手独立配对密钥 |

只设置所用平台的变量。运行 `./partner` 后端默认监听 `127.0.0.1:17871`。让受信任的 HTTPS 反向代理只向主播开放对应前缀下的 `POST /connect`、`/poll`、`/disconnect`。保留请求体与 Authorization，代理超时建议至少 25 秒，关闭缓存和敏感请求日志。不要暴露桌面控制台、OBS 或下列内部副本入口。

原玩法服务继续负责鉴权、绑定、任务、实际业务处理、确认、结算与停止。它可在本应用的受控环境内将获准事件的**原始字节及原签名头**异步复制给以下本机入口。副本失败不能中断原玩法，接收程序的 2xx 仅表示处理了副本，切勿据此向平台上报玩家已收到道具或画面已渲染。

| 本机 POST 入口 | 所需信息 | 可显示的内容 |
| --- | --- | --- |
| `/douyin/events` | [抖音数据推送](https://developer.open-douyin.com/docs/resource/zh-CN/interaction/develop/server/live-room-scope/data-open/data-open-desc)的 JSON 数组及 `X-Msg-Type`、`X-Nonce-Str`、`X-Roomid`、`X-Timestamp`、`X-Signature` | 指令评论、礼物数量与原值（分）、点赞数、粉丝团加入和升级 |
| `/kuaishou/events` | [快手互动推送](https://open.kuaishou.com/miniPlayDocs/technologyrelated/Affiliatedability/basicability/localdevelopment.html)的 `LIVE_INTERACTION_DATA` JSON 及 [kwaisign](https://open.kuaishou.com/docs/develop/server/epay/appendix.html) | 评论、礼物名称与数量、原值（快币）、点赞、关注、分享、粉丝团与贵族 |

保留 `Content-Type: application/json`，不要重排 JSON。接收程序限制单次请求 512 KiB、512 条，检查签名、五分钟内的发送时间和本场绑定。错误签名、错误房间会被拒绝，测试、压测及不认识的事件不会进入聊天栏。不会传递用户 OpenID、账号头像或绑定码。每平台只接收一个桌面会话，保留至多 512 条待取事件，按最近 8,192 个事件标识去重。断开后清空，断网后由租约回收。

## 自检

运行 `go test ./internal/partner/... ./cmd/partner` 可离线检查签名向量、错场、重放、金额精度、断开与重连。真机联调应在自己的测试场次分别对照一条命中指令、一条不匹配的评论和平台许可的测试事件。勿为测试购买道具。只记录事件类型、计数和结论。
