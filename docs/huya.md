# 虎牙直播间

粘贴 `https://www.huya.com/123456`，将示例数字换成你的房间号。也可以使用直播页的自定义短名。选择方式前请核对[虎牙用户协议](https://hd.huya.com/huyaDIYzt/6811/pc/index.html)和你的授权范围。

| 方式 | 使用条件 | 能看到什么 |
| --- | --- | --- |
| [浏览器扩展](../extras/browser-chat/README.md)（默认） | 有权在直播页读取选中的公开评论区 | 选区里的可见内容 |
| [主播小程序](../extras/huya/README.md) | 获批的主播小程序和登记的服务 | 同意分享的弹幕、徽章和等级 |
| 获准的只读直连 | 虎牙已书面许可本工具接收这场公开直播的互动 | 文字、公开昵称、贵族等级和礼物数量 |

## 只读直连

项目只为已取得平台书面许可的使用者提供这个实验选项。**没有对应许可，请取消连接。** 工作台的确认按钮不会替你申请授权。公开可观看的房间也可能限制自动接收和转播评论。

1. 在工作台粘贴直播间地址。在 **接入协议** 中选择 **虎牙 · 获准的只读直连**。
2. 在虎牙房间旁点 **核对并连接**。确认房间和本场许可。程序会从虎牙直播页核对房间号、短名、主播和直播场次。
3. 等待屏幕显示 **已连接**。礼物有名称时显示名称，缺少名称时显示编号。数量沿用原消息，无法据此推算付款金额。礼物不显示送礼账号和支付单号。
4. 结束时点 **断开**。重连需重新确认。切换主播、房间或账号前先断开。

如果提示无法核对公开直播，请确认正在直播、网址正确、房间允许访问。回放、受限页面、网页重定向和无法核对的场次都会停止。程序每两分钟复核房间信息，发现变化时断开，不能保证立即发现换场。连接中断后不会自动改用其他方式。全程无需输入账号密码、Cookie、推流码或小程序密钥。

## 验证范围

本地模拟页面和聊天室覆盖两种消息封装、订阅确认、换场、超时、取消、消息去重及异常数据。没有使用真实获准直播间，平台改动可能影响可用性。该连接使用网页协议，和[已下线的开发者长连接](https://dev.huya.com/docs/miniapp/dev/open/proto/)无关。

开发者可查阅 [Tars 编码规范](https://github.com/TarsCloud/TarsDocs/blob/1bc6300ab872f9cff6b74427a95d8de353867dc4/base/tars-protocol.md)、[订阅与心跳格式](https://github.com/liuchuancong/pure_live_TV/blob/6a1186630b41df36d0ae4ed7bb996d6c1c745897/lib/platforms/huya/huya_danmaku.dart)、[消息字段](https://github.com/xjbeta/iina-plus/blob/a82b379d43a842819dcc9f768506ccb2110834d0/IINA+/huya.js)和[礼物字段](https://github.com/yaobiao131/BililiveRecorder.Avalonia/blob/379a5cc11f6f2f1fe9b37fa6d9ad77c0ab505fd3/Platform/BIliliveRecorder.Huya/Proto/SendItemSubBroadcastPacket.cs)。本项目只实现订阅、心跳和接收，不提供写入、登录或取流功能。
