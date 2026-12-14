# 本机数据使用与撤销授权

仅在主动启动「实播联调」时，程序新建临时目录并强制在内存中保留凭据。退出后清理临时方案，并在启动目录或用户目录生成本机 JSON 报告和离线 HTML 摘要，包含系统与版本、开始时间、时长、连接与授权计数、核对项和退出结果。报告不包含账号、密钥、房间、聊天正文或端口号，不会自动上传。请自行删除不再需要的报告。意外断电或强制结束可能留下临时设置。

「音画检查」单独读取你选择的本地录像，分析中央闪光和提示音。Windows 默认使用系统媒体组件。选择 `-ffmpeg` 或使用 macOS、Linux 时，会把文件路径交给本机 PATH 中的 FFmpeg。请使用可信的程序和自有录屏。检查器不启动本地服务、不连接直播平台、不保存或上传文件内容。文字和 JSON 结果均不含路径或文件名。手动输入命令时，文件路径可能保存在终端历史中。

OBS 多平台直播台由主播在自己的设备上运行。设置、凭据引用和窗口位置保存在当前用户的配置目录。平台推流地址和密钥、API Key、身份码及 OAuth 令牌由系统凭据库保存，选择「仅用于本次运行」时保存在进程内存中。OBS WebSocket 配对密码只用于当前连接。

启用输出后，应用直接向所选接入点发送 OBS 音视频。连接聊天时，应用向选定的平台请求该房间及授权所需的频道、场次或消息数据，并在本机显示来源、用户名、消息和平台返回的富事件。自动等待开播等选项会在后台查询已选平台。授权读取推流信息、手动发言和回复均为独立操作。上传、分享或更改直播间可见范围由主播在相应创作后台控制。

聊天最多保留最近 5,000 条。YouTube 事件会在约 29 天后从内存清除。Twitch 聊天与官方表情约 23 小时后清除，自行导入的图片分开管理。应用退出后，本次聊天随进程释放。「清空」清除本机保留的消息；它不会修改平台上的原始聊天。下载聊天记录需要选定平台并确认，下载文件由主播自行保存和删除。脱敏诊断只含环境、状态与计数。加载频道表情时，Twitch 会核对本人频道。第三方目录只接收你确认提供的公开编号或频道名，不会收到平台登录凭据或聊天内容。主动同步表情包时会访问所选服务，启用版本提醒时会定期连接本仓库的 GitHub Releases。

停止使用某个平台时，可断开连接、撤销 OAuth，并在平台设置中清除该方案的本机凭据。可在 Google 或 Twitch 账户中检查和撤销第三方访问。使用 YouTube 的功能须遵守其服务条款和隐私政策。

确认撤销 Google 或 Twitch 授权时，本机会断开该路聊天、清空消息、关闭推流信息读取。成功重新授权、换应用 ID 或撤销时，旧授权取得的字段会被移除并停用使用它们的转推。手填值及旧版无来源记录的值会保留。网络失败时会保留令牌供重试，请在账号后台核对平台授权状态。要让原推流码失效，请在平台重置。

虎牙、快手和 TwitCasting 的只读直连需逐次确认许可。快手会读取公开直播页，将场次编号与分页游标发送至 livev.m.chenzhongtech.com。这些直连不使用登录 Cookie 或平台应用凭据。

TwitCasting 的主播授权可选。程序核对应用和频道，只为该主播读取礼物和按需取得推流信息。主播令牌、带签名的服务器和推流码仅保留在内存。清除本机授权会停止这一转推并清除该频道的聊天记录。应用凭据需另行清除。请在 TwitCasting 账户的应用设置中解除平台授权。

CHZZK 公开只读连接不使用登录凭据。官方模式会核对主播所属频道并申请聊天、赞助和订阅事件。按需取得推流码后，启用内置服务器将通过明文 RTMP 发送密钥和音视频。主播令牌与推流码只在内存使用。清除本机授权会停止该路并清理本机聊天。应用凭据需另行清除，撤销平台授权请到账号后台操作。

CiMe 公开聊天使用临时访客会话。官方模式核对频道，按授权范围接收互动，只在请求时读取推流码。请另填工作室提供的服务器地址。主播令牌和推流码只在内存中使用。明文 RTMP 会发送未加密的密钥和音视频。可清除本机授权，或单独向 CiMe 撤销授权。

