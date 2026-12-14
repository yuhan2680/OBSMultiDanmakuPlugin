# Windows 私有弹幕悬浮窗

在本机控制台中选择平台并打开原生悬浮窗。YouTube、哔哩哔哩、Twitch 各有独立窗口。在「桌面悬浮窗」中可一键将哔哩哔哩和 Twitch 合并或拆分，各自的位置会保留。消息按本机接收顺序排列，每条保留平台标签，并优先显示平台提供的时间。清空平台聊天会同步更新相关窗口。YouTube 默认单列。符合[内容所有者协议条件](chat-protocols.md)的主播可在控制台确认本机私有合组，核对当前 OAuth 客户端及自有频道后打开对应的混合窗。该类窗口强制排除采集，并在当前会话授权变更时关闭。

AcFun、NicoNico、SHOWROOM、Kick、斗鱼和通过浏览器扩展接入的公开评论各用独立窗口。在聊天室卡片上点「悬浮窗」即可打开或关闭。在「桌面悬浮窗」中选择房间来源可以调整显示器和外观。切换前三个平台的分组不会关闭这些独立窗口。

消息带有金额、币种或礼物单位时，悬浮窗把这些信息放在正文前。列表内的 YouTube 同编号连击只更新原行，不改变顺序和停留时间。已飞出的弹幕保持原宽度，不会重播。

## 游戏中使用

