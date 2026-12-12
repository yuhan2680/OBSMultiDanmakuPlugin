# Windows 10 和 11 客户端验收

检查只需要同一份 Windows 单文件和随附脚本。使用 Windows 自带的 PowerShell 即可，不需要 OBS、开发工具、网络连接或直播账号。检查前请核对程序和脚本的来源。若系统策略限制脚本运行，请由设备管理员安排合适的测试环境。

## 使用已解压的便携包

在两套尚未安装开发工具的 Windows 10 和 11 客户端分别运行。建议使用同一份 x64 包，勿将 x64 与 ARM64 的结果混合。普通使用无需运行验收脚本。

1. 在干净的虚拟机上打开 `scripts\clean-windows`，运行「测试纯净系统.cmd」。结果保存在主程序旁的 `windows-10.json` 或 `windows-11.json`。如已有同名记录，请先另行保存。
2. 如改用 Sandbox，运行「准备沙盒.cmd」，打开列出的 `.wsb` 文件。等待结果目录出现 `acceptance.json`，将结果按相应系统命名。Windows 11 的 Sandbox 只能提供 Windows 11 的结果。
3. 把两个文件放到同一份主程序旁，运行「比对两份报告.cmd」。核对测试环境和操作系统，保留两份原始结果及校验值。无需分享整个临时目录。

## 从源码运行

在已启用 Windows Sandbox 的 Windows 专业版、企业版或教育版上，可将待测单文件放入独立环境。脚本创建一个随机目录，里面是只读输入、专用空结果目录和沙盒配置。沙盒禁用网络、剪贴板、摄像头、麦克风与打印机重定向；应用只需访客系统自己的回环网络。准备步骤只生成文件。[Microsoft Windows Sandbox 配置](https://learn.microsoft.com/en-us/windows/security/application-security/application-isolation/windows-sandbox/windows-sandbox-configure-using-wsb-file)

```powershell
.\scripts\clean-windows\prepare.ps1 -Executable .\dist\multistream-windows-amd64.exe
```

在待测 Windows 10 或 11 主机上打开返回的 `.wsb`。访客系统使用随系统提供的 Windows PowerShell 启动程序，以临时会话密钥启动 RTMP，同时核对 Windows 记录的两个监听地址。应用退出后可打开沙盒配置同目录下的 `result\acceptance.json` 核对可执行文件 SHA-256、系统版本、冷启动和退出耗时。要分别记录 Windows 10 与 11，需要在对应的系统镜像中各跑一次。可在同一系统的普通用户下直接运行验收脚本，检查脚本与程序兼容性。

```powershell
.\scripts\clean-windows\verify.ps1 -Executable .\dist\multistream-windows-amd64.exe -ReportFile "$env:TEMP\multistream-acceptance.json"
```

默认的 `Development` 仅验证功能。确认虚拟机满足纯净安装要求后，可使用以下方式分别取得报告并汇总。

```powershell
.\scripts\clean-windows\run.ps1 -Mode CleanInstall -Executable .\dist\multistream-windows-amd64.exe
# 将两份报告放到程序旁，再执行比对
.\scripts\clean-windows\run.ps1 -Mode Compare -Executable .\dist\multistream-windows-amd64.exe
```

## 如何理解结果

报告记录系统版本、运行架构、开发工具名称、程序 SHA-256 和两个阶段的系统模块。测试进程的控制台和 RTMP 都在监听时，脚本向本机发送退出指令，并确认 10 秒内进程结束且两个监听及时释放。不会导出启动令牌、会话密钥、账号名、主机名或端口号。

比对要求两次运行编号不同、摘要与本机程序匹配、系统是对应代际的客户端、两个监听仅使用 IPv4 回环且退出时都已释放。开发工具探测只检查常见命令，无法证明镜像从未安装过其他软件。环境类型来自启动方式。请同时核对真实系统来源和运行过程，JSON 本身没有数字签名。

GitHub Actions 的 `windows-client` 作业在单独的 `windows-11-arm` 虚拟机执行。上游 Linux 构建作业交付 ARM64 与 x64 单文件，客户端作业记录 Windows 版本并分别启动两个程序，覆盖 ARM64 原生和 x64 仿真。Windows Server runner 的另一项测试使用 FFmpeg 发送仓库内的 H.264/AAC 样本。托管 runner 自带开发工具，离线 Sandbox 可补测仅依赖操作系统组件的环境。Windows 10、物理显示器、游戏和录屏后端应分别记录。

在同一作业的 `windows-client-runtime` 附件中，`windows-runtime-arm64.json` 和 `windows-runtime-amd64.json` 分别记录系统版本、可执行文件 SHA-256、控制台启动和 RTMP 监听时加载的模块。脚本将程序复制到仅含单个 EXE 的目录，以该目录为工作目录，并将进程的 `PATH` 限定为 `System32`。`moduleSnapshots` 列出从 `System32`、`SysWOW64`、`SysArm32` 或 `WinSxS` 加载的系统相对路径。主程序、NTDLL 或 Kernel32 不可枚举时，或者观察到其他位置的模块时，检查失败。

这些记录覆盖被采样的两个阶段，可用来发现外部 DLL 依赖。以后启用某个特性时才加载的模块，需要在该特性的验收中另行观测。托管 Windows 11 镜像与实际 Windows 10 安装须分别留存证据。
