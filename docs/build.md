# 从源码构建

在安装了 Git 和 Go 的电脑上执行以下命令。需要 Go 1.26 或更高版本，开发工具链由 [go.mod](../go.mod) 指定。首次执行时 Go 会下载依赖和所需的工具链。

```sh
git clone https://github.com/yuhan2680/OBSMultiDanmakuPlugin.git
cd OBSMultiDanmakuPlugin
go mod verify
go test ./...
go run ./scripts/releasebuild windows/amd64
```

最后一行在 `dist` 生成 `multistream-windows-amd64.exe`、描述文件和 `SHA256SUMS`。使用 Apple 芯片的 Mac 可改为 `darwin/arm64`。也可填入 `darwin/amd64`、`linux/amd64`、`linux/arm64` 或 `windows/arm64`。省略目标时构建全部六种版本。构建需要完整的 Git 工作目录来记录来源提交。

只想在自己的系统上试用，可直接运行 `go run ./cmd/multistream`。从源码压缩包解压而来的 Windows 目录也可执行 `.\scripts\build.ps1`，它会生成不含 Git 元数据的 `dist/multistream.exe`。

## 验证与分发

[hoshi-build](https://github.com/Hoshivel/hoshi-build) 读取 [.hoshi-build.yaml](../.hoshi-build.yaml)。安装后执行 `hoshi setup` 和 `hoshi test` 可完成项目布局、格式、静态检查、编译及测试。GitHub Actions 的 [日常检查](../.github/workflows/check.yml) 和 [发布流程](../.github/workflows/release.yml) 都使用这套验证。

发布构建、Windows 脚本与组件清单共用 [release-versions.json](../scripts/release-versions.json) 中的 Go 版本。运行 `go run ./scripts/releasebuild` 会为各目标关闭 CGO，使用只读依赖和裁剪路径，回读实际编译器、架构、提交与工作区状态，检查 Linux 静态链接，并为每个文件生成 SHA-256 与 `.release.json`。描述文件使用 `multistream.release/v1`。直接执行 `hoshi build` 会使用工具自带的编译器版本策略，可能与仓库清单不同。

Windows 便携包由 `python scripts/package_portable.py` 生成。先从无本地改动的提交运行 `go run ./scripts/releasebuild windows/amd64 windows/arm64`。脚本比对版本、Go 编译器、架构、PE 文件头、字节数和 SHA-256，附上该提交的 `source.zip`、说明、可选扩展、运行时声明和 Windows 测试入口。每个 ZIP 旁有同名 `.sha256` 文件。摘要用于检查完整性，正式发行时仍应检查来源和发布者签名。

### 检查整套下载文件

安装 Python 3.10 或更高版本，在干净的 Git 工作区执行下面的命令。最后一行指定的目录必须尚未创建。检查过程不会登录 GitHub 或上传文件。

```sh
go run ./scripts/releasebuild
python -B scripts/package_portable.py
python -B scripts/release_assets_test.py
python -B scripts/release_assets.py --stage dist/verified
python -B scripts/release_assets.py --check-stage dist/verified
```

生成的 `dist/verified/RELEASE.json` 记录提交、编译器、17 个附件的大小与 SHA-256，以及同一提交的源码、许可、依赖和隐私声明摘要。`.release.json` 中的 `source_date` 取自 Git 提交时间。源码归档使用 UTC 和 LF。便携包使用固定的 ZIP 时间戳和文件模式，随附 PowerShell 脚本单独转换成适用于 Windows 的换行及编码。重试时请使用同一构建环境，不同平台的 Git 和压缩工具仍可能产生差异。更多细节见[发布前检查](release-audit.md#下载文件核对)。

按改动范围选择以下检查。

- 修改控制台后运行 `npx --yes --package=typescript@5.9.3 tsc -p internal/localui/assets`，同时提交 TypeScript 和生成的 JavaScript。
- 修改可选扩展后按[扩展测试说明](../extras/browser-chat/README.md)运行 Node 和浏览器样本测试。
- 更新 Go 模块后运行 `go mod tidy`、`go mod verify`，复核[许可与版本](release-audit.md)后执行 `python -B scripts/notices.py --all-modules`，核对[第三方声明](../internal/localui/notices.txt)和 [CycloneDX 组件清单](../internal/localui/sbom.json)。
- 如需更新 YouTube 消息协议，请阅读 [protobuf 生成说明](../proto/youtube/README.md)。更多本机对端、浏览器、FFmpeg 和压力测试命令见[验收记录](acceptance.md)。