- 打开后窗口处于锁定穿透状态。按 **Ctrl+Alt+F8** 可在可编辑和穿透之间切换所有已打开的窗口。若快捷键已被占用，可在控制台切换编辑模式。
- 编辑时拖动标题行移动窗口，拖动边缘或四角调整大小，鼠标滚轮翻阅最近消息。基础主题保留 320 条，可单独选择显示器、主题、整体透明度与字号。
- 从聊天分组打开悬浮窗会使用当前聊天视图样式。在悬浮窗设置中也可勾选「应用当前聊天视图样式」。颜色、字重、行距、边框、圆角、阴影、描边以及房间与时间显示选项一起生效。将背景不透明度设为 0 可保留文字并透出游戏画面。更改聊天视图样式后，点击「应用设置」更新该窗口。
- 高级样式支持列表与飞屏。列表可调整对齐、淡出时间和保留上限（最多 1500 条）；飞屏按照实测文字宽度分配轨道，使用速度、行数与显示区域设置。轨道拥堵时间超过两秒时跳过该条动画，仍可在列表中查看。编辑模式向上滚动即可阅读历史。
- 移动和调整后的大小按显示器和逻辑像素保存在用户设置目录下的 `overlay-geometry.json`。显示器断开后，再次打开窗口会选用可用显示器，并将窗口放回工作区内。该文件只包含设备名和窗口几何参数。
- Windows 通知分辨率或桌面合成状态发生变化时，直播台会重新请求普通置顶，并再次检查私有窗口的排除采集状态。分辨率变化后，部分超出屏幕的窗口也会移回临近显示器的工作区。恢复时保持当前应用的焦点。[显示模式变化通知](https://learn.microsoft.com/en-us/windows/win32/gdi/wm-displaychange) · [Windows 窗口位置与层级](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setwindowpos)
## 在悬浮窗里看表情

在控制台打开 **视图设置 → 表情包**，导入自己的图片，或按提示[加载平台表情](chat-protocols.md#频道或指定集合)。保持悬浮窗的 **允许采集** 关闭。列表和滚动弹幕都会使用已加载的图片，无需重新连接房间。

<img src="images/overlay-emotes.png" width="332" alt="Windows 私有悬浮窗中交替显示哔哩哔哩和 Twitch 的聊天与三个本机表情">

*实际 Windows 窗口绘制结果。消息、昵称和导入图片均为演示数据。*

- 仅使用控制台已加载的本机缓存，不访问聊天中出现的网址。支持 PNG、JPEG、GIF 和 WebP，动图显示第一帧。AcFun、斗鱼和 SHOWROOM 的礼物图旁会保留原名和数量。
- 图片未加载、无法解码或已过期时显示原文。清除表情包或更换直播方案时，旧图片从窗口移除。已允许采集的窗口始终显示文字，文字内容仍可能进入录屏。
- 每条消息最多显示 32 张图片。所有私有窗口共用一份缓存，每版表情包最多为实际用到的 512 张图生成缩略图，解码后的缩略图合计最多 8 MiB。

## 窗口层级和全屏游戏

推荐先使用窗口化或无边框全屏。点击穿透时，直播台会定期检查有无普通置顶窗口新近遮住弹幕。如果有，就用 `SetWindowPos` 将自己的窗口恢复到普通置顶层前方，不激活窗口，不改动其他程序。编辑状态下暂停自动恢复。按 **Ctrl+Alt+F9** 可随时手动恢复所有已打开的悬浮窗。快捷键已被占用时，可重新应用悬浮窗设置。最后一个悬浮窗关闭后，程序会释放两组快捷键。

- 自动检查只涉及本桌面的窗口层级、样式、可见状态和矩形。它忽略同一进程的其他弹幕窗、隐藏窗口、工具窗、点击穿透窗和不激活的提示窗，不读取其他程序的标题、内容或按键。
- 约每 300 毫秒检查一次。每次尝试恢复后立即核对遮挡是否消失。同一游戏窗口再次置顶时可以再次恢复，每个悬浮窗自动调整的间隔至少为一秒。如果系统始终让同一个窗口排在前面，程序不会反复请求置顶。手动恢复不受这一秒的限制。
- `HWND_TOPMOST` 保证普通非置顶窗位于后面。其他置顶窗仍可重新排到前面。独占全屏可能绕过桌面合成，单靠窗口顺序无法保证可见。遇到这种情况，请切成无边框全屏，或在悬浮窗设置中选择第二台显示器。[Win32 窗口层级](https://learn.microsoft.com/en-us/windows/win32/winmsg/window-features) · [DXGI 显示模型](https://learn.microsoft.com/en-us/windows/win32/direct3ddxgi/for-best-performance--use-dxgi-flip-model)
- 应用以普通用户身份运行。微软将 `uiAccess="true"` 限定在符合条件的辅助技术场景，并要求可信签名及受保护的安装位置。直播弹幕没有该辅助技术用途，便携版和 MSIX 均不声明该权限，不调用未公开的 `CreateWindowInBand` 或使用 `ZBID_UIACCESS`。自签测试包用于[安装包验证](windows-package.md)，不提供跨窗口带能力。程序不修改 UAC、安全桌面或系统信任策略。[Microsoft 辅助技术安全模型](https://learn.microsoft.com/en-us/windows/win32/winauto/uiauto-securityoverview)

实机回归会在独立桌面创建普通窗口和与弹幕重叠的置顶窗口，验证两种恢复操作均保留原活动窗口、点击穿透和排除采集标记。托管虚拟机还会让合成 D3D11 游戏主动请求置顶，并分别使用传统和 Flip Discard 交换链检查无边框与独占全屏。测试需同时满足前台、全屏范围、交换链状态和 OBS 画面正对照，才会判定弹幕是否可见。

## 录制与隐私

默认在显示内容前向系统请求排除采集并读回确认。需要 Windows 10 2004（内部版本 19041）或更高版本的合成桌面；无法确认时会关闭该窗口。系统 API 能约束支持它的采集路径，其效果与具体录屏软件和采集方式有关。开播前请在 OBS 对实际使用的显示器、窗口和游戏采集源分别录制一小段并回看。[Microsoft 显示关联 API](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setwindowdisplayaffinity)

Windows 11 Build 26300 与 OBS Studio 33.0.3 的独立桌面测试中，仅设置显示关联的普通 GDI 窗口在 OBS BitBlt 窗口采集里仍有内容。私有模式因此将文字绘制到独立的逐像素透明合成表面。实测 OBS 对照图中，允许采集时读到 10,240 个蓝色像素，切为私有表面后新显示的绿色像素为 0，恢复允许采集后读到 10,240 个绿色像素。采集器可能保留最后一个允许采集的画面。相同环境下，Windows Graphics Capture 无法在非输入桌面捕获对照窗口；该路径、显示器和游戏采集仍需在实际开播环境验证。

**2026-12-12 复测**。同一测试窗口从逐像素表面切回基本绘制时，首轮和后续三轮中的一轮无法恢复绿色正对照，均未计为通过。按正式渲染器行为，在恢复基本绘制时销毁旧窗口并以相同标题重建，OBS 保持原采集源。连续五轮 BitBlt 均捕获 10,240 个公开蓝色像素，私有阶段三帧的新增绿色均为 0，重新允许采集后均恢复 10,240 个绿色像素。仅设置排除标志的中间步骤，有两轮仍能采到全部蓝色像素。此结果只覆盖上述测试环境。

GitHub Actions 在专用 Windows 虚拟机上使用官方 OBS 33.0.3 的固定 SHA-256 包补测图形采集。WGC 窗口采集在新建活动桌面和虚拟机默认桌面分别尝试；默认桌面上唯一的采集源按随机标题精确匹配测试进程自建的窗口，每次读取前核对句柄及进程 ID。DXGI 与 WGC 显示器采集各自在全新活动桌面运行，每个桌面仅使用合成背景和色块。每种方式独立核对蓝色正对照、私有模式下零个新绿色像素、恢复允许采集后的绿色正对照及 OBS 日志实际选用的后端。显示器采集还需识别窗外的灰色背景。任务摘要逐项给出 VERIFIED、SKIPPED、FAILED 或 NOT RUN。系统或图形驱动缺少正对照时，该项保持待验收。游戏采集仍需对应的图形应用、显示模式与授权的专用系统。[OBS 33.0.3](https://github.com/obsproject/obs-studio/releases/tag/33.0.3) · [Microsoft 窗口采集](https://learn.microsoft.com/en-us/windows/win32/api/windows.graphics.capture.interop/nf-windows-graphics-capture-interop-igraphicscaptureiteminterop-createforwindow)

选择允许采集后，录屏或直播可能包含该窗口中的用户名、消息和其他平台活动。请在确认直播内容和平台联播要求后使用。

下表是 OBS 33.0.3 在两台独立托管虚拟机上的实测结果。数值依次为允许采集的蓝色、私有模式下新显示的绿色和恢复允许采集后的绿色像素数。新活动桌面的 WGC 窗口采集在两台机器上都返回了 `0x80070057`，该项保留为跳过。[Windows Server x64 记录](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47706886059/job/146263350967) · [Windows 11 ARM64 记录](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47706886059/job/146264478445)

| OBS 采集方式与测试桌面 | Windows Server x64 | Windows 11 ARM64 |
| --- | --- | --- |
| 显示器采集，DXGI，新活动桌面 | 10,240 / 0 / 10,240 | 10,240 / 0 / 10,240 |
| 显示器采集，WGC，新活动桌面 | 10,240 / 0 / 10,240 | 10,240 / 0 / 10,240 |
| 窗口采集，WGC，虚拟机默认桌面的指定窗口 | 7,200 / 0 / 9,196 | 7,200 / 0 / 10,240 |
| 窗口采集，WGC，新活动桌面的指定窗口 | 跳过，未读到蓝色正对照 | 跳过，未读到蓝色正对照 |

游戏采集验收在专用虚拟机的独立活动桌面启动蓝色 Direct3D 11 程序和项目原生悬浮窗，各自具有可核对的进程 ID。OBS 的游戏采集源限定为随机命名的测试窗口，同时用 DXGI 显示器源覆盖同一画面。程序必须先呈现可读的游戏蓝色，显示器源必须读到蓝色与悬浮窗的公开红色。随后检查游戏和显示器的三帧图像均没有新的私有绿色，并在允许采集后由显示器源读回绿色。这项试验覆盖窗口化合成场景；真实游戏、独占全屏和具体显卡驱动仍需分别验证。

Windows Server x64 的游戏输入持续读到 14,400 个蓝色像素。独立的 DXGI 显示器输入先读到游戏蓝色 10,030 与公开悬浮窗红色 4,370，切入私有状态后两路连续三帧的新增绿色均为 0。恢复允许采集后，显示器读到绿色 4,001，游戏输入仍为蓝色。Windows 11 ARM64 的同轮原生 OBS 游戏输入缺少蓝色正对照，游戏采集记为跳过。OBS 的 Windows on Arm 说明也将游戏采集列为尚未支持。[x64 游戏采集实测](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47709002162/job/146270035446) · [ARM64 实测](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47709002162/job/146271040881) · [OBS Windows on Arm 说明](https://obsproject.com/kb/windows-on-arm)

### 全屏显示回归

在 [x64 虚拟机](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/48899286849/job/150385833593) 和 [ARM64 虚拟机](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/48899286849/job/150388476168) 上，启用恢复后分别使用传统交换链和 Flip Discard。每种交换链测试普通无边框、游戏主动置顶的无边框和 DXGI 报告独占三种状态。每组切换后等待稳定，游戏必须在前台且完整覆盖显示器，允许采集的原生悬浮窗均连续三帧可见。独占组末帧均有绿色悬浮窗像素 4,001 个和蓝色游戏像素 192,238 个。这里用 OBS 显示器画面验证主播可见性。私有模式的排除采集由上面的另一组实验验证。

另一次[动态显示测试（x64）](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/48900957649/job/150391561948)及 [ARM64 动态测试](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/48900957649/job/150394310264)在每组全屏状态下让游戏从蓝色变成琥珀色，同时向已有的弹幕缓冲插入一条紫色标记消息，再恢复游戏颜色并清除标记。没有手动恢复置顶。两阶段均保持三帧稳定，标记像素从 270 降到 0。游戏仍在前台，显示范围和交换链状态保持不变。

2026 年 12 月 14 日在 [Windows x64](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/49283725491/job/151632850011) 和 [Windows 11 ARM64](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/49283725491/job/151641005788) 复测。同一个无边框游戏窗口进入置顶模式后，在新增弹幕和清除弹幕时各再次请求一次置顶，全程不移动、不调整大小、不请求焦点。两种交换链下均恢复显示，每个阶段连续三帧可见，标记像素从 270 降到 0。

这是虚拟显示器的合成游戏结果。实机显卡、驱动、其他游戏和更高窗口带仍可能影响结果。遇到遮挡时先按 **Ctrl+Alt+F9** 或改用无边框全屏。

**旧版本对照**。以下记录来自增加显示状态恢复功能之前的版本。测试先打开允许采集的绿色原生悬浮窗，再由同一 Direct3D 程序申请前台并切换显示模式。测试读取前台窗口、物理屏幕边界及 DXGI 交换链独占标志。切换后，测试仅采样，不再移动或提升悬浮窗。Windows Server x64 和 Windows 11 ARM64 在各自独立的 DXGI 显示器采集输入中得到了相同结果。[x64 全屏实测](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47709747880/job/146272404611) · [ARM64 全屏实测](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47709747880/job/146273611450) · [Microsoft DXGI 全屏状态](https://learn.microsoft.com/en-us/windows/win32/api/dxgi/nf-dxgi-idxgiswapchain-setfullscreenstate)

| 合成游戏的实际状态 | 显示器采集的三帧结果 | 主播悬浮窗 |
| --- | --- | --- |
| 游戏获得焦点，覆盖屏幕，DXGI 确认处于无边框窗口模式 | 3/3 帧可见绿色悬浮窗，末帧为蓝色 192,238、绿色 4,001 | 普通置顶可见 |
| 游戏获得焦点，覆盖屏幕，DXGI 确认处于独占状态 | 3/3 帧全蓝，末帧为蓝色 196,608、绿色 0 | 两台虚拟机的独占画面均未出现悬浮窗；该项可见性记为未通过 |

ARM64 的全屏层级结果来自独立显示器采集；该平台 OBS 原生游戏输入仍缺蓝色正对照。

本地的另一个 Windows 回归测试只操作测试进程创建的隐藏窗口。测试先取消置顶，再向该窗口发送显示模式和合成状态变化通知，检查置顶、点击穿透、不激活和排除采集状态，同时确认隐藏窗口未被显示。这项测试不切换系统显示模式，无法证明弹幕在独占全屏下可见。

## 实现选型

| 候选 | 评估 |
| --- | --- |
| Transparent Twitch Chat Overlay | GPL-3.0，提供窗口化游戏场景的透明 WPF 主播窗口。参考交互方式；集成整个应用需要额外的 .NET/WPF 应用栈。[项目与许可证](https://github.com/baffler/Transparent-Twitch-Chat-Overlay) |
| StreamChatOverlay | MIT，使用 .NET 9/WPF 及自己的 Twitch/Kick 聊天连接。项目已有 Go 接收适配器。这里直接复用进程内聊天缓冲，避免重复平台登录与连接。[项目与许可证](https://github.com/uruskan/StreamChatOverlay) |
| WebView2 合成窗口 | 可复用网页渲染，但需要管理本机 WebView2 Runtime 或随产品分发运行时。当前原生文字窗口使用系统 User32/GDI，继续支持 Go 单文件分发。[WebView2 分发说明](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution) |
| UIAccess | Windows 将其用于辅助技术并施加签名、可信安装位置与部署策略要求。当前便携构建采用普通用户权限。若未来分发签名辅助功能版本，需要独立产品需求、受信任签名与受保护安装位置，并在真实 Windows 环境复核。[Microsoft 辅助技术安全模型](https://learn.microsoft.com/en-us/windows/win32/winauto/uiauto-securityoverview) |

原生绘制通过 GDI 生成预乘透明度位图，再由 Windows 合成到单个窗口。窗口显示之前会读回排除采集标志。测试覆盖 PrintWindow 排除对照、透明像素、文字像素、双轨飞屏、分组布局恢复与点击穿透。不同 OBS 采集后端、独占全屏及不同 DPI 的物理多屏仍需现场验收。[Windows 分层窗口合成 API](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-updatelayeredwindow)

```powershell
go test -race -count=1 -run 'TestIsolatedTopmostRecovery|TestOrderRateLimit|TestHiddenDisplayChangeRestoresTopmost|TestDisplayChangeWorkArea|TestIndependentSourceHistories|TestHiddenYouTubeGrantRevocation' ./internal/overlay
go test -v -count=1 -run TestIsolatedCapturePixels ./internal/overlay
$env:MULTISTREAM_TEST_OBS = 'C:\Program Files\obs-studio\bin\64bit\obs64.exe'
go test -tags obscheck -v -count=1 -run TestStudioWindowCapture -timeout 3m ./scripts/obscheck
```
