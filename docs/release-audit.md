# 发布前检查记录

记录日期为 2026 年 12 月 12 日。这里区分可重复的软件检查和必须由发布者提供的账号审批。不要把开发密钥、直播身份码、OAuth 令牌、签名私钥、未打码的审批截图提交到仓库。

## 发行文件包含什么

| 项目 | 已核对的范围 |
| --- | --- |
| Windows、macOS 和 Linux | 各构建 amd64 和 arm64。使用 [固定版本](../scripts/release-versions.json)的 Go 编译，关闭 CGO。按目标分别列出参与构建的软件包和导入关系。 |
| Go 模块 | 16 个直接依赖、33 个间接依赖参与至少一个目标的构建。加上 Go 运行时与 YouTube 的协议文件，[CycloneDX 1.5 清单](../internal/localui/sbom.json)共 51 项。主程序为清单的根节点，可沿依赖关系访问所有项。 |
| 完整模块图 | [逐模块核对表](../scripts/license-review.json)列出 105 份版本、模块校验和、用途及许可证。另有 56 个模块仅出现在模块图中，没有链接到发行程序。可选合作服务未引入主程序清单以外的模块。 |
| 本机扫描 | 在 Go 1.26.12 下用 `govulncheck` 1.10.0 逐目标检查主程序与合作服务。数据库时间为 2026-12-11 21:51 UTC，未报告可达漏洞。扫描结果对应本次依赖版本和数据库快照。 |
| 便携包 | 只装入相同提交的单文件、元数据、说明、可选工具、许可及源码归档。`source.zip` 含 `go.mod`、`go.sum` 与构建脚本，重新构建需取得相应的 Go 工具链和模块。 |

### 下载文件核对

便携包内的使用说明、图片和扩展可直接从解压目录访问。构建说明引用的源文件如只收录在 `source.zip` 中，链接会指向 GitHub 上对应提交的文件。离线时请解压 `source.zip`。打包测试会逐项检查本地文档链接和源码路径。

