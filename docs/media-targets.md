# 自定义目标与推流健康

直播台可在三个内置平台之外添加最多八个自定义公网 RTMP / RTMPS 目标。每个目标独立启停、重连和排队。只有目标名称、启用状态和随机标识进入普通设置；服务器地址和串流密钥使用与内置平台相同的凭据存储方式。删除目标会停止该路连接并清理对应凭据。

在「推流目标」处选择「添加自定义目标」。既可分别填写服务器与密钥，也可直接粘贴完整推流 URL。完整 URL 的最后一个路径段及其签名查询串用作新的串流密钥。若某服务的服务器地址自带多级应用路径，请将服务器地址与密钥分别填写。Twitch 内置目标接受含 `/{stream_key}` 占位符的节点模板，仍需填入本人密钥。

**有多个控制台窗口时**，保存、启用、停用、删除和检查接入点都会核对当前方案和设置版本。另一窗口更换同一目标的地址或密钥后，旧表单会提示重新打开。更换凭据会清空这一路的历史曲线，过期的测速结果也会被丢弃。只改名称时保留曲线。

展开「推流健康与接入点检查」可查看各路约两分钟的码率采样、队列字节数、因积压而重置的次数、最近重试时间及本机读取媒体包至写出完成的延迟 P95 直方图区间上界。开启异常提醒后，重试、需要操作或队列重置可触发页面提示、声音和已获得用户授权的系统通知。每个目标的提醒间隔至少 30 秒。监控历史随页面关闭清除。

「检查接入点」只连接已保存目标的公网地址，验证 TLS（若选用 RTMPS）并完成 RTMP 握手，无需正在直播。该操作不发送推流路径、签名、密钥或媒体数据。握手结果只能说明节点的协议连通性，正式开播仍需在平台确认密钥和直播状态。已配置的主机名会在实际连接时解析并检查地址，禁止本机、内网和自转推。

## Enhanced RTMP、SRT 与 WHIP 技术评估

| 方向 | 当前实现与适配条件 |
| --- | --- |
| Enhanced RTMP HEVC / AV1 | 已固定的 gortmplib v1.0.7 提供 HEVC、AV1 读写接口。当前应用的关键帧判定、AVCC 编码配置、首帧对齐与重建管线专用于 H.264。检测到 HEVC/AV1 会在输入层给出具体编码和 OBS 修复提示。扩展 HEVC 需要保留 VPS/SPS/PPS 与 HVCC，正确处理 IRAP、时间戳重排和编码变化；AV1 需要保留 sequence header OBU、验证随机接入点与解码配置。包级读写能力不能替代每个目的平台实际的 ingest 兼容测试。[Enhanced RTMP 规范](https://github.com/veovera/enhanced-rtmp) · [固定版本的协议读写器](https://github.com/bluenviron/gortmplib/tree/v1.0.7) · [YouTube 编码设置](https://support.google.com/youtube/answer/2853702) |
| SRT | 需要单独的 UDP 连接、重传与时延窗口、stream ID 和可选口令生命周期；常见直播链路还需 MPEG-TS 封装、PCR/PTS/DTS 映射，以及 H.264 Annex B / AAC 封装转换。Haivision 参考库使用原生代码。单文件、CGO 关闭的发布矩阵需要先验证可用 Go 传输实现及依赖许可证。[Haivision SRT](https://github.com/Haivision/srt) |
| WHIP | 需要 HTTP POST SDP offer、解析 answer 与 Location、ICE、DTLS-SRTP、RTP 分包、RTCP 与 DELETE 会话清理。音视频必须与对端协商；输入 AAC-LC 与接收端可能只接受的 Opus 之间需要评估独立音频轨或转码策略。可在隔离原型中用 Go WebRTC 实现测试，随后再决定音频能力和分发成本。[IETF RFC 9725](https://www.rfc-editor.org/rfc/rfc9725.html) · [Pion WebRTC](https://github.com/pion/webrtc) |

当前可用传输为 RTMP / RTMPS。上述新协议进入发布版前，需要验证真实 OBS、各目的平台音视频同时接收、关键帧重连、有效证书校验与长时间运行预算。