SOOP 公开聊天室使用访客连接，无需登录。主播模式只向 SOOP Open API 提交本频道的访问令牌，使用单独的临时票据加入聊天室。令牌只存在内存中，切换主播、移除凭据或退出程序即清除。请另到原应用撤销授权。

Picarto 使用公开频道接口核对直播状态。机器人模式按平台要求把本频道令牌放在加密聊天连接的请求路径中。只保存在本次运行的内存里，切换频道、清除凭据或退出即清除。请勿分享代理日志。此平台聊天仅供实时显示，约五分钟后清除，不提供导出。 访客直连需逐场确认书面许可，向 Picarto 提交频道名并用临时匿名凭据连接，不使用机器人令牌或登录 Cookie。

Altstream 使用公开接口读取频道状态和近期消息，默认只显示连接后的新事件。无需登录。手动加载频道表情时才会查询你指定的公开频道及贴图，图片保留在内存。

Rumble 观看页会把公开路径发给 Rumble 的嵌入信息接口，弹出聊天室和嵌入链接可在本机解析。主播直播 API 网址含私密密钥，仅在本次运行的内存中使用，切换场次或退出即清除。请勿分享网址或代理记录。只解读所选场次的公开聊天，忽略返回的推流码和账号动态。获准直连不使用 API 网址。

Owncast 仅保存公开域名和所选协议。签名回调密钥由本机生成，复制后会进入系统剪贴板，填入 Owncast 后由该站点保存。每次确认访客直连都会向指定站点注册匿名访客，可能公开显示进出房提示。访客令牌只在当前连接中使用，不读取浏览器的登录状态。手动加载站点表情时，会向已选域名请求公开配置、表情目录和图片。

VK Video Live 官方接入仅需应用的 Client ID。系统浏览器回调页先移除地址片段，再把令牌交给本机。令牌和推流信息仅保留在内存中，过期、退出或清除本机授权后失效。只读聊天不申请取码权限。主动申请取码时会向平台核对当前用户和频道归属。访客直连须逐场确认许可，仅使用公开访客连接，不共享账号授权。

17LIVE 官方插件联动只连接你逐场确认的本机聊天端口。另选访客直连时，需先取得平台书面许可。直播台会向 17LIVE 核对当前场次并获取匿名访客凭据，仅用于本次 Ably 加密连接。请勿分享连接网址或代理日志。

Kick 主播取码与聊天相互独立。取码时只请求频道与推流码读取权限。应用密钥和平台令牌只用于本次请求。核对频道后，推流地址和密钥仅保存在内存。清除推流信息将停用该路，解除平台授权需在 Kick 账号中另行操作。

Kick 聊天按本机接收时间约 23 小时后清除。仅在拥有内容权利或获得 Kick 书面许可时保存文件，遵守用户选择和删除请求。可选官方奖励回调的接收服务可能收到兑换附言，桌面只接收已通过的奖励信息，不接收兑换附言。 手动加载原生表情时只向 Kick 图片服务请求当前频道最近的表情编号，图片在内存中约一小时后清除。

哔哩哔哩原生表情和礼物图只在手动确认后加载。程序会从当前房间中选择最多 24 个图片编号，向哔哩哔哩图片服务请求图片，不发送房间号、聊天内容或登录凭据。图片仅在内存中缓存约一小时。

手动确认后，AcFun 直连从 ty2.a.kwimgs.com 请求表情、从 static.yximgs.com 请求礼物小图。斗鱼直连从 gfs-op.douyucdn.cn 请求礼物小图。每个平台每次最多 24 张。图片请求不含房间号、消息、访客令牌或登录凭据。图片在内存中保留约一小时。

CHZZK 原生表情需手动确认。仅在获准时加载。向 ssl.pstatic.net 和 nng-phinf.pstatic.net 请求最近的图片，最多 24 张。订阅表情的路径包含当前频道编号。不会把消息正文或登录凭据发送到图片服务，缓存只保留在内存中约一小时。

