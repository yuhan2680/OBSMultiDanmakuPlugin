# 虎牙主播小程序

如果只想在电脑上读取自己有权查看的公开评论，请用[浏览器扩展](../browser-chat/README.md)。这里的代码给已有虎牙主播小程序的开发者使用。它接收[弹幕监听](https://dev.huya.com/docs/miniapp/dev/sdk/hy-ext-context-on-barrage-change/)提供的文字、昵称、徽章、粉丝及贵族等级，最多每 50 毫秒一条。没有礼物推断、发言功能或完整历史记录。

## 使用前

- 按[虎牙开发者运营规范](https://dev.huya.com/docs/miniapp/operation/)核对用途，取得平台、主播和发言人的授权。小程序需展示数据用途和范围、提供撤回和删除途径。不要将数据转发到其他直播间。无法满足条件时保持关闭。
- [hyExt.request](https://dev.huya.com/docs/miniapp/dev/sdk/hy-ext-request/) 需用户授权及登记的公网服务。这里使用平台代理，不需要将任何应用密钥发给主播或写进小程序。服务验证代理声明的应用、主播和房间身份。文字来自主播端小程序，不能作为支付或奖品凭据。
- [旧的服务端长连接](https://dev.huya.com/docs/miniapp/dev/open/proto/)和[已下线的 SDK 接口](https://dev.huya.com/docs/miniapp/dev/sdk/)均不使用。

## 准备接收服务

在应用所属的受控服务器上运行 `go build -o partner ./cmd/partner`。通过 `./partner -generate-key` 生成仅供虎牙桌面配对使用的密钥。通过服务器密钥管理工具注入下列变量，避免写进命令历史和日志。

| 变量 | 内容 |
| --- | --- |
| `PARTNER_ORIGIN` | 该应用已登记的 HTTPS 源，例如 `https://live.example.org` |
| `HUYA_APPROVED` | 获准后设为 `true` |
| `HUYA_APP_ID`、`HUYA_EXT_UUID`、`HUYA_APP_SECRET` | 此应用的 ID、小程序 UUID 和应用密钥 |
| `HUYA_WEB_ROOM` | 观众从浏览器打开的网址中 `huya.com/` 后面的房间名或房间号 |
| `HUYA_ROOM_ID`、`HUYA_PROFILE_ID` | [平台代理](https://dev.huya.com/docs/miniapp/dev/scenario/request/)中的房间号和主播 unionId。限定主播端，要求 `role=P` 且用户就是该主播 |
| `HUYA_PAIR_KEY` | 单独生成的配对密钥 |

启动 `./partner`。将登记域名下的 `POST /huya/events` 反向代理至 `127.0.0.1:17871` 的同一路径。只给主播桌面开放 `/huya/connect`、`/huya/poll`、`/huya/disconnect`。保留 Authorization 和 JSON 请求体，使用 HTTPS，关闭缓存和请求日志，代理超时至少 25 秒。请勿开放 OBS 或桌面控制台端口。

## 在主播端启动

先在电脑上粘贴房间链接，选择 **虎牙 · 主播小程序**，输入 HTTPS 源和桌面配对密钥，保存再连接。看到等待授权互动的提示后，主播才能在小程序内开启监听。若没有活动的电脑会话，服务返回 409，监听会自动解除。

将 [barrage.mjs](barrage.mjs) 作为模块打入小程序。SDK 只保留最近注册的弹幕监听，请由现有小程序统一管理该监听。以下示例中的权限状态、授权名册与提示界面需要由自己的应用提供。

```js
import { startBarrage } from "./barrage.mjs";

const stop = await startBarrage({
  hyExt,
  origin: "https://live.example.org",
  approved: permissions.broadcasterDisplayApproved,
  hasConsent: unionId => viewerConsents.has(unionId),
  onStatus: code => showConnectionStatus(code),
});

// 主播关闭功能、撤销授权、退出或切换房间时调用
await stop();
```

`hasConsent` 必须同步返回布尔值 `true` 才会发送。发言人撤回授权时立即更新名册，按要求清除已有消息和导出副本。发送中已到达服务器的请求无法靠更改名册撤回。用户 unionId 仅供小程序本地检查，不放入消息体。头像和性别也不会发送。

小程序每批最多 32 条、4 KiB，队列最多 128 条。网络错误或服务器 5xx 时只重试一次，并使用相同批次标识。授权不再有效的批次不会重试。服务仅接收一分钟内生成的批次。桌面显示接收时间，SDK 没有提供原始发布时间。

## 离线检查

`node --test extras/huya/barrage.test.mjs` 用模拟 SDK 检查授权、大小限制、重试与停止。`go test ./internal/partner/interactive ./cmd/partner` 验证签名、角色、错房、会话和去重。正式使用前，仍须在已批准的小程序内对照一位同意显示和一位不分享的测试用户，并复查断开后的数据清理。
