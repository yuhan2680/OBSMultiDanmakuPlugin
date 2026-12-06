# 预览版验收记录

2026-12-07 在 Windows 11 家庭版 x64（10.0.26300）、Intel Core i9-14900HX、32 个逻辑处理器、31.7 GiB 内存上执行。Go 1.27.4，FFmpeg 9.0.2，MediaMTX 1.22.1。网络测试使用回环接口，不向真实平台发布。

## 已测结果

| 项目 | 条件与观测 |
| --- | --- |
| 单文件启动与退出 | 将最终 EXE 单独复制到临时目录，使用空的用户设置目录，子进程 PATH 仅含 Windows System32。鉴权状态接口在启动后 0.089 秒可用，接收 FFmpeg 的 H.264/AAC-LC 推流，停流后进入等待输入，显式退出耗时 0.016 秒。计时为该开发机的一次样本，可能命中系统缓存。文件 18,746,368 字节，约 17.88 MiB。 |
| RTMP 与 RTMPS 互操作 | 三个 MediaMTX 路径同时接收输出，其中一路 RTMPS、两路 RTMP。三个独立 FFmpeg 客户端分别拉流并解码视频、音频成功。 |
| 失效隔离 | 三路本地输出运行 150 秒，720p30 输入平均 6.40 Mbps。第 10 秒起暂停一路读取 60 秒。该路重试 6 次后恢复，另外两路分别发送 118,940,867 和 118,940,888 字节，均零重试。每秒采样时单路队列最高 1,535,859 字节；含三个测试接收端在内的 Go 堆采样峰值 18.7 MiB。 |
| 聊天界面 | Windows Chrome 158 无头浏览器通过真实已鉴权 SSE 接收三平台合成事件，以每秒 100 条发送 1,000 条。缓冲区接收到浏览器第二次动画回调的时间 P50 为 27 毫秒、P95 为 34 毫秒、最大 35 毫秒。测量包含浏览器获得绘制机会的时间，未测量实际屏幕像素刷新。 |
| 持久化 | 验证 Windows 凭据管理器实际写入、重新打开设置后读取、清除旧记录。覆盖凭据库写入失败、会话凭据随进程失效、配置损坏保留和显式恢复。 |
| 工具检查 | `go mod verify`、`go vet ./...`、`go test ./...` 与 Windows 开发环境的 `go test -race ./...` 通过。govulncheck v1.10.0 在源码可达路径与 Windows 成品二进制中均未报告已知漏洞。 |

## 各项验收依据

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

以下命令使用开发机上的 Chrome 和 MediaMTX 做额外的本地测试。测试进程为模拟对端使用临时目录和回环端口；执行单文件冒烟测试前请退出已运行的直播台，以释放固定的控制台端口。

```powershell
$env:MULTISTREAM_TEST_CHROME = 'C:\Program Files\Google\Chrome\Application\chrome.exe'
go test -v -count=1 ./scripts/browserload
$env:MULTISTREAM_MEDIAMTX = 'C:\tools\mediamtx.exe'
go test -v -count=1 -run '^TestMediaMTX$' ./internal/media
$env:MULTISTREAM_SOAK = '2m30s'
go test -v -count=1 -run '^TestSoak$' -timeout 5m ./internal/media
```

进行四小时验收时，将 `MULTISTREAM_SOAK` 设为 `4h`，将 Go 测试的 `-timeout` 设为 `4h2m`，并用性能监视器记录工作集、句柄数和 CPU 趋势。