SHOWROOM 礼物图仅在手动确认后向 static.showroom-live.com 请求，每次最多 24 种。请求只含公开礼物图片编号和尺寸，不含房间号、消息或登录凭据。图片只在内存中保留约一小时。
Windows 私有悬浮窗可以显示本次已加载的表情。它只读取本机图片缓存，不额外联网。开启允许采集后，该窗口只显示文字。

YouTube 网页直连仅在手动确认后向 yt3.ggpht.com 请求本场最近的自定义表情，每次最多 24 张。请求只含公开图片标识和尺寸。视频 ID、聊天内容和登录凭据留在本机。图片在内存中保留约一小时。

选用 N Air 或本机接收时，只有掌握本次配对信息的程序才能提交事件。选用 TikFinity 时会连接本机运行的第三方应用。请核对账号和来源，并在使用前了解该应用与平台共享的数据。停止本机接收后，请按需另行关闭外部工具。

可选的哔哩哔哩 Web 登录凭据与推流凭据采用相同的存储方式。AcFun 的访客连接使用独立子进程。扩展房间标识和协议选择随直播方案保存和导出，官方接口凭据默认只在本次运行中保留。可选浏览器扩展只在手动开启后转发选定公开区域的新增作者、评论文字和主动选择的互动类型、消息编号、徽章、表情文字、金额、单位及撤回标记，不读取 Cookie。请勿选择私聊、付费区或个人资料。关闭接收或切换方案会使该接收会话失效。

选择合作应用开播后，哔哩哔哩的授权、昵称、账号标识和本场凭据经过你指定的合作服务器。请仅使用可信服务。配对密钥只用于创建会话，临时推流地址、授权令牌不写入方案。直播台会在你确认开播后调用开播接口，启用输出才转发音视频。下播或解除授权后清除对应服务器会话。

使用官方事件接收服务时，已授权平台会把所选直播间的聊天、互动和公开身份信息发送给你指定的服务器。服务器只向配对的本机提供这一房间的事件，临时队列保存在内存中。断开会清除队列，主动创建的订阅会尝试取消。请仅使用可信服务。

## 繁體中文

僅在主動啟動「實播聯調」時，程式建立暫存目錄，憑證只保留在記憶體中。退出後清理暫存方案，並在啟動目錄或使用者目錄產生本機 JSON 報告與離線 HTML 摘要，包含系統和版本、開始時間、時長、連線與授權計數、核對項目及退出結果。報告不含帳戶、金鑰、房間、聊天內容或連接埠號碼，不會自動上傳。請自行刪除不再需要的報告。強制結束可能留下暫存設定。

Kick 實況主取碼與聊天彼此獨立。取碼時僅請求頻道和串流金鑰讀取權限。應用程式密鑰和平台權杖僅用於本次請求。核對頻道後，串流網址和金鑰只保存在記憶體。清除串流資訊將停用該路，解除平台授權請在 Kick 帳戶中另行操作。

Kick 聊天依本機接收時間約 23 小時後清除。只在擁有內容權利或取得 Kick 書面許可時儲存檔案，並遵守使用者選擇和刪除要求。選用官方獎勵回呼時，接收服務可能收到兌換附言，桌面只收到已核准的獎勵資料，不含兌換附言。 手動載入原生表情時只向 Kick 圖片服務請求目前頻道最近的表情編號，圖片在記憶體中約一小時後清除。

嗶哩嗶哩原生表情只會在手動確認後載入。程式會從目前的直播間選取最多 24 個圖片編號，向嗶哩嗶哩圖片服務要求圖片，不會傳送房間號碼、聊天內容或登入憑證。圖片只在記憶體中快取約一小時。

手動確認後，AcFun 直連從 ty2.a.kwimgs.com 請求表情、從 static.yximgs.com 請求禮物小圖。鬥魚直連從 gfs-op.douyucdn.cn 請求禮物小圖。每個平台每次最多 24 張。圖片請求不含房間號碼、訊息、訪客權杖或登入憑證。圖片在記憶體中保留約一小時。

CHZZK 原生表情需要手動確認。僅在獲准時載入。向 ssl.pstatic.net 和 nng-phinf.pstatic.net 請求最近的圖片，最多 24 張。訂閱表情的路徑包含目前頻道編號。不會將訊息內容或登入憑證傳送至圖片服務，快取僅在記憶體中保留約一小時。

