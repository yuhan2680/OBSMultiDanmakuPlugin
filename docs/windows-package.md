# Windows 安装包与代码签名

维护者可以用 x64 或 ARM64 EXE 生成对应架构的 MSIX。该包使用普通桌面应用的权限，从开始菜单启动直播台。构建机需要 Windows 和 Windows SDK 中的 MakeAppx，正式签名还需同版 SignTool。默认直接从 PATH 查找这些工具，也可以用 `-SdkBin` 指定与构建机匹配的 SDK 二进制目录。[Microsoft 桌面应用封装指南](https://learn.microsoft.com/en-us/windows/msix/desktop/desktop-to-uwp-manual-conversion)

## 检查包内容

```powershell
.\scripts\build.ps1
.\scripts\msix\build.ps1 -Version 0.1.0.0 -Unsigned
makeappx unpack /p dist\multistream-0.1.0.0-x64-unsigned.msix /d dist\inspect /no
Get-FileHash dist\inspect\multistream.exe, dist\multistream.exe
```

版本号需包含四段整数，每段介于 0 与 65535。脚本将 EXE、应用图标和清单写入临时目录，通过 MakeAppx 的语义校验后生成包及其 SHA-256 摘要。已在 Windows 使用 SDK 10.0.26100 的 MakeAppx 完成打包、解包并核对 EXE 哈希。未签名包供检查构建内容，可安装发行包需要受设备信任的签名。[MakeAppx 用法](https://learn.microsoft.com/en-us/windows/msix/package/create-app-package-with-makeappx-tool)

打包工具从输入文件的 PE 头识别 x64 和 ARM64，输出文件名和包清单中的架构随之调整。可通过 `-Executable` 指定对应的 Windows 单文件。开发机已对两个架构执行 MakeAppx 打包、解包，检查清单和解包后文件的 SHA-256。

## 临时签名与安装测试

推送到主分支后，Windows 11 ARM 托管虚拟机运行 [MSIX 验收脚本](../scripts/msix/hosted.ps1)。脚本只允许在指定的一次性虚拟机中执行。它会生成三小时有效、密钥不可导出的测试证书，仅将这张非 CA 证书加入访客系统的 `TrustedPeople`。测试 EXE 与包均本地签名，不上传签名包、证书或密钥。

每种架构分别安装两个连续版本。脚本核对安装后的文件摘要，通过 Windows 应用标识启动，检查进程的包族、控制台 HTTP 响应和回环监听，随后卸载并清理证书。[一次性 Windows 11 ARM 系统的实测记录](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/48899286849/job/150388476168)中，ARM64 和 x64 包分别完成了从 0.1.0.0 到 0.1.1.0 的升级、激活和卸载，临时证书也已清理。正式分发仍需下方的发布者证书和受信任时间戳。[Microsoft 测试证书要求](https://learn.microsoft.com/en-us/windows/msix/package/create-certificate-package-signing) · [应用激活接口](https://learn.microsoft.com/en-us/windows/win32/api/shobjidl_core/nf-shobjidl_core-iapplicationactivationmanager-activateapplication)

## 使用发布者证书签名

将发布者代码签名证书及其密钥提供程序配置在签名机的当前用户个人证书存储。传入这张证书的 40 位指纹与 CA 指定的 HTTPS RFC 3161 时间戳地址。指纹用于选择证书，签名摘要和时间戳摘要均使用 SHA-256。下面的环境变量由发布者在签名机设置。

```powershell
.\scripts\msix\build.ps1 -Version 0.1.0.0 -Thumbprint $env:RELEASE_CERT_THUMBPRINT -TimestampUrl $env:RELEASE_TIMESTAMP_URL
signtool verify /pa /all dist\multistream-0.1.0.0-x64.msix
```

脚本先签名并验证包内 EXE，使用证书 Subject 设置清单 Publisher，再签名、验证 MSIX 并输出包哈希。升级时保持包名和发布者身份一致，递增版本号。真实发行证书、时间戳服务和已签包在干净设备的安装、升级、卸载验证仍由发布者提供。SmartScreen 会结合声誉作判断，代码签名本身无法保证消除首次下载提示。[SignTool 官方参数](https://learn.microsoft.com/en-us/windows/win32/seccrypto/signtool)

## UIAccess 范围

此应用的悬浮窗使用普通桌面窗口。Microsoft 将 UIAccess 定位为辅助技术能力，适用于明确的无障碍场景，并要求受信任的 Authenticode 签名、清单声明以及受保护目录安装。直播 HUD 置顶属于 Microsoft 列举的不适用情形。MSIX 的 `runFullTrust` 表示运行桌面程序，悬浮窗行为可按 Windows 游戏模式分别实测。[Microsoft UIAccess 安全说明](https://learn.microsoft.com/en-us/windows/win32/winauto/uiauto-securityoverview)

## Inno Setup 与 WinGet 分发调研

需要传统单文件安装器时，可用 Inno Setup 生成 `setup.exe`。普通用户安装可选择 `PrivilegesRequired=lowest` 并使用用户可写的程序目录。正式发布需分别签名应用和安装器，并实测静默安装、升级与卸载。目前仓库的构建脚本生成上文的 MSIX。[Inno Setup 安装权限](https://jrsoftware.org/ishelp/topic_setup_privilegesrequired.htm)

WinGet 可以分发现有的 MSIX 或 Inno 安装器。取得正式签名安装包和稳定的公开下载地址后，可为每个版本生成清单，填写发布者、版本、架构、安装器类型、下载地址及 SHA-256。在测试机执行 `winget validate --manifest <清单目录>`，核验安装与卸载后，再由发布者决定是否提交社区软件源。[Microsoft 清单编写指南](https://learn.microsoft.com/en-us/windows/package-manager/package/manifest)
