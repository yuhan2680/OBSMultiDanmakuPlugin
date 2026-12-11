# 哔哩哔哩合作应用开播

绝大多数主播可以直接从[直播中心](https://link.bilibili.com/p/center/index)复制本场推流地址和密钥，按[普通设置](quick-connect.md#哔哩哔哩)操作。下文给已获哔哩哔哩专项批准、能部署服务的应用运营者使用。互动玩法的身份码、个人应用或普通 OAuth 授权都不能替代这项许可。

平台对主体、使用场景、分区、服务器和数据流向有要求，并限制通用商业开播工具。请先核实[一键开播准入条件](https://open.bilibili.com/doc/4/2e018d85-a96e-9deb-dcd6-478fb06cb5b2)。本仓库不提供已审批的应用、公共中转站或通用密钥。

## 主播操作

1. 准备好 OBS 场景和声音。停用直播台中手动配置的哔哩哔哩推流目标。打开 **哔哩哔哩 → 设置 → 合作应用开播**。
2. 输入可信运营方给你的 HTTPS 域名和服务器配对密钥，确认许可后点击 **在浏览器授权**。应用密钥只在运营方服务器使用，切勿填入这里。
3. 在哔哩哔哩授权网页确认账号，再回到直播台，用手机客户端扫描本场授权二维码。请勿直播或分享该二维码。
4. 检查昵称、分区和平台设置。点击 **确认开播并取得推流码** 并确认后会在平台上正式开播。再点 **启用本场输出**，启动转推、让 OBS 推流。已在转推时，启用会立即转发画面与声音。
5. 结束时点击 **结束本场并下播**，在直播中心确认已经下播。暂停单路输出、停止转推、关闭网页都不会主动结束平台上的直播。退出程序会限时尝试下播。断网、崩溃或服务器重启时请直接去直播中心处理。

本次开播不改写原先手动填写的凭据。重新启用手动推流、切换方案或清除 B 站密钥前先结束本场。遇到结果未知，先在直播中心核对，避免重复开播。若已在平台结束而合作服务无法确认，可点 **移除本场记录**，该按钮本身不会下播。

## 运营者部署

服务面向单个可信运营者，一次管理一场直播。请勿把配对密钥放进公共客户端、网页或仓库，也不要作为多人共享服务使用。标准桌面程序不会监听公网端口。请在获批的环境中单独构建并部署。

```sh
go build -trimpath -o partner ./cmd/partner
./partner -generate-key
```

最后一条命令输出一枚随机配对密钥，只在私密终端执行。请用部署环境的秘密管理工具注入下列变量，不要复制到仓库内的配置文件或带日志的命令行。

| 环境变量 | 值 |
| --- | --- |
| `PARTNER_ORIGIN` | 实际登记的 HTTPS 根地址，如 `https://live.example.com`，不带路径 |
| `PARTNER_KEY` | 上一步生成的服务配对密钥，泄露后应立即轮换 |
| `BILI_APPROVED` | 取得专项许可并核对实际用途后设为 `true` |
| `BILI_CLIENT_ID`、`BILI_CLIENT_SECRET` | 获批的网页应用凭据，需获批并由用户授予 `USER_INFO` 与 `LIVE_ROOM_DATA` |
| `BILI_BIZ_CODE`、`BILI_AREA_ID` | 对接运营分配的业务码与已批准的二级分区数字 ID |

运行 `./partner -port 17871`。使用相同主机上有可信 TLS 证书的反向代理，将下列路径转给 `127.0.0.1:17871`，保留原始请求体和签名头。禁用缓存及包含查询参数、请求体、Authorization、响应体的访问日志与追踪。仅公开必要的回调路径，控制接口尽量只允许主播设备或受信网络访问。请设置请求速率限制和至少 22 秒的上游超时。

| 路径 | 用途 |
| --- | --- |
| `GET /bili/oauth` | 登记网页授权回调域，系统浏览器在此返回授权码和一次性 state |
| `POST /bili/grant` | 登记每场开播授权回调，校验 v2 签名、时间、业务码、账号及场次 |
| `POST /bili/events` | 登记 Webhooks，响应地址校验并处理签名的解除授权通知 |
| `POST /bili/begin` | 桌面端以配对密钥创建一次性会话 |
| `POST /bili/{status,start,recover,end,forget}` | 仅限持有本场独立会话密钥的桌面端 |

待确认会话最多保留 10 分钟，扫码后还受开播令牌有效期限制。服务仅在内存中保存 OAuth 令牌、账号标识、二维码地址与本场数据，收到解除授权会销毁对应会话。本实现最多持有直播会话 24 小时，超时清除服务数据并不保证平台结束直播。请在此前结束，期间不要重启服务。下播前若授权即将过期，服务会尝试刷新一次。桌面端持续收不到状态时将停用本机输出。平台返回的 `push_url` 按完整推流地址校验并拆分，`live_key` 只用于下播。

## 验证与接口依据

```sh
go test -race ./internal/partner/... ./internal/app ./internal/localui
```

以上测试使用模拟平台和临时 HTTPS 服务，覆盖重复/过期回调、跨场次拒绝、扫码前禁止开播、开播响应丢失、重叠下播、凭据隔离与授权撤销。浏览器交互回归见 [TestBrowserPartnerConsent](../scripts/browserload/bililive_test.go)。真实接入还须用已获批的应用按上面的步骤验证回调、开播、推流与下播。

- [网页 OAuth](https://open.bilibili.com/doc/4/aac73b2e-4ff2-b75c-4c96-35ced865797b)、[令牌交换和刷新](https://open.bilibili.com/doc/4/eaf0e2b5-bde9-b9a0-9be1-019bb455701c)、[公开账号信息](https://open.bilibili.com/doc/4/feb66f99-7d87-c206-00e7-d84164cd701c)、[签名规范](https://open.bilibili.com/doc/4/8673959e-f7bb-56e6-6e68-d225f971b81b)
- [逐场授权](https://open.bilibili.com/doc/4/5827c4a4-aab6-235e-624b-a47248d712e3)、[厂商回调](https://open.bilibili.com/doc/4/68757db2-f8bf-eab2-0b09-4bafe1d65264)、[开始直播](https://open.bilibili.com/doc/4/cafd6cf4-be34-d2c6-4d43-ca309b7ad346)、[结束直播](https://open.bilibili.com/doc/4/e84cd5ba-68fe-effe-1835-c2a2ff22a72a)
- [Webhook 配置](https://open.bilibili.com/doc/4/b369a652-0e26-8ddb-74f0-20c74234fcd6)、[用户解除授权](https://open.bilibili.com/doc/4/a3f37dde-212b-b71b-5388-fbd3bfb41623)