[日常构建](../.github/workflows/check.yml)和[发布流程](../.github/workflows/release.yml)使用[固定版本和摘要](../scripts/release-versions.json)的 hoshi-build。构建时回读每个程序中的 Git 提交、工作区状态、架构与编译器，核对六个程序的描述文件、`SHA256SUMS`、两份 Windows ZIP 及各自校验文件。验证 ZIP 时对照 Git 归档核对全部内容，含对应源码、启动脚本和许可。可在本机[独立重做](build.md#检查整套下载文件)。

只有 [Release 发布事件](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#release)触发上传。以事件提交构建，读写权限分配给独立的上传任务。上传前重新检查全部文件，核对标签仍指向该提交，按 Release 编号读取[附件列表](https://docs.github.com/en/rest/releases/assets#list-release-assets)。保留其他附件，已上传且大小、摘要一致的文件直接跳过。若有同名冲突、缺少摘要或存在上传残件，先由发布者核实。补齐缺少的文件后，重新核对远端的大小和摘要。流程不删除已有附件。

本机 Windows 对同一提交连续打包两次，18 个文件逐一校验一致。再与 [Ubuntu 上提交 1a28b76 的构建](https://github.com/yuhan2680/OBSMultiDanmakuPlugin/actions/runs/48968878239/job/150614904993)比对，六个程序原已一致。改用 UTC 和 LF 重新打包相同提交后，两个 ZIP 与全部附件清单也一致，`RELEASE.json` 的 SHA-256 为 `723e5416702fc8c104e23817948707824209247c8f036a90a1fb88cbb9682f56`。另用临时副本验证了替换架构、删除许可证并重新计算摘要、残缺摘要与混入额外文件均会拒绝。未向真实 Release 写入附件。

`RELEASE.json` 供复核使用，不能证明签名或平台审批已经完成。普通提交仅生成测试用下载文件。
### 许可证与例外

- 项目采用 [GNU GPL 第 3 版](../LICENSE)。[AcFun 依赖](https://github.com/orzogc/acfundanmu/blob/61914a0a3099/LICENSE)附带同版本的许可证。请在发布时核对用户取得对应源码的途径，保留许可证、版权和修改说明。可参考 [GPL 第 6 节](https://www.gnu.org/licenses/gpl-3.0.html#section6)。
- 其他发行模块含 MIT、ISC、BSD 和 Apache 2.0 等声明。文件级复核覆盖 `gax-go` 的生成代码和版本文件、`go-keyring` 的 macOS 实现、压缩库内部的许可、Go 数学库的 [SunPro](https://spdx.org/licenses/SunPro.html) 声明、amd64 汇编及密码学代码的单独声明。`go-brrr` 的 Arm 对数代码选择其 MIT 许可选项。原文和版权所有人见[随程序提供的通知](../internal/localui/notices.txt)。YouTube 的协议样本和本地修改见[生成说明](../proto/youtube/README.md)。
- `github.com/sunfish-shogi/bufseekio` 的固定版本 `a4185644b365` 在下载的模块归档中没有许可文本。它由 `go-mp4` 的模块文件列出，`go mod why -m github.com/sunfish-shogi/bufseekio` 和六套构建均未选用它。核对表标记为 `NOASSERTION`，没有将该版本的代码装入发行包。如果实际链接到它，检查会失败。其他版本的许可不能替代这份归档的复核。
- Chrome、Edge、OBS、TikFinity、N Air、平台 SDK 和 FFmpeg 均由使用者或测试环境另行提供。浏览器扩展和本机示例没有捆绑这些软件。外部表情、商标、帐号权限和直播内容需另行确认使用权。

## 如何复核

在项目根目录运行以下命令。完整检查使用临时目录下载并校验全部模块，保留仓库原有的 `go.sum`。

```sh
go mod tidy -diff
go mod verify
python3 -B scripts/notices.py --all-modules
python3 -B scripts/notices_test.py
git diff --exit-code -- go.mod go.sum scripts/license-review.json internal/localui/notices.txt internal/localui/sbom.json
```

[日常检查](../.github/workflows/check.yml)和[发行流程](../.github/workflows/release.yml)还会运行[逐目标扫描](../scripts/audit-release.sh)。更新依赖时要先检查模块的实际用途、根目录及子目录中的许可、文件头和额外通知，再更新核对表。校验和验证版本一致性，无法替代许可证兼容性的复核。

## Twitch 联播检查

2026 年 12 月 12 日核对了 [Twitch 服务条款第 11 节](https://legal.twitch.com/en/legal/terms-of-service/#11-simulcasting)和[联播常见问题](https://help.twitch.tv/s/article/simulcasting-guidelines?language=en_US)。主播可私下使用合并聊天工具。联播时需维持 Twitch 观众的观看和互动质量，不得引导他们离开 Twitch 观看同一场直播，也不得在 Twitch 直播画面中合并其他平台的聊天或活动。

同时启用内置 Twitch 和另一个推流目标时，工作台会显示可展开的提醒。自定义目标只参与数量统计，程序不会根据显示名称推断平台。通过自定义地址接入 Twitch 的用户也要自行核对。允许捕获其他来源的悬浮窗时，确认框会提示检查 OBS。界面无法代替对最终画面、音轨和互动行为的人工核验。

按 [Twitch 开发者协议](https://legal.twitch.com/legal/developer-agreement)第 VI 节及 API 使用附表核对数据处理。当前构建按约 23 小时清理 Twitch 聊天与官方表情缓存，本机导入图片由用户管理。聊天文件需要自行确认保存权和期限，程序无法删除用户保存的副本。更换账号、撤销授权和公开分发前也需核对平台实际要求。不得把 Twitch 提供的用户资料转交给未获准的第三方。

## Kick 消息与保存权限

按 [Kick 开发者协议](https://dev.kick.com/terms-of-service)中存储与更新内容的要求，直播台从本机接收时起约 23 小时清理 Kick 消息。房间单独显示，标题可以回到源频道。仅在拥有相应内容权利或获得 Kick 书面许可时保存记录。取得授权不等于允许再分发。收到删除请求或授权范围缩小时，及时清空记录并处理手动保存的文件。官方回调暂不提供单条聊天撤回。接收服务、代理和备份中的数据需由部署者单独管理，详见[回调部署](kick-partner.md)。

## 发布者仍需确认的事项

| 平台或事项 | 待核实证据 |
| --- | --- |
| 哔哩哔哩 | [开放平台](https://open-live.bilibili.com/)的实际应用资质、获批玩法、客户端是否获准持有及使用开发密钥、[项目会话](https://open-live.bilibili.com/document/eba8e2e1-847d-e908-2e5c-7a1ec7d9266f)的开始与结束。合作开播还需专项许可和登记服务端。 |
| Google / YouTube | 核对实际 OAuth 项目的同意屏幕、适用测试账号、权限用途、有效配额、公开隐私政策及[敏感权限验证](https://developers.google.com/identity/protocols/oauth2/production-readiness/sensitive-scope-verification)。[开发者政策](https://developers.google.com/youtube/terms/developer-policies)对展示、聚合、存储和撤权有要求。控制台里的私有合组确认无法授予内容所有者资格。 |
| Twitch | 核对实际频道的协议、应用登记、[开发者协议](https://legal.twitch.com/en/legal/developer-agreement/)和[服务条款第 11 节](https://legal.twitch.com/en/legal/terms-of-service/#11-simulcasting)。[官方常见问题](https://help.twitch.tv/s/article/simulcasting-guidelines?language=en_US)允许主播自用的监控工具。公开节目仍需单独检查来源与互动质量。 |
| 可选功能和签名 | 核对所启用平台的接入范围、数据处置、回调服务归属与协议变更。正式签名和时间戳需使用发布者受信任的证书。[测试证书的验证范围](windows-package.md)仅涵盖临时测试环境。 |

正式公开发布时，由发布者再核对确切提交、构建摘要、源码和以上实际审批范围。可记录结论、日期、审核人和范围，凭据与证明原件留在受控环境。
