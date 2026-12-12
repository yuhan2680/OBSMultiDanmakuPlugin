# CiMe（씨미）

只想看弹幕时，粘贴 `https://ci.me/@频道名/live` 或频道首页链接即可。链接中的频道名是地址栏里 `@` 后的英文标识，例如 `ci.me/@lyn`。主播本人如需官方事件或自动取码，请使用下面的授权方式。

## 读取公开聊天

默认 **只读直连** 使用 CiMe 网页的匿名访客会话。只连接公开、正在直播且允许访客加入的频道。可以接收文字、昵称、徽章、订阅、赠订、打赏及单条消息撤回。平台停止直播会结束连接。直播间尚未开播时会等待重试。请先确认平台和主播允许使用这种方式。网页登录权限和 Cookie 不会传给工作台。

网页协议可能变化。访客被拒绝时请检查房间和访问条件，不会自动切换到另一种方式。参考 [CiMe 网页协议的社区实现](https://github.com/bbobbogi/stream4j/blob/main/docs/platforms/cime.md) 与 [Amazon IVS Chat](https://docs.aws.amazon.com/ivs/latest/ChatMessageAPIReference/Welcome.html)。

## 主播授权

1. 在聊天卡片里选 **接入协议 → CiMe 官方事件**。在 [CiMe 开发者中心](https://developers.ci.me/applications) 登记自己的应用，把卡片显示的回调地址原样复制进去。它类似 `http://127.0.0.1:端口/oauth/cime`。请以你当前看到的端口为准。
2. 为应用选择所需的权限。输入 Client ID 和 Client Secret，按需要选择只在这次运行使用，点 **应用设置**。请勿输入直播账号密码或把密钥发到聊天里。
3. 点击 **授权连接**，在系统浏览器中核对频道和权限。完成后本机接收回调并核对频道标识。借用其他主播的账号不能绑定当前频道。
4. 未取得打赏或订阅权限时，仍可查看已授权的聊天。更改权限后需要重新授权。

| 用途 | 应用读取权限 |
| --- | --- |
| 核对频道并接收聊天 | `READ:USER` 和 `READ:LIVE_CHAT` |
| 打赏和应援礼物 | `READ:DONATION` |
| 订阅 | `READ:SUBSCRIPTION` |
| 读取推流码 | `READ:LIVE_STREAM_KEY` |

权限由应用预先登记。只选择你实际需要的权限。工作台不使用发送、封禁或修改频道设置的权限。应用凭据只用于本机服务，不能把个人应用密钥打包给其他人。详见 [OAuth 授权和撤销](https://developers.ci.me/docs/authentication)、[频道归属](https://developers.ci.me/docs/api-users) 与 [实时事件](https://developers.ci.me/docs/events-sessions)。

打赏按平台单位 **빔** 显示。应援礼物保留种类及数量，金额取平台总额。周边购买使用事件附带的原币种，单独标记，金额缺失时不估算。匿名事件不会携带可能透露身份的昵称或徽章。聊天里仅展示表情代码，不加载消息内的远程图片。参见 [聊天和周边购买](https://developers.ci.me/docs/events-chat)、[打赏](https://developers.ci.me/docs/events-donation) 与 [订阅](https://developers.ci.me/docs/events-subscription)。

## 启用推流

[官方推流接口](https://developers.ci.me/docs/api-lives)只返回推流码。把 CiMe 工作室显示的**服务器地址**填入主播工具，点 **获取推流码**。地址中不要包含密钥。当前支持 `ci.me` 的推流子域下的 `/live` 或 `/app`，以及 [Amazon IVS 的标准推流地址](https://docs.aws.amazon.com/ivs/latest/LowLatencyUserGuide/streaming-config.html)（主机名以 `.global-contribute.live-video.net` 结尾，路径为 `/app`）。请以自己频道实际显示的地址为准。如果地址无法通过校验，请勿尝试替换域名。

取码完成后输出仍处于关闭状态。确认频道、可见范围、码率和服务器后再点 **启用转推**。OBS 已推送到工作台时可能立即开播。优先使用平台提供的 RTMPS。明文 RTMP 会发送未加密的推流码和音视频。

## 停用和撤销

- 要保留聊天，请先点 **停用转推**。
- **清除本机授权** 会停止临时输出并清除本机会话和聊天记录。单独保存的应用凭据可在接入协议中删除。
- **撤销 CiMe 授权** 会向平台撤销本应用的访问权限。失败时可重试或在 CiMe 账号后台解除。要使已有推流码失效，请在平台后台重置。
- 主播访问令牌和取回的推流码仅在本次运行的内存中使用。授权过期后停止该路临时输出，需要重新授权。

公开房间已做只读实测。主播 OAuth、官方事件和推流使用本机样本验证，仍需要获准的真实应用联调。