SHOWROOM 禮物圖片僅在手動確認後向 static.showroom-live.com 請求，每次最多 24 種。請求只含公開禮物圖片編號與尺寸，不含房間號碼、訊息或登入憑證。圖片只在記憶體中保留約一小時。
Windows 私有懸浮窗可以顯示本次已載入的表情。它只讀取本機圖片快取，不額外連線。開啟允許擷取後，該視窗只顯示文字。

YouTube 網頁直連僅在手動確認後向 yt3.ggpht.com 請求本場最近的自訂表情，每次最多 24 張。請求只含公開圖片識別碼與尺寸。影片 ID、聊天內容和登入憑證留在本機。圖片在記憶體中保留約一小時。

虎牙、快手和 TwitCasting 的唯讀直連需逐次確認許可。快手會讀取公開直播頁，將場次編號與分頁游標送至 livev.m.chenzhongtech.com。這些直連不使用登入 Cookie 或平台應用程式憑證。

TwitCasting 的實況主授權可選。程式核對應用程式和頻道，只為該實況主讀取禮物，並按需取得串流資訊。實況主權杖、含簽章的伺服器網址和串流金鑰僅保留在記憶體。清除本機授權會停止這一路轉推並清除該頻道的聊天記錄。應用程式憑證需另行清除。請在 TwitCasting 帳戶的應用程式設定中解除平台授權。

CHZZK 公開唯讀連線不使用登入憑證。官方模式會核對實況主的頻道並請求聊天、贊助和訂閱事件。取得串流金鑰後，啟用內建伺服器將透過未加密的 RTMP 傳送金鑰與影音。實況主權杖和串流金鑰只在記憶體使用。清除本機授權會停用這一路並清除本機聊天。應用程式憑證需另行清除，解除平台授權請到帳戶後台操作。

CiMe 公開聊天使用臨時訪客連線。官方模式核對頻道，依權限接收互動，僅在要求時讀取串流金鑰。請另填工作室提供的伺服器網址。實況主權杖和金鑰只存於記憶體。明文 RTMP 會傳送未加密的金鑰和影音。可清除本機授權，或另向 CiMe 撤銷授權。

SOOP 公開聊天室採訪客連線，無須登入。實況主模式只將本頻道的存取權杖傳給 SOOP Open API，並使用獨立的臨時票證加入聊天室。權杖僅存於記憶體，切換實況主、移除憑證或結束程式即清除。請另至原應用程式撤銷授權。

Picarto 使用公開頻道介面核對直播狀態。機器人模式依平台要求將本頻道權杖放在加密聊天連線的請求路徑中。僅存於本次執行的記憶體，切換頻道、清除憑證或結束程式後清除。請勿分享代理伺服器記錄。此平台聊天僅供即時顯示，約五分鐘後清除，無法匯出。 訪客直連需逐場確認書面許可，向 Picarto 提交頻道名稱並以臨時匿名憑證連線，不使用機器人權杖或登入 Cookie。

Altstream 以公開介面讀取頻道狀態與近期訊息，預設只顯示連線後的新事件。無須登入。僅在手動載入頻道表情時查詢你指定的公開頻道與貼圖，圖片保留於記憶體。

Rumble 觀看頁會將公開路徑傳給 Rumble 的嵌入資訊介面，彈出聊天室和嵌入連結可在本機解析。實況主直播 API 網址含私密金鑰，僅供本次執行使用，切換場次或結束程式即清除。請勿分享網址或代理伺服器記錄。只讀取所選場次的公開聊天，忽略回傳的串流金鑰與帳號動態。獲准直連不使用 API 網址。

Owncast 僅儲存公開網域及所選協定。簽章回呼密鑰由本機產生，複製後會進入系統剪貼簿，填入 Owncast 後由該站點儲存。每次確認訪客直連都會向指定站點註冊匿名訪客，可能公開顯示進出房提示。訪客權杖僅用於目前連線，不讀取瀏覽器登入狀態。手動載入站點表情時，會向已選網域要求公開設定、表情目錄及圖片。

