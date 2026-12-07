# 预览版验收记录

## 本轮 TODO 验收（2026-12-07）

| 项目 | 本轮直接观测 |
| --- | --- |
| Linux 与 macOS 桌面 | Ubuntu 26.04 的独立 XDG/Xvfb 会话通过系统 `xdg-open` 唤起 Chrome，macOS 26 ARM64 通过系统 `open` 唤起默认浏览器。两端的浏览器均执行了本机页面脚本并回传片段，二次启动唤起原实例。生产适配器在临时 GNOME Keyring 与 macOS 钥匙串均完成写入、重开、轮换及删除。[Linux 作业](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47706358392/job/146261782085) · [macOS 作业](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47706358392/job/146261782252) |
| Windows 11 单文件 | 在独立的 Windows 11 Enterprise ARM64 VM（build 26200），用空配置目录、单个 EXE 和仅含 System32 的 PATH，验证控制台鉴权、RTMP 本机监听及正常退出。原生 ARM64 启动 439 毫秒、退出 4 毫秒；x64 仿真启动 354 毫秒、退出 9 毫秒。[客户端作业](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47706358392/job/146262594632) |
| Windows 运行时依赖 | 在新分配的同版 Windows 11 VM 将每个 EXE 复制到仅含自身的目录。控制台就绪和 RTMP 监听两个阶段，ARM64 均加载 21 个系统模块，x64 均加载 23 个，各阶段系统运行时目录以外的模块数均为 0。托管镜像预装了测试工具；Windows 10 零售镜像尚未单独测量。[原生与仿真 DLL 快照](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47707540318/job/146266391652) |
| 真实 OBS | Windows 11 x64、OBS Studio 33.0.3。使用临时便携 Profile、仅有合成媒体源的场景与本机 RTMP 输入。连续两场收到 H.264 / AAC-LC，实收约 546 / 537 kbps。OBS Chromium Dock 经鉴权 SSE 看到了两轮接入及回到待命。已测本机配置写入、绑定所有权及手动停止，应用关闭样本 12 毫秒。[可复现的实机测试](obs.md) |
| 跨虚拟机访问 | Ubuntu 24.04 来宾通过 QEMU 用户态 NAT 访问 Windows 宿主的实际 WLAN IPv4。来宾成功读取同一接口上临时正对照端口的固定响应，访问应用的 HTTP 和 RTMP 端口均超时。Windows 宿主的回环访问两项均成功，访问自己的非回环地址两项均超时。测试结束后收回临时端口。该结果覆盖一台独立 VM 到宿主的路径。 |
| 窗口及显示器采集 | Windows 11 上读回 `WDA_EXCLUDEFROMCAPTURE=0x11`；OBS 33.0.3 的 BitBlt 窗口采集在普通绘制路径仍可采到 10,240 个目标色像素。改为预乘分层绘制后，默认私有模式为 0，恢复允许采集后为 10,240。独立 Windows x64 与 ARM64 VM 的 WGC 指定窗口及 DXGI/WGC 显示器采集也均取得允许、私有、恢复三阶段正反对照。[分后端像素记录](overlay.md) |
| 游戏采集 | 在专用 x64 VM 使用 OBS 的游戏采集源读取自建 Direct3D 11 程序，蓝色游戏像素为 14,400；同时启用的 DXGI 显示器源读到公开状态原生弹幕窗的红色像素 4,370。切换到私有绿色后，连续三帧游戏源与显示器源的绿色均为 0；重新允许采集后，显示器恢复到 4,001 个绿色像素，游戏源仍读取 14,400 个蓝色像素。该测试覆盖指定窗口模式的 D3D11 游戏采集。[OBS 游戏采集实测](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/47709002162/job/146270035446) |
| 游戏全屏时的可见性 | 在 x64 与 ARM64 两台 Windows VM，让游戏在悬浮窗打开后获取前台。无边框全屏三帧都可见悬浮窗，末帧有绿色像素 4,001 个。游戏确认切换至 DXGI 独占全屏后三帧均全蓝，绿色像素为 0。该环境下应选无边框模式查看弹幕。[实测方法及作业](overlay.md) |
| 浏览器 | Windows Chrome、三平台 1,000 个合成事件，100 条/秒，本机接收到两次动画回调的 P50 为 26 毫秒、P95 为 34 毫秒。另验证三种语言/主题切换、私有聊天分组、OBS 二维码图片和 YouTube 原生弹出聊天入口。 |
| 异常重连与启停 | 在同一 RTMP 端口完成 60 次启动、发布与停止。每轮三个本地模拟输出都经历至少两次失败重试，共计 360 次。Go 协程数从 2 回到 2，强制 GC 后的采样堆峰值为 0.54 MiB。64 次进程采样中工作集最多 13.62 MiB，句柄首个样本 136、末个和最高样本均为 148。 |
| 凭据、迁移和导出 | Windows 凭据管理器、按方案隔离的引用、撤权后的清理、旧方案写请求拒绝、带签名 URL 替换旧密钥、仅导出选定平台、CSV 公式转义、脱敏诊断、一次性配对与 CSRF 均有回归测试。 |
| 打包与许可 | 用官方 MakeAppx 打包和解包未签名 MSIX，解出的 EXE 哈希与输入一致。发布方受信任签名与时间戳的验证需发布者证书。[Windows 分发](windows-package.md) |

