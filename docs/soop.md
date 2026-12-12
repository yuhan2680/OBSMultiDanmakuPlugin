# SOOP（숲）

## 只看公开直播

1. 复制播放器里的网址，例如 `https://play.sooplive.com/channel/123456789`。
2. 粘贴到直播工作台，选 **只读直连**，点 **连接聊天**。
3. 看到“已连接”后等待新消息。不会补发连接前的历史评论。

只填 `play.sooplive.com/channel` 会查找当前直播，未开播时每 30 秒重试。链接带场次编号时只连这一场。兼容旧的 `play.afreecatv.com` 和 `play.sooplive.co.kr` 链接。旧链接会转换到 SOOP 播放器地址。

直播台读取文字和昵称，识别星气球、视频星气球、广告气球、订阅、赠订和 OGQ 表情标识。气球数量按 `별풍선` 或 `애드벌룬` 显示，不能据此计算实付金额或主播收入。私聊、管理通知、进房名单不显示。平台没有提供可核对的撤回编号时，已显示的消息需要在本机手动清除。

直连使用非官方网页协议。仅在平台规则和房主允许时使用。遇到年龄、订阅、密码等限制会停止，不尝试登录或绕过。公开评论区也可以手动选择[浏览器扩展](../extras/browser-chat/README.md)。扩展配对时会锁定播放器打开的本场编号。切换直播后请重新开启接收。

## 主播使用自己的 SOOP 应用

这条连接面向已获准使用 SOOP Open API 聊天室接口的主播。没有获准应用时，公开直播请按上面的步骤操作。

1. 在自己的[SOOP 开发者应用](https://developers.sooplive.com/)中完成主播授权。请核实获准使用 `/broad/access/chatinfo`，并使用该应用发给当前主播的 **Access Token**。
2. 在对应频道展开 **接入协议**，选择 **SOOP 官方聊天室**，在本机密码框里填入访问令牌，点击 **应用设置**。
3. 点击房间旁的连接按钮。直播台会核对账号、场次和聊天节点。授权不足或失效时请在自己的应用重新授权。连接失败时不会自动改成访客模式。

令牌只发给 `https://openapi.sooplive.com/broad/access/chatinfo`，聊天室使用独立的临时入场票据。令牌仅在当前方案的内存中使用。点击 **清除官方凭据**、切换到另一主播或退出程序都会清除本机令牌。撤销平台授权仍需通过原应用办理。请勿填写登录密码、Cookie、Client Secret 或推流码，也不要把令牌发到聊天或 issue。

此模式目前需要已有的令牌。没有核实 SOOP 对本地回调及授权状态校验的支持，因此未启用 SOOP 的一键授权或自动取推流码。真实官方应用接入仍需获批主播复核。公开接收结果和本机协议测试见[验收记录](acceptance.md)。

## 接入依据

公开播放器和聊天字段参考 [Streamlink 的 SOOP 播放器适配](https://github.com/streamlink/streamlink/blob/master/src/streamlink/plugins/soop.py)、[stream4j SOOP 说明](https://github.com/bbobbogi/stream4j/blob/main/docs/platforms/soop.md)及 [SOOP 聊天事件示例](https://github.com/reindeer002/soop)。主播端接口与入场流程对照了 [DonationAPI 的 SOOP 适配](https://github.com/RTUStudio/DonationAPI/tree/main/Services/SOOP)。这些社区资料仅用于确认消息格式。实际权限以 SOOP 审批为准。
