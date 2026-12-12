# 浏览器公开评论导入

这款可选扩展将直播页上新增的公开评论文字发送到你选定的本机直播台。适用于平台已允许你读取、导入评论，且评论以可见网页文字呈现的场景。每次打开或刷新直播页，都需要手动启用。

<img src="../../docs/images/extension-light.png" width="344" alt="选择本机控制台并点选评论"> <img src="../../docs/images/extension-dark.png" width="354" alt="深色模式中展开手动选择器并核对评论区">

*图中为模拟直播间。实际使用时，请核对当前直播间和控制台地址。*

## 安装

1. 将仓库下载到本机并解压，保留 `extras/browser-chat` 文件夹。
2. Chrome 打开 `chrome://extensions`，Edge 打开 `edge://extensions`。开启「开发者模式」，点击「加载已解压的扩展程序」，选择含有 `manifest.json` 的 `browser-chat` 文件夹。
3. 用同一浏览器打开多平台直播台的本机控制台。已打开的控制台需刷新一次，以便浏览器载入扩展。

扩展在你从工具栏调用时取得当前直播标签页的临时访问权限。常驻的网站权限限于 HTTP 回环地址 `127.0.0.1`。[Chrome 的 activeTab 说明](https://developer.chrome.com/docs/extensions/develop/concepts/activeTab)

## 接收评论

1. 在控制台「更多平台」中选取平台，填入实际房间链接。进入对应房间卡片，点击「开启接收」并确认。保持此标签页打开。
2. 通过房间卡片的链接打开平台直播页。在获得平台许可后，确认所选区域只显示公开评论。请避开私聊、付费内容、观众名单、个人资料和输入框。
3. 在**直播页标签页**点击浏览器工具栏里的本扩展。核对平台与房间号，选择「接收控制台」，勾选已获许可，点击「在直播页点选两条评论」。
4. 按页面提示，依次点击同一列表内两条不同公开评论的**正文文字**。提示框挡住文字时可点「移动提示」。核对青框圈出的区域和预览中的匹配行数、评论区、评论行、正文。需要作者时，点击「点选作者」，再点其中一条评论的作者名。选错可点「重新点选」，按 Esc 可退出。
5. 确认范围只包含公开评论，点击「使用这些选择器」。再次打开工具栏扩展，可核对并修改预填的 CSS。点击「开始导入」才会发送后续新评论。扩展面板可以关闭。
6. 结束时，从同一直播页打开扩展，点击「停止」，在控制台关闭接收。刷新直播页、关闭直播页或更换房间都会结束本次采集。点选结果仅存于当前直播页。

扩展 1.2 需要新版工作台。开始时会核对直播间接收状态。再次打开扩展即可查看工作台确认接收的互动数。工作台切换方案或重新开启接收后，原会话的下一批消息会被拒绝。请在直播页重新核对并启用。

### 手动填写 CSS

也可跳过点选，在扩展面板的「核对或手填选择器」中直接输入 CSS。若直播页还没有两条相同布局的评论，可以等待新评论或使用此方式。

下表用假设的评论区 HTML 演示填写方法。各平台会更新页面，请根据正在使用的直播页选取元素。

| 字段 | 示例 | 作用 |
| --- | --- | --- |
| 评论区容器 | `#public-chat` | 整页中恰好一个元素，且只包围公开评论列表 |
| 评论行 | `.comment` | 容器内一条完整评论对应的元素 |
| 作者 | `.author` | 每条评论行内的显示名称，可留空 |
| 正文 | `.message` | 每条评论行内的公开文字。若整行只有正文，可填 `:scope` |

## 可选的礼物、会员与撤回

展开 **互动类型与撤回** 或 **消息编号、徽章与金额**。所有字段都可留空，只有填写过的选择器会生效。

- 礼物、醒目留言、会员、订阅、打赏、付费贴图、分享、关注、点赞和撤回选择器匹配整行或其中可见的标识。请用能区分事件的标签，避免把普通会员的每条发言都当作入会事件。
- 徽章、表情文字、金额、币种、数量及单位应选择评论行里的可见文字。只展示站点原单位，不换算。金额需为十进制数字，例如 `9.90`。含符号、分组字符或缺币种的文本作为单位信息保留。
- 撤回标识出现在原行时可定位原消息。若撤回是单独一行，请在两种行中配置相同的可见消息编号。编号在直播台中按本次接收会话生成摘要。滚动导致旧行退出列表时不会误判撤回。
- 若网站用同一行替换旧评论，在 **消息编号、徽章与金额** 里选择公开、唯一、稳定的消息编号。程序在可见编号变化时把该行当作下一条消息，同一编号的编辑不会重发。为避免错删，超过 64 个字符的编号会忽略。
- 无法从画布、图像或隐藏数据推断文字和价格。若网页没有公开这些标识，请保持留空。

## AcFun 官方 OBS 弹幕页

从 [AcFun 主播工具](https://live.acfun.cn/settings/help)复制 OBS 弹幕页网址，粘贴到工作台。点击 **开启接收**，由房间号链接打开官方弹幕页，再点选获准显示的公开评论。扩展 1.3.0 起区分普通直播间、OBS 弹幕页和标记为“仅粉丝团”的弹幕页。请使用和工作台一致的页面。程序按网址核对显示范围，实际筛选由 AcFun 页面负责。

弹幕页的样式和显示范围只用于当前标签页，方案里只记录主播 UID 和浏览器模式。关闭工作台或更改显示范围后，请重新粘贴弹幕页地址并配对。此方式没有独立的官方消息 API。

## 支持的直播页地址

| 平台 | 地址示例 |
| --- | --- |
| AcFun | `https://live.acfun.cn/live/123456` 或官方 OBS 弹幕页 `https://live.acfun.cn/room/123456` |
| NicoNico | `https://live.nicovideo.jp/watch/lv123456789` |
| SHOWROOM | `https://www.showroom-live.com/r/room_name` |
| Kick | `https://kick.com/channel` |
| 斗鱼 | `https://www.douyu.com/123456`、`/room/share/123456` 或含唯一 `rid` 的 `/topic` 活动页 |
| ShowLive.tw | `https://showlive.tw/2024/viewfile.php?id=123456&webhost=showlive` |
| 抖音 | `https://live.douyin.com/123456` |
| 虎牙 | `https://www.huya.com/MyRoom` |
| TikTok | `https://www.tiktok.com/@MyChannel/live` |
| TwitCasting | `https://twitcasting.tv/MyChannel` |
| CHZZK | `https://chzzk.naver.com/live/0123456789abcdef0123456789abcdef` |
| CiMe | `https://ci.me/@channel/live` |
| SOOP | `https://play.sooplive.com/channel/123456789` 或频道链接，配对后锁定当前场次 |
| [Picarto](../../docs/picarto.md) | `https://picarto.tv/Artist` 或 `https://picarto.tv/chatpopout/Artist`，只选获准的公开评论区，不能导出 |
| [Altstream](../../docs/altstream.md) | `https://altstream.online/channel` 或 `https://altstream.online/channel/chat`，在接入协议中手动选择扩展 |
| [Rumble](../../docs/rumble.md) | `https://rumble.com/chat/popup/60729383`，仅在获准后选取弹出聊天室的公开评论，无需 API 密钥 |
| [Owncast](../../docs/owncast.md) | `https://stream.example.org/embed/chat/readonly`，使用已获许可的公开自建站域名，不带查询参数。 |
| [VK Video Live](../../docs/vklive.md) | `https://live.vkvideo.ru/streamer`，也接受 `live.vkplay.ru` 和 `vkplay.live` 旧域名。只选取公开聊天。 |
| 17LIVE | `https://17.live/ja/live/27080104`、`https://17.live/zh-Hant/live/12345678` |
| 快手 | `https://live.kuaishou.com/u/MyChannel` |

Kick 和 CHZZK 的频道标识统一为小写。先在房间的「接入协议」中选择「浏览器扩展」。确认控制台卡片与扩展面板显示同一个房间。

## 数据与排查

- **传输内容**包括平台、房间标识、新增评论的作者显示名和正文，以及主动选中的公开互动标签、金额、单位和消息编号。扩展使用浏览器内的消息通道转交给选定的本机控制台，扩展本身无需网络请求。扩展不会保存评论或要求账号、Cookie、推流密钥。
- **已有评论**会在开始时跳过。默认每行只读取一次。配置公开消息编号后，可识别复用同一行元素的新消息。扩展只读取顶层文档中追加的可见文字元素，只有图片、画布、跨域 iframe、封闭组件或复用行又缺少可见编号的页面可能无法导入。平台改版后需要重新检查选择器。浏览器后台节流也可能带来延迟。
- **控制台列表为空**时，请核对控制台网址为 `http://127.0.0.1:<端口>/`，并在安装扩展后刷新这一个标签页。控制台需要包含此扩展对应版本的接收功能。
- **新消息没有出现**时，先检查控制台房间卡片是否已开启接收，再确认选择器相对于容器和评论行的位置。容器被网页替换、目标控制台已关闭，或短时间积压超过 256 行时，扩展会停止采集。重新打开扩展面板可以查看状态。每批最多 24 条，每条正文最多 2048 个 UTF-16 单元。

## 运行测试

从仓库根目录运行 `node --test extras/browser-chat/extension.test.mjs`（Node.js 22.12+）。测试覆盖房间识别、权限范围、消息来源、目的标签页、既有行排除、可见性、批量去重和页面切换。

可将环境变量 `CHAT_TEST_CHROMIUM` 指向支持无头 DOM 导出的 Chrome 可执行文件，再运行 `node --test extras/browser-chat/chromium.test.mjs`。这些测试使用临时浏览器配置和本地 HTML，验证页面点选、作者匹配、选择器预览、正式启用后新增评论转发、隐藏内容排除和停止采集。平台实播需在你已获准的房间中另行验收。

如需验证实际安装的扩展，将 `CHAT_TEST_CFT` 设为 [Chrome for Testing](https://googlechromelabs.github.io/chrome-for-testing/) 或支持扩展调试的 Chromium 路径，运行 `go test -v -count=1 -run TestInstalledBrowserExtension ./scripts/browserload`。测试使用临时配置、模拟直播页及实际本机控制台，不会打开你的浏览器配置或访问真实直播间。