### 依赖与发布审核

`scripts/notices.py` 枚举 Windows、Linux、macOS 的 amd64 和 arm64 发布依赖，对每个链接模块收集许可证文本，遇到未识别许可会报错。本轮生成的清单含 38 个组件，包括 Go 运行时、YouTube 协议文件、Windows 凭据库、Linux D-Bus 和离线二维码解码器。已识别许可证包括 MIT、ISC、BSD-2-Clause、BSD-3-Clause 和 Apache-2.0。二维码解码器同时附 Apache-2.0 与 MIT 声明。对外分发还需保留 GPLv3 对应源码及第三方通知，并由发行者核对实际账号的 B 站应用批准、Google OAuth 与可用展示范围。Twitch 联播条款已单独核对。[组件版本与来源](../internal/localui/sbom.json) · [许可证全文](../internal/localui/notices.txt) · [平台接入与联播](platforms.md)

### 实播与性能门禁

真实 OBS 的本机接入、三个本地媒体对端及各平台协议样本均有独立证据。三平台原生播放器画面/声音、真实房间收发及平台侧退出计时仍需同一场获准的测试直播。账户就绪、直播可见范围与测试结果请按[实播验收](live-acceptance.md)记录。

### 2026-12-07 四小时三路媒体压测

FFmpeg 循环发布合成的 720p30 H.264 / AAC-LC 样本。三个本地 RTMP 接收器各用一条 TCP 连接。其中一路暂停读取 60 秒，再恢复。CPU 按媒体测试进程使用的 CPU 秒数除以墙钟秒数和四个逻辑核计算，包含三个测试接收器，排除独立的 FFmpeg。媒体延迟取当前输入代各路成功写出的包，从本机读取到写出完成的累计直方图 P95 上界。两次压测在功能开发期间启动，使用 Go 1.27.4 的测试构建；正式单文件构建采用 Go 1.26.11。可下载两台机器的采样 CSV、测试日志、二进制摘要和 Linux 来宾环境记录。[原始验收数据（ZIP，约 199 KiB）](evidence/relay-soak-20261207.zip)

| 环境 | 实际时长 | 平均输入 | 平均 CPU | 进程内存采样峰值 | 单路队列采样峰值 | Go 堆采样峰值 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Windows 11 x64，限制使用 4 个逻辑核，宿主内存 31.7 GiB | 14,400.84 秒 | 6.37 Mbps | 0.723% | 34.19 MiB 工作集 | 1,531,000 B | 18.0 MiB |
| Ubuntu 24.04.5 x64 虚拟机，4 个 vCPU、8 GiB、无交换空间 | 14,401.06 秒 | 6.37 Mbps | 0.614% | 30.68 MiB RSS（启动十秒后） | 1,480,681 B | 19.0 MiB |

| 环境 | 回环模拟目标 | 成功写出字节数 | 重试 | 接收至写出 P95 |
| --- | --- | ---: | ---: | ---: |
| Windows | YouTube | 11,480,967,314 | 0 | ≤ 1 ms |
| Windows | 哔哩哔哩（注入停读） | 11,418,381,778 | 6 | ≤ 1 ms |
| Windows | Twitch | 11,480,967,335 | 0 | ≤ 1 ms |
| Ubuntu | YouTube | 11,483,824,298 | 0 | ≤ 1 ms |
| Ubuntu | 哔哩哔哩（注入停读） | 11,446,723,687 | 5 | ≤ 1 ms |
| Ubuntu | Twitch | 11,483,824,319 | 0 | ≤ 1 ms |

