# 悬浮窗与聊天组件选型

2026-12-07 核对了候选仓库公布的用途、许可证和最近推送日期。日期用于判断继续跟踪上游变化的成本。下表中的候选项目均未作为本程序的运行依赖打包。成品的实际依赖、版本和许可证见 [SBOM](../internal/localui/sbom.json) 与[第三方声明](../internal/localui/notices.txt)。

| 候选项目 | 仓库标注的许可及最近推送 | 与本项目的关系 |
| --- | --- | --- |
| [Transparent Twitch Chat Overlay](https://github.com/baffler/Transparent-Twitch-Chat-Overlay) / [StreamChatOverlay](https://github.com/uruskan/StreamChatOverlay) | GPL-3.0，2026-05-26 / MIT，2026-03-19 | 比较单屏主播的穿透、置顶和交互模式。两者使用 C# 桌面栈。此项目的窗口直接订阅已有的 Go 消息缓冲，保留统一授权和单文件分发。 |
| [blivechat](https://github.com/xfgryujk/blivechat) / [blivechatGUI](https://github.com/sileence114/blivechatGUI) | MIT，2026-08-19 / GPL-3.0，2021-08-25 | 比较消息样式、重复显示和桌面启动体验。GUI 为 Python 项目，直接集成需要分发解释器或额外运行程序。 |
| [AxelChat](https://github.com/3dproger/AxelChat) | 仓库 API 未标注 SPDX 许可证，2026-11-22 | 比较多来源聊天窗口。主播私有分组保留来源标识，未纳入其跨平台计数或分发文件。 |
| [danmaku.rocks](https://github.com/pc035860/danmaku.rocks) / [Stream-danmaku-overlay](https://github.com/egachan3/Stream-danmaku-overlay) | MIT，2026-06-18 / MIT，2026-07-13 | 比较弹幕轨道、速度与可视范围。浏览器扩展和观众可见的 OBS 图层有不同的部署及隐私条件。本工具在浏览器及 Win32 私有窗内分别调度轨道。 |
| [YouTube.js](https://github.com/LuanRT/YouTube.js) / [pytchat](https://github.com/taizan-hokuto/pytchat) | MIT，2026-12-02 / MIT，2021-07-24，已归档 | 两者的代码许可不能授予平台访问权。已实现的选型、配额和审批条件见 [YouTube 接入说明](youtube-modes.md)。 |
| [blivedm](https://github.com/xfgryujk/blivedm) / [bilibili-live-ws](https://github.com/simon300000/bilibili-live-ws) | MIT，2026-08-15 / MIT，2026-08-12 | 比较房间身份、消息类别和二进制传输。Go 适配器复用已有的有界解包器，协议拒绝和操作方批准范围见[聊天协议](chat-protocols.md)。 |

Windows 便携版采用文档化的普通置顶和捕获排除 API。高优先级窗口带的社区示例（包括 TODO 中列出的两个项目）不足以构成稳定的 Windows ABI、UIAccess 使用资格或可信签名。本项目为普通用户进程，独占全屏、其他置顶应用和不同采集后端应在实际环境验收。WebView2 与 Win32 方案的体积、运行时依赖和部署条件见[桌面悬浮窗选型](overlay.md)。

浏览器样式以有版本号的 JSON 导入及校验。布局、字体、颜色和动效均有独立字段。任意 CSS 可包含外部字体、图片请求及覆盖来源标识的规则，因此控制台继续使用本地样式表和同源 CSP。需要定制样式时，可导出预设，更改受支持的字段后导入。
