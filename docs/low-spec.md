# Linux 低配转推验收

准备一台 Ubuntu 24.04 x64 虚拟机，分配 4 个 vCPU 和 8192 MiB 内存，关闭虚拟机内的交换空间。安装 FFmpeg、Python 3 和项目要求的 Go 工具链。也可在其他机器预先构建 Linux x64 的两个二进制文件，并将它们与 `scripts/smoke.py`、`scripts/soak-linux.py` 放进客体。Ubuntu 官方云镜像提供已签名的 SHA-256 列表。[Ubuntu 镜像校验说明](https://ubuntu.com/docs/public-images/public-images-how-to/verify-image-checksum/)

本轮使用 Windows 已有的 Windows Hypervisor Platform、解压到临时目录的 QEMU 11.1，和带独立 qcow2 写入层的 Canonical Ubuntu 24.04.5 minimal 云镜像。QEMU 的硬件参数为 `-accel whpx -smp 4 -m 8192M`。SSH 使用临时密钥，用户态 NAT 只将指定的 `127.0.0.1` 临时端口转发到虚拟机的 22 端口。客体报告 4 个 CPU、8,131,748 KiB 可见内存和 0 KiB 交换空间。独立测量进程另启 `PrivateNetwork=yes`，即使在安装测试依赖时开启了客体网络，测量也只会访问回环端口。[QEMU Windows 构建来源](https://www.qemu.org/download/#windows)

```sh
go test -mod=readonly -trimpath -c -o ./media.test ./internal/media
go build -mod=readonly -trimpath -o ./multistream ./cmd/multistream
(
set -e
for workload in soak churn; do
  sudo systemd-run --wait --pipe --collect --uid="$(id -u)" --gid="$(id -g)" \
    --working-directory="$PWD" --setenv="HOME=$HOME" -p PrivateNetwork=yes \
    python3 scripts/soak-linux.py --mode vm --duration 4h --workload "$workload" \
      --media ./media.test --app ./multistream --out "./results/$workload"
done
)
```

脚本核对内核在线 CPU、可见内存、交换空间和虚拟化类型。测试进程使用独立网络命名空间，FFmpeg 将 H.264 / AAC-LC 合成视频推入本机，三个接收器也都位于回环接口。四小时内会让一路接收器暂停 60 秒、断开再恢复，并检查另两路的连续性。第二项负载进行 32 轮启停，在三路目标都进入重试后释放监听并重新使用原端口。

每个输出目录保留运行环境、测试日志、每秒进程采样和最终汇总。CPU 取测试进程消耗的 CPU 秒数，除以墙钟秒数和四个 vCPU；常驻内存取进程 RSS。两项预算从启动后第 10 秒开始计算，分别为平均 CPU ≤ 10%、采样 RSS 峰值 ≤ 200 MiB。测试进程包括本地接收器，FFmpeg 属于单独进程。CSV 也记录文件描述符数和线程数。队列、重试、接收至写出延迟和退出后 Go 协程数见 `test.log`。独立程序启动到已认证状态接口可用的耗时与显式退出耗时保存在 `startup.json`；每次使用空配置目录，操作系统文件缓存可命中。

## 手动 GitHub 运行

在 Actions 中手动运行 **Low-spec Linux relay soak**，选择 150 秒冒烟或四小时完整测试。公开仓库的 Ubuntu 24.04 托管 runner 提供 4 个 vCPU 和 16 GB 内存。工作流用 cgroup v2 固定四个实际 CPU、`CPUQuota=400%`、`MemoryMax=8G` 和 `MemorySwapMax=0`，脚本在运行时验证限制。结果标记为 `cgroup`，宿主操作系统仍可使用其余内存。该工作流只在手动触发时运行，结果文件作为 Actions artifact 提供。[GitHub runner 规格](https://docs.github.com/en/actions/reference/runners/github-hosted-runners)

## 2026-12-07 实机结果

上述 Ubuntu 虚拟机完成了 4 小时测试。独立程序启动耗时 0.058 秒，显式退出耗时 0.087 秒。输入平均码率为 6.37 Mbps，两路健康接收器全程零重试，第三路受限 60 秒后经过 5 次重试恢复。三路本地接入到写出的延迟直方图均报告 P95 ≤ 1 毫秒。

| 指标 | 四小时连续转推 | 随后进行的 32 轮启停重连 |
| --- | ---: | ---: |
| 相对四个 vCPU 的进程平均 CPU | 0.614% | 2.101% |
| 启动十秒后采样的进程 RSS 峰值 | 30.68 MiB | 9.94 MiB |
| 文件描述符（首个 / 末个 / 峰值） | 18 / 18 / 22 | 8 / 8 / 8 |
| 线程（首个 / 末个 / 峰值） | 6 / 8 / 8 | 7 / 7 / 7 |
| Go 协程（启动前 / 结束后） | 5 / 7 | 2 / 2 |

连续转推取得 14,384 个稳态样本，采样队列上限为 1,480,681 字节，测试进程的 Go 堆最高 19.0 MiB。32 轮反复启停产生 192 次重试，逐轮垃圾回收后保留堆峰值为 0.51 MiB。两个测试均通过。

被测独立程序的 SHA-256 为 `6868d82027ca3d6d3943b887979a29c444d88d7ee3cafc55b1cb5a4d9f1ac67e`。四小时测试二进制为 `02ed757c3d7c86cdbd9a20a1601a2fcc818535be503a404d26e18f5eacebd65d`，单独的启停测试二进制为 `ab9e593e33d5049d8b5a8430c34903dd3bbdec44cb052b3cf06f79d6a9c21b8f`。