Windows 共 14,201 个进程样本，工作集中位数 24.36 MiB，P95 为 32.89 MiB。句柄全程 167～191，连续约 191.5 分钟保持 183，最后 40.6 分钟保持 191。停止后的协程数为 7，转推前为 5。另一次 60 轮启停的协程数回到初始 2 个。四小时测试与短周期测试分别记录，便于比较长期的阶梯变化与反复启停后保留的资源。

Ubuntu 的独立程序在 0.058 秒后完成控制台鉴权，显式退出及当时脚本的成品校验共 0.087 秒。四小时压测的文件描述符首、末、峰值分别为 18、18、22，协程从转推前的 5 个变为停止后的 7 个。随后在同一虚拟机上完成 32 轮同端口启停，共重试 192 次，协程从 2 个回到 2 个，稳态文件描述符始终为 8。该虚拟机的冷启动、CPU、RSS 和本地媒体 P95 均在 G6 预算内。[低配环境与复现步骤](low-spec.md)

## 基础版历史记录

以下结果属于上一轮单文件构建，保留作回归基线。测试硬件为 Windows 11 家庭版 x64（10.0.26300）、Intel Core i9-14900HX、32 个逻辑处理器、31.7 GiB 内存。Go 1.27.4，FFmpeg 9.0.2，MediaMTX 1.22.1。

### 基础版已测结果

| 项目 | 条件与观测 |
| --- | --- |
| 单文件启动与退出 | 将最终 EXE 单独复制到临时目录，使用空的用户设置目录，子进程 PATH 仅含 Windows System32。鉴权状态接口在启动后 0.089 秒可用，接收 FFmpeg 的 H.264/AAC-LC 推流，停流后进入等待输入，显式退出耗时 0.016 秒。计时为该开发机的一次样本，可能命中系统缓存。文件 18,746,368 字节，约 17.88 MiB。 |
| RTMP 与 RTMPS 互操作 | 三个 MediaMTX 路径同时接收输出，其中一路 RTMPS、两路 RTMP。三个独立 FFmpeg 客户端分别拉流并解码视频、音频成功。 |
| 失效隔离 | 三路本地输出运行 150 秒，720p30 输入平均 6.40 Mbps。第 10 秒起暂停一路读取 60 秒。该路重试 6 次后恢复，另外两路分别发送 118,940,867 和 118,940,888 字节，均零重试。每秒采样时单路队列最高 1,535,859 字节；含三个测试接收端在内的 Go 堆采样峰值 18.7 MiB。 |
| 聊天界面 | Windows Chrome 158 无头浏览器通过真实已鉴权 SSE 接收三平台合成事件，以每秒 100 条发送 1,000 条。缓冲区接收到浏览器第二次动画回调的时间 P50 为 27 毫秒、P95 为 34 毫秒、最大 35 毫秒。测量包含浏览器获得绘制机会的时间，未测量实际屏幕像素刷新。 |
| 持久化 | 验证 Windows 凭据管理器实际写入、重新打开设置后读取、清除旧记录。覆盖凭据库写入失败、会话凭据随进程失效、配置损坏保留和显式恢复。 |
| 工具检查 | `go mod verify`、`go vet ./...`、`go test ./...` 与 Windows 开发环境的 `go test -race ./...` 通过。govulncheck v1.10.0 在源码可达路径与 Windows 成品二进制中均未报告已知漏洞。 |

### 基础版各项验收依据

从 Git 暂存树导出一份独立源码，在新目录按发布选项重新构建，与本次验收构建的 `dist/multistream.exe` 逐字节一致（SHA-256：`dbec19adf1e7e9297a653be0d324861c2f587bc7607c2843c70b3c262fdc90af`；预编译二进制与 `SHA256SUMS` 现由 GitHub Releases 自动构建发布，不再提交至 Git）。