VK Video Live 官方接入只需應用程式的 Client ID。系統瀏覽器回呼頁先移除網址片段，再將權杖交給本機。權杖和串流資訊只存在記憶體中，過期、結束程式或清除本機授權後失效。唯讀聊天不申請取碼權限。主動申請取碼時會向平台核對目前使用者和頻道歸屬。訪客直連須逐場確認許可，僅使用公開訪客連線，不共用帳號授權。

17LIVE 官方外掛程式連動只連接你逐場確認的本機聊天連接埠。另選訪客直連時，須先取得平台書面許可。直播台會向 17LIVE 核對目前場次並取得匿名訪客憑證，僅用於本次 Ably 加密連線。請勿分享連線網址或代理伺服器記錄。

確認撤銷 Google 或 Twitch 授權時，本機會中斷該路聊天、清除訊息、關閉串流資訊讀取。成功重新授權、更換應用程式 ID 或撤銷時，會移除舊授權取得的欄位並停用使用這些欄位的轉推。手填值及舊版無來源紀錄的值會保留。網路失敗時會保留權杖供重試，請在帳戶後台核對授權狀態。如要讓原串流金鑰失效，請在平台重設。

使用 N Air 或本機接收時，只有持有本次配對資訊的程式才能提交事件。選用 TikFinity 時會連線至本機執行的第三方應用程式。請核對帳戶和來源，並在使用前瞭解該程式與平台共用的資料。停止本機接收後，請視需要另行關閉外部工具。

使用官方事件接收服務時，已授權平台會將所選直播間的聊天、互動和公開身分資訊傳送給指定的伺服器。伺服器僅將該房間的事件提供給配對的本機，暫存佇列保存在記憶體中。中斷連線會清除佇列並嘗試取消新建的訂閱。請僅使用可信服務。

使用合作開播時，指定的合作伺服器會處理嗶哩嗶哩授權、暱稱、帳號識別碼與本場憑證。請僅使用可信服務。配對金鑰只用於建立工作階段，臨時推流網址及授權權杖不寫入方案。明確確認後才會開播，啟用輸出才會轉發影音。下播或解除授權後會清除對應伺服器工作階段。

本程式直接將 OBS 音視訊傳送至主播指定的端點，並在本機讀取和顯示選定房間的訊息、使用者名稱及平台事件。憑證預設存放於系統憑證庫，也可只在本次執行的記憶體中保留。OBS 配對密碼只用於當前連線。自動等待開播會查詢選定平台，讀取串流金鑰與傳送訊息均需另外啟用。

最近 5,000 個聊天事件保存在記憶體中，YouTube 事件約 29 天後清除。Twitch 聊天與官方表情約 23 小時後清除，自行匯入的圖片另行管理。結束程式、清空本機記錄，或在平台設定中撤銷授權、清除憑證，即可管理本機資料。自行下載的聊天檔案由主播保存與刪除。匿名化診斷僅含環境、狀態與計數。載入頻道表情時，Twitch 會核對本人頻道。第三方目錄只接收你確認提供的公開編號或頻道名稱，不會收到平台登入憑證或聊天內容。手動同步表情包會聯絡選定服務，啟用版本提醒則會檢查 GitHub Releases。

嗶哩嗶哩 Web 登入資料與推流金鑰採用相同的儲存方式。AcFun 訪客連線由獨立子程序執行。擴充平台的房間識別碼和協定選擇隨方案儲存和匯出，官方介面憑證預設僅於本次執行保留。瀏覽器擴充功能只在手動開啟後轉送所選公開區域的新增作者、留言文字和自選的互動類型、訊息編號、徽章、表情文字、金額、單位及撤回標記，不讀取 Cookie。請勿選取私聊、付費區域或個人資料。停止接收或切換方案會結束該次接收。

## English

Only an explicitly requested live check creates an isolated profile and forces credentials to stay in memory. On exit, the supervisor removes the temporary profile and saves a JSON report and its offline HTML summary in the launch folder or home directory. It contains the OS and build, start time, durations, connection and authorization counters, manual checks and shutdown results. Account and room IDs, credentials, messages and port numbers are excluded. Reports stay local until you choose to share or delete them. An abrupt termination may leave temporary settings behind.

