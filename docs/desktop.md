## Windows 托盘与单实例

双击启动后，直播台打开浏览器，同时在 Windows 通知区域添加托盘图标。图标可能位于任务栏的折叠菜单。单击图标可重新打开控制台；右键菜单可启停转推、批量连接或断开聊天、显示或隐藏悬浮窗、切换悬浮窗穿透状态，以及退出程序。[Windows 通知区域](https://learn.microsoft.com/en-us/windows/win32/shell/notification-area)

- 使用 `multistream.exe -minimized` 可直接在托盘启动。程序只隐藏自己独占的控制台窗口，保留外部终端。托盘不可用时仍显示正常的控制台入口。
- `multistream.exe -no-tray` 仅使用浏览器和终端。自动测试或无人值守启动可选 `-no-browser`，一次性登录链接将输出到原终端。
- 再次启动相同配置目录下的程序会通知已运行的实例重新打开控制台。Windows 使用会话内、当前用户专属的命名事件；Linux / macOS 使用用户专有目录中的 Unix 数据报套接字。通知仅唤起本机入口，登录链接由原进程生成。若端口被其他程序占用，会显示端口错误。
- 从托盘隐藏的窗口会按原组合再次打开。首次使用托盘显示命令时，按平台分别创建开启采集排除的窗口。原生窗口操作与隐私验证见[悬浮窗指南](overlay.md)。

## Windows 登录时启动

在可执行文件的最终存放位置运行 `multistream.exe -autostart=on`，将当前路径与 `-minimized` 写入当前用户的 Windows 登录启动项。使用 `-autostart=status` 查看，`-autostart=off` 关闭。移动程序后需要从新位置再次启用。管理命令执行完毕后退出。启动项面向本机当前用户，默认关闭。[Windows 登录启动注册表项](https://learn.microsoft.com/en-us/windows/win32/setupapi/run-and-runonce-registry-keys)

登录启动只打开直播台进程。转推是否自动待命取决于控制台独立的自动化选项。OBS 启动时的联动还可以通过 OBS WebSocket 或用户自己配置的程序启动方式完成。

## Linux 和 macOS

Linux 图形会话通过 `xdg-open` 启动默认浏览器；macOS 使用 `open`。URL 以单一参数交给系统。没有 Linux 图形会话、找不到浏览器启动器或启动器立即报错时，终端会显示一次性链接。使用 `-no-browser` 可直接进入终端模式。设置文件存放在操作系统的用户配置目录，永久密钥分别存入 Secret Service 或系统钥匙串。Linux 需要用户会话运行 D-Bus、提供 Secret Service 的凭据服务并解锁登录密钥环。[Secret Service 规范](https://specifications.freedesktop.org/secret-service/latest/) · [Apple 钥匙串](https://developer.apple.com/documentation/security/keychains)

## 复现桌面与网络验收

在独立测试用户下执行以下命令。桌面测试在临时目录记录系统启动器收到的参数，验证实际进程的配对与二次启动。凭据测试将随机测试密钥写入临时系统凭据库，验证重开、轮换和删除。macOS 运行期间会将测试账号的默认钥匙串与搜索列表切换到临时钥匙串，结束时恢复。Linux 测试利用独立的 D-Bus 会话、HOME 和运行时目录启动 GNOME Keyring。[Apple 钥匙串命令](https://github.com/apple-oss-distributions/Security/blob/main/SecurityTool/macOS/security.1)

```sh
go build -o /tmp/multistream ./cmd/multistream
python3 scripts/desktop_launch.py /tmp/multistream
python3 scripts/desktop_vault.py
```

在 Ubuntu 测试机安装 `dbus-daemon gnome-keyring iproute2 util-linux`。以普通测试用户执行下列命令，脚本使用 sudo 创建仅用于本次测试的两个网络命名空间和一对虚拟网卡。直播台以原用户身份运行，借助会话密钥开始监听 RTMP。同一命名空间内连接 HTTP 和 RTMP，另一端通过独立对照端口证明路由畅通，再逐一确认两个应用端口拒绝访问。

```sh
sudo python3 scripts/loopback_isolation.py --binary /tmp/multistream
```

Ubuntu 24.04 x86-64 虚拟机的实测覆盖系统启动器、二次唤起、GNOME Keyring 46.1 的凭据轮换与回读，以及两次独立的网络命名空间测试。两次均能连接对照端口，HTTP 与 RTMP 均明确返回连接被拒绝。

同一 Ubuntu 来宾另经 QEMU 用户态 NAT 访问 Windows 11 宿主的真实 WLAN IPv4。来宾在指定接口取得临时对照端口的预期响应。应用的随机 HTTP 和 RTMP 端口在宿主回环可达，经来宾或宿主访问 WLAN 地址均超时。该结果属于 NAT 路径，超时可能受防火墙影响。测试后临时监听与程序均已退出。

在已配置本机端口转发 SSH 的专用 Ubuntu 虚拟机上，可将 `--windows-vm` 指向 Windows 程序，指定 Windows 的实际 IPv4 接口及测试虚拟机的 SSH 端口、专用私钥路径、已核对的 known_hosts 文件。该入口仅在随机对照端口暂时返回固定测试文本，业务监听始终在回环。

```powershell
python scripts/loopback_isolation.py --windows-vm .\dist\multistream.exe --interface $hostIPv4 --ssh-port $vmSshPort --ssh-key $testKeyPath --known-hosts $testHostsPath
```