| 需求编号 | 已验证行为 | 待补证据 |
| --- | --- | --- |
| AT-01、02 | 单文件部件齐全，回环服务、错误密钥、单次登录、Host/Origin、CSRF 和 Cookie 校验通过 | 独立的纯净 Windows 10/11 虚拟机、异机访问检查 |
| AT-03、06、07、08、09 | 拒绝第二发布者和不支持的编码；运行中启停目标；重连从关键帧开始；保留 B 帧偏移、音频时间差；编码变化与时间戳回绕；断开恢复；可信证书通过，主机名错误与不可信证书被拒绝 | 实际 OBS 和平台播放器的同步、长时播放与重连体验 |
| AT-04、05 | 三路本地独立解码，通过限速和恢复测试 | 三个平台原生直播间同时出画、出声 |
| AT-10 | 本机 gRPC 测试覆盖频道归属、令牌续页、服务端关闭重开和结束事件 | 主播自己的 YouTube 直播、OAuth 同意和可用 API 配额 |
| AT-11 | Helix、PKCE、令牌轮换、订阅建立、EventSub 迁移与撤销通过本机对端测试 | 注册的 Twitch Public 应用和主播自己的频道 |
| AT-12 | 模拟签名服务与 TLS WebSocket 验证 64 位应用 ID、鉴权、弹幕、两种心跳与项目结束。仅持续发送弹幕而不回心跳也会触发重连清理 | 允许个人客户端直连的获批项目、主播身份码与真实房间 |
| AT-13、14 | 按房间和平台去重、缓存上限、慢订阅者重连、压缩与嵌套帧边界；浏览器已验证设置、会话重载、转推启停、分栏筛选、滚动暂停及 390px 窄屏布局 | 真实账号下跨平台同时在线的人工操作验收 |
| AT-15、17 | 明文凭据不进入设置文件，页面只在生成时显示新本机密钥。测试转推取消、端口释放、平台清理尝试与显式退出 | 实播全部连接同时退出时的平台端确认 |
| AT-16 | 已测 150 秒负载、单路阻塞、队列、Go 堆、吞吐与浏览器延迟 | 四小时浸泡、低配置参考机的 CPU、工作集、句柄趋势及媒体写出延迟 P95 |
| AT-18 | 私有分栏，YouTube 来源可见，B 站直连需主动确认。Windows 链接依赖附版本、许可证文本与 SBOM | 实际应用的 B 站审批、Google 展示与 OAuth 审核、Twitch 联播条件及对外分发许可复核 |

FFmpeg 9.0.2 作为编码发布端与解码拉流端均通过。在另一个实验中，直接使用它的 RTMP 监听服务器模式与 gortmplib 1.0.7 建立输出连接时出现 `invalid command payload`。独立服务器互操作测试采用 MediaMTX。真实平台直播和聊天验收仍需使用已授权的主播账号。[平台接入指南](platforms.md)

## 复现

普通测试使用本机模拟对端。安装 FFmpeg 并加入 PATH 后，媒体测试还会解码仓库中的合成 H.264/AAC 样本。竞态检测需要 Windows 的 C 工具链，成品为纯 Go 构建。

```powershell
go test -count=1 ./...
go vet ./...
go test -race -count=1 ./...
.\scripts\build.ps1
python scripts/smoke.py dist/multistream.exe
```

以下命令使用开发机上的 Chrome 和 MediaMTX 进行本地测试。单文件冒烟使用空的用户配置目录和系统分配的回环端口，可以与已运行的控制台并行。

```powershell
$env:MULTISTREAM_TEST_CHROME = 'C:\Program Files\Google\Chrome\Application\chrome.exe'
go test -v -count=1 ./scripts/browserload
$env:MULTISTREAM_MEDIAMTX = 'C:\tools\mediamtx.exe'
go test -v -count=1 -run '^TestMediaMTX$' ./internal/media
$env:MULTISTREAM_SOAK = '2m30s'
go test -v -count=1 -run '^TestSoak$' -timeout 5m ./internal/media
```

Windows 四小时验收可运行 `.\scripts\soak-windows.ps1 -Duration 4h`，重连启停测试可运行 `.\scripts\soak-windows.ps1 -ChurnCycles 60`。两个命令会分别生成临时采样目录，包含逐秒 CPU、工作集、句柄、线程数和 Go 测试日志。
