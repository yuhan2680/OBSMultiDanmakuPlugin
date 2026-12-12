# 从本机应用接收互动

这两种接入方式不需要公网服务器。请只向本机配对的可信应用提供配置。程序在选择并连接后才开启一个临时的 `127.0.0.1` 端口。这个端口只接收指定房间的消息，不能控制 OBS、读取聊天记录或获取任何平台令牌。

## 用 N Air 看 NicoNico 评论

1. 同一台电脑打开 N Air 并选择自己的节目。在直播台粘贴该节目的 `https://live.nicovideo.jp/watch/lv…` 链接，选择 **N Air · 官方工具 HTTP 联动** 并连接。原有的网页只读连接仍是默认选项。
2. 打开 N Air 的 **設定 → コメント → HTTP連携**，把 Method 设为 `POST`。回到房间卡片，依次点击 **复制 URL** 和 **复制 Body**，将两项分别粘入对应的输入框。Body 是临时配对信息，勿截图或分享。
3. 点击 N Air 的测试按钮，检查带 **N Air** 标记的测试评论。正式开播前核对两边节目编号。N Air 输出不含节目编号，程序不能独立确认外部软件当前选择了哪一场。
4. 换场前断开连接，在 N Air 停止 HTTP 联动并清除上一场的设置。下次连接需要重新配对。

此模式可接收普通弹幕、主播留言、表情、礼物和广告应援的显示文字。匿名留言不显示姓名。隐藏消息和未识别的内部通知会被忽略。没有金额字段时保留文字，程序不估算价格。参见 [N Air HTTP 联动文档](https://github.com/n-air-app/n-air-app/wiki/http_relation)和[当前的模板替换方式](https://github.com/n-air-app/n-air-app/blob/4d994d6dfc4df8e8a27c715296711c82c74e8d90/app/services/nicolive-program/httpRelation.ts)。

评论和昵称通过本机 URL 的编码参数提交，密钥只在 Body。接收端不记录请求地址。请关闭可能留存此类请求的本机网络调试或录屏工具。

## 连接自己的授权应用

适用于已经能从平台合法获得互动事件的开发者。例如，若自己的直播工具能读取获准的礼物事件，可将它们显示在直播台的同一房间。此入口不授予平台权限，也不会自动从任意网站拉取消息。

1. 选择扩展房间的 **本机接收 · 自有授权应用**，点击连接，复制本场配对信息。将内容交给同机应用，勿把它发给远程服务或写入日志。
2. 应用需独立核对当前平台、真实场次、用户同意状态和允许的用途。只选择获准显示的字段。禁止转发私聊、受限评论、用户标识、令牌、支付记录或登录信息。
3. 可在 Node.js 应用中使用仓库的 [sender.mjs](../extras/local-events/sender.mjs)。配对文字由应用自己的安全输入框读取。示例中的平台和房间应取自上游已授权会话。如不一致，发送器会拒绝转发。

```js
import { sendEvents } from "./extras/local-events/sender.mjs";

await sendEvents(JSON.parse(pairingText), {
  platform: "acfun",
  room: "123456",
  events: [
    { eventID: "sample-1", kind: "text", author: "测试用户", text: "你好" },
    { eventID: "sample-2", kind: "gift", text: "礼物", sourceUnits: "× 2" },
    { kind: "deletion", relatedID: "sample-1" }
  ]
});
```

其他语言也可实现。验证地址是 `http://127.0.0.1:<端口>/events`，将配对 JSON 中的 `url` 移除，以其为 POST 地址。其余字段 `version`、`session`、`platform`、`room` 保持原样，再加入 `events` 数组，发送 `application/json`。禁止代理、重定向和自动重定向重试。请勿放入普通网页，这个接口只接受本机客户端。

| 字段 | 约定 |
| --- | --- |
| `kind` | `text`、`gift`、`subscription`、`membership`、`super_chat`、`super_sticker`、`cheer`、`like`、`follow`、`share`、`raid`、`promotion` 或 `deletion` |
| `eventID`、`relatedID` | 可选原消息标识，最长 256 字节。撤回用 `relatedID` 指向同一配对会话内的原消息 |
| `text`、`author` | 正文最多 2,048 个字符，显示名最多 160 个字符 |
| `badges`、`emotes` | 徽章或表情文本，各最多 128 个字符。可以在视图设置绑定本机表情图片 |
| `sourceUnits`、`amount` | 保留上游单位和精度。金额示例为 `{"decimal":"12.30","currency":"TWD"}`，两个字段都是字符串 |

每批 1 至 24 条，请求体最多 64 KiB。204 表示已接收，400 表示格式错误，403 表示拒绝此次配对或来源，413 表示超限，429 表示接收队列积压。接收端只保留最多 32 个待处理批次。断开、换房间、切换协议或退出后旧配对失效。单次配对最长 12 小时，两分钟没有新消息时界面会恢复为等待。复制完成后，请清理剪贴板及其历史记录。

## 验证范围

`go test -race ./internal/app -run 'TestNAir|TestLocalInput'` 使用真实本机 HTTP 请求验证每个扩展房间、错误配对、匿名评论、重复、撤回、端口释放和换场。设置 Chrome 路径后，`go test -count=1 ./scripts/browserload -run TestBrowserNAirPairing` 还会检查前端配对和消息显示。`node --test extras/local-events/sender.test.mjs` 检查本机发送器的字段白名单、目标地址和重定向拒绝。N Air 和各平台的生产账号还需要实际授权验证。