If you select an official webhook service, the authorized platform sends chat, interactions and public user details to the server you choose. The server keeps a temporary in-memory queue for the paired desktop and the configured channel. Disconnecting clears the queue and requests removal of any subscriptions created for this connection. Use only a server you trust.

Optional Bilibili partner broadcasts send authorization data, display name, account ID and broadcast credentials through your chosen server. Use a trusted operator only. Pairing creates a session. Temporary stream URLs and OAuth tokens stay out of profiles. Going live requires confirmation and sending OBS media requires enabling output. Ending the broadcast or revoking access clears the corresponding server session.

The console runs on the broadcaster’s computer. It sends OBS audio and video directly to selected stream endpoints. When a chat connection is enabled, it retrieves the channel, broadcast and chat data needed for that connection, including message text, names and provider events. Optional live detection queries the selected service in the background. Reading an ingest key and sending a message require separate operator actions. The broadcaster controls visibility in the platform’s own dashboard.

Kick stream key lookup is independent of chat and only requests read access to the channel and stream key. The client secret and OAuth tokens are used for that lookup only. After verification, the address and key stay in memory. Forgetting the key stops that output. To revoke platform access, remove the app in your Kick account.

Kick messages expire from memory about 23 hours after local receipt. Save a file only if you hold the rights or have written permission from Kick. Respect user choices and deletion requests. If enabled, the official rewards service may receive private redemption notes. It sends accepted rewards to the desktop without those notes. Manually loading native emotes sends only recent emote IDs from this channel to Kick's image service. Images expire from memory after about an hour.

When you confirm loading Bilibili emotes, the app requests up to 24 recent images from Bilibili’s image service. Only the image identifiers are sent. The room number, messages and login credentials stay private. Images remain in memory for about an hour.

After confirmation, AcFun direct chat loads emotes from ty2.a.kwimgs.com and gift images from static.yximgs.com. DouYu loads gift images from gfs-op.douyucdn.cn. Each platform requests up to 24 images at a time, without room numbers, chat, guest tokens or login credentials. Images stay in memory for about an hour.

Load CHZZK emotes only with permission. After confirmation, the app requests up to 24 recent images from ssl.pstatic.net and nng-phinf.pstatic.net. Subscription paths include the current channel ID. The request excludes messages and login credentials. Images stay in memory for about an hour.

After confirmation, SHOWROOM requests up to 24 gift images from static.showroom-live.com. Only the public gift IDs and image sizes are sent. These requests exclude room IDs, chat and login credentials. Images stay in memory for about an hour.
Private Windows overlays read emotes from this session’s local cache without making additional network requests. Overlays with capture enabled show text only.

After confirmation, YouTube web chat requests up to 24 recent custom emoji from yt3.ggpht.com. The requests contain only public image identifiers and sizes. They exclude video IDs, messages and credentials. Images stay in memory for about an hour.

The system keyring holds credentials unless the operator chooses session-only storage. The OBS pairing password stays in memory for the connection. Up to 5,000 chat events are retained in memory, with YouTube events removed after approximately 29 days. Twitch messages and official emotes expire after about 23 hours. Your own imported images are separate. Exiting the app clears the session. Clearing local history leaves the original platform messages intact. The operator can explicitly export one channel’s messages and is responsible for deleting the downloaded file. Redacted diagnostics contain environment information, states and counters. Syncing emotes contacts the selected providers. Twitch verifies your own channel for its custom emotes. Third-party directories receive only the public reference you choose to submit. The console never forwards Twitch or YouTube credentials or chat contents to those directories. Enabling release notices contacts this repository’s GitHub Releases endpoint.

Authorized read-only access to Huya, Kuaishou and TwitCasting requires a fresh confirmation for each connection. Kuaishou reads the public room page and sends the broadcast ID and page cursor to livev.m.chenzhongtech.com. This mode uses no login cookies or credentials from platform applications.

TwitCasting creator access is optional. We check the application and channel before reading your gifts or fetching your stream settings on request. The creator token, signed server address and stream key stay in memory. Forgetting the local grant stops this output and clears its chat. Clear app credentials separately. To revoke platform access, remove the app in your TwitCasting account settings.

