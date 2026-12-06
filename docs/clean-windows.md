# Windows 10 和 11 客户端验收

在已启用 Windows Sandbox 的 Windows 专业版、企业版或教育版上，可将待测单文件放入独立环境。脚本创建一个随机目录，里面是只读输入、专用空结果目录和沙盒配置。沙盒禁用网络、剪贴板、摄像头、麦克风与打印机重定向；应用只需访客系统自己的回环网络。准备步骤只生成文件。[Microsoft Windows Sandbox 配置](https://learn.microsoft.com/en-us/windows/security/application-security/application-isolation/windows-sandbox/windows-sandbox-configure-using-wsb-file)

```powershell
.\scripts\clean-windows\prepare.ps1 -Executable .\dist\multistream.exe
```

在待测 Windows 10 或 11 主机上打开返回的 `.wsb`。访客系统使用随系统提供的 Windows PowerShell 启动程序，以临时会话密钥启动 RTMP，同时核对 Windows 记录的两个监听地址。应用退出后可打开沙盒配置同目录下的 `result\acceptance.json` 核对可执行文件 SHA-256、系统版本、冷启动和退出耗时。要分别记录 Windows 10 与 11，需要在对应的系统镜像中各跑一次。可在同一系统的普通用户下直接运行验收脚本，检查脚本与程序兼容性。

```powershell
.\scripts\clean-windows\verify.ps1 -Executable .\dist\multistream.exe -ReportFile "$env:TEMP\multistream-acceptance.json"
```

GitHub Actions 的 `windows-client` 作业在单独的 `windows-11-arm` 虚拟机执行。上游 Linux 构建作业交付 ARM64 与 x64 单文件，客户端作业记录 Windows 版本并分别启动两个程序，覆盖 ARM64 原生和 x64 仿真。Windows Server runner 的另一项测试使用 FFmpeg 发送仓库内的 H.264/AAC 样本。托管 runner 自带开发工具，离线 Sandbox 可补测仅依赖操作系统组件的环境。Windows 10、物理显示器、游戏和录屏后端应分别记录。
