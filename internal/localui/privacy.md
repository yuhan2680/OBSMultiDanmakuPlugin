# 本机数据使用与撤销授权

OBS 多平台直播台由主播在自己的设备上运行。设置、凭据引用和窗口位置保存在当前用户的配置目录。平台推流地址和密钥、API Key、身份码及 OAuth 令牌由系统凭据库保存，选择「仅用于本次运行」时保存在进程内存中。OBS WebSocket 配对密码只用于当前连接。

启用输出后，应用直接向所选接入点发送 OBS 音视频。连接聊天时，应用向选定的平台请求该房间及授权所需的频道、场次或消息数据，并在本机显示来源、用户名、消息和平台返回的富事件。自动等待开播等选项会在后台查询已选平台。授权读取推流信息、手动发言和回复均为独立操作。上传、分享或更改直播间可见范围由主播在相应创作后台控制。

聊天最多保留最近 5,000 条。YouTube 事件会在约 29 天后从内存清除。应用退出后，本次聊天随进程释放。「清空」清除本机保留的消息；它不会修改平台上的原始聊天。下载聊天记录需要选定平台并确认，下载文件由主播自行保存和删除。脱敏诊断只含环境、状态与计数。主动同步表情包时会访问所选服务，启用版本提醒时会定期连接本仓库的 GitHub Releases。

停止使用某个平台时，可断开连接、撤销 OAuth，并在平台设置中清除该方案的本机凭据。可在 Google 或 Twitch 账户中检查和撤销第三方访问。使用 YouTube 的功能须遵守其服务条款和隐私政策。

## 繁體中文

本程式直接將 OBS 音視訊傳送至主播指定的端點，並在本機讀取和顯示選定房間的訊息、使用者名稱及平台事件。憑證預設存放於系統憑證庫，也可只在本次執行的記憶體中保留。OBS 配對密碼只用於當前連線。自動等待開播會查詢選定平台，讀取串流金鑰與傳送訊息均需另外啟用。

最近 5,000 個聊天事件保存在記憶體中，YouTube 事件約 29 天後清除。結束程式、清空本機記錄，或在平台設定中撤銷授權、清除憑證，即可管理本機資料。自行下載的聊天檔案由主播保存與刪除。匿名化診斷僅含環境、狀態與計數。手動同步表情包會聯絡選定服務，啟用版本提醒則會檢查 GitHub Releases。

## English

The console runs on the broadcaster’s computer. It sends OBS audio and video directly to selected stream endpoints. When a chat connection is enabled, it retrieves the channel, broadcast and chat data needed for that connection, including message text, names and provider events. Optional live detection queries the selected service in the background. Reading an ingest key and sending a message require separate operator actions. The broadcaster controls visibility in the platform’s own dashboard.

The system keyring holds credentials unless the operator chooses session-only storage. The OBS pairing password stays in memory for the connection. Up to 5,000 chat events are retained in memory, with YouTube events removed after approximately 29 days. Exiting the app clears the session. Clearing local history leaves the original platform messages intact. The operator can explicitly export one channel’s messages and is responsible for deleting the downloaded file. Redacted diagnostics contain environment information, states and counters. Syncing emotes contacts the selected providers. Enabling release notices contacts this repository’s GitHub Releases endpoint.

Disconnect a source, revoke its OAuth access, and clear its stored credentials in the platform settings. You can also review and revoke access directly with the provider. YouTube features are subject to YouTube’s Terms of Service and Google’s Privacy Policy.

- Google 账号第三方访问 / Google account permissions: https://security.google.com/settings/security/permissions
- Twitch 账号连接 / Twitch connections: https://www.twitch.tv/settings/connections
- YouTube 服务条款 / YouTube Terms of Service: https://www.youtube.com/t/terms
- Google 隐私政策 / Google Privacy Policy: https://policies.google.com/privacy