CHZZK public chat uses no login credentials. Official access checks the creator's channel and requests chat, donation and subscription events. Enabling the built-in server sends your stream key and media over unencrypted RTMP. The creator token and stream key stay in memory. Forgetting local access stops that output and clears local chat. Remove app credentials separately and revoke platform access in your account settings.

CiMe public chat uses a temporary guest session. Creator access checks the channel, receives events within the granted scopes and reads the key only on request. Enter the server from CiMe Studio separately. The creator token and key stay in memory. Plain RTMP exposes the key and media in transit. You can forget local access or separately revoke the grant on CiMe.

SOOP public chat uses a guest connection without a login. The broadcaster option sends your channel access token only to the SOOP Open API and uses a separate short-lived ticket to join chat. The token stays in memory. Switching broadcasters, removing the credential or quitting clears it locally. Revoke access with the issuing application.

Picarto uses its public channel API to check live status. The bot protocol puts the channel token in the encrypted chat connection’s request path. It stays in memory until you change channels, clear the credential or quit. Keep proxy logs private. Picarto chat is for live display only. It expires after about five minutes and cannot be exported. A read-only guest session requires written permission for each broadcast. It sends the channel name to Picarto and uses a temporary anonymous grant without a bot token or login cookies.

Altstream reads public channel status and recent events without signing in. Only new events are shown. Channel emotes use the public channel you enter and are loaded only on request. Images stay in memory.

Rumble watch links send only the public path to Rumble’s embed metadata service. Popup and embed links resolve locally. Your private Live Stream API URL is kept in memory until you change broadcasts or exit. Do not share it or proxy logs. Only the selected public chat is processed. Stream keys and account activity are ignored. The separately approved viewer connection does not use your API URL.

For Owncast, we save the public domain and selected connection method. Copying a locally generated webhook secret puts it on the system clipboard. Owncast stores it when you configure the webhook. Each approved guest connection registers an anonymous visitor on that server and may show public join and leave notices. Guest tokens are used only for that connection. The app does not read browser logins. Manually loading custom emoji requests public settings, the emoji list and images from the selected domain.

VK Video Live uses your app’s Client ID. The browser callback removes the URL fragment before passing the token to the local app. Tokens and ingest details stay in memory until expiry, exit or local removal. Chat does not request stream key access. Opting in to key access triggers checks of the signed-in user and channel ownership. The separate visitor connection requires permission for this session and uses only public guest access.

17LIVE OBS integration connects only to the local chat ports you confirm. The separate guest reader requires written permission for this broadcast. It checks the session with 17LIVE and obtains an anonymous guest token for this encrypted Ably connection only. Do not share connection URLs or proxy logs.

Disconnect a source, revoke its OAuth access, and clear its stored credentials in the platform settings. You can also review and revoke access directly with the provider. YouTube features are subject to YouTube’s Terms of Service and Google’s Privacy Policy.

Confirming Google or Twitch revocation disconnects that chat, clears its local history and turns off ingest lookup. Revocation, a successful new grant or a change of client ID removes ingest fields fetched under the old grant and disables any output using them. Hand-entered fields and older values with no recorded origin are preserved. A network failure leaves the token available for retry. Check your account for provider confirmation. Reset the key with the provider to invalidate it.

N Air and local event input require the current pairing details to submit events. The optional TikFinity connection reads events from a third-party desktop app. Verify the account and the source, and review what the app shares with the provider. Disconnecting in this console leaves external tools running.

- Google 账号第三方访问 / Google account permissions: https://security.google.com/settings/security/permissions
- Twitch 账号连接 / Twitch connections: https://www.twitch.tv/settings/connections
- YouTube 服务条款 / YouTube Terms of Service: https://www.youtube.com/t/terms
- Google 隐私政策 / Google Privacy Policy: https://policies.google.com/privacy

Optional Bilibili web credentials use the same storage as stream keys. AcFun guest access runs in a separate process. Additional room IDs and protocol choices are saved and exported with your profile. API credentials for these rooms default to session-only storage. After you start it, the optional browser extension relays new author names and text, plus selected event types, message IDs, badges, emote text, amounts, units and retractions from your chosen public area. It does not read cookies. Keep private, paid and personal data out of the selection. Stopping reception or switching profiles ends the receiving session.
