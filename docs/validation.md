# v0.3.2 验证记录

[返回首页](../README.md) · [指标和采集路径](compatibility.md) · [GitHub Actions](https://github.com/xujipm/hcutop/actions/workflows/test.yml)

**范围**　已验证解析、交互、正常和异常查询路径，以及 Linux 上模拟设备的采样开销。测试机没有海光加速卡。真实驱动读取耗时、设备电源状态、训练吞吐和推理延迟仍需要在目标节点验证。以下数字不代表海光硬件性能。

## 已完成的检查

| 检查 | 方法和结果 |
| --- | --- |
| 格式与单位 | 对照 [HY-SMI 手册及公开资料](compatibility.md#格式依据) 构造独立测试。涵盖 HCU、DCU、新旧列、温度通道、字节与 MiB、频率、缺失数据、附加警告和多卡 PID |
| 公开报告回放 | 对 [gpuworks 5 份文本](https://github.com/flitai-io/gpuworks/tree/master/internal/agent/gpu/testdata) 和 [hy-smi-exporter 2 份 JSON](https://github.com/di-matrix-ai/hy-smi-exporter/tree/main/internal/hysmi/testdata) 读取关键字段并断言。含 2 张 K100_AI 的 PCI 地址、仅报告百分比的显存、数组记录、virtual 字节数 |
| 版本字段 | 回放 [BW101 的两段公开日志](https://github.com/Gun-GitHub/Markdown/blob/bb971dd9c405890aef9b94e4ff6e1d346b64ee1a/加速卡/海光/BW101-测试.md) 中的设备和驱动行。两段都解析出驱动、型号和各 6 个固件组件。只有第二段提供 VBIOS。另核对双卡 JSON 的全局驱动和逐卡 VBIOS。使用临时安装目录验证 DTK、HYHAL、发行版和内核读取 |
| 内核与进程 | 构造 DRM、hwmon、KFD 和 procfs 目录。验证显示适配器排除、乱序 PCI 映射、无队列显存、PID 重用、权限或字段缺失、休眠状态跳过传感器、命令行默认关闭 |
| 管理命令 | 模拟旧版参数、超时、非零退出但含有部分数据、命令格式缓存、错误返回和超长输出。单独验证管理工具超时仍保留内核读数、休眠时跳过调用、Prometheus 不发版本查询 |
| 交互 | 模拟屏幕覆盖 44×11、80×24、124×34 等尺寸。验证长内核号、混合版本、缺失值和滚动。中英文伪终端测试覆盖默认 1 秒、标记和取消标记、仅看标记、切页、过滤、暂停、缩放和退出恢复。Linux 程序测试检查首屏型号、各版本和系统页组件 |
| 工具链 | Go 1.27.5，`go vet`、模块校验、竞态检查、解析器模糊测试通过。含入口包的 Go 语句覆盖率 85.3% |
| Linux 程序 | amd64 和 arm64 静态 ELF 均在隔离容器内执行，通过模拟 SMI、JSON、Prometheus、伪终端和内核数据测试。测试宿主为 ARM64，amd64 本地运行使用架构转译 |

## 软件源安装

使用[公开软件源](https://xujipm.github.io/hcutop/)在隔离的 Linux 容器中安装 0.3.1，再通过各自的包管理器升级到 0.3.2。两种架构升级前后的程序都与对应版本的静态发布文件逐字节相同，均完成版本查询和离线演示。测试宿主为 ARM64，x86-64 程序使用架构转译。

| 来源 | 已验证的操作 |
| --- | --- |
| yum / dnf | AlmaLinux 9 的 yum 和 Debian 12 的 DNF，分别以 aarch64 和 x86_64 验证仓库与 RPM 签名、安装、升级、运行和卸载 |
| apt | Debian 12 校验 InRelease 与包哈希，分别安装、升级、运行和卸载 arm64 和 amd64 软件包 |
| pip | 两种架构各自在 Python 3.13 虚拟环境中显式指定 `--index-url`，验证安装、升级、卸载和无缓存重新安装 |

另从没有启用项目源的 AlmaLinux 9 环境开始，验证了 `hcutop-release` 的 SHA-256、签名、配置文件和安装过程。卸载源配置包后，已经安装的监控程序仍可启动。校验项目源可使用[发布校验脚本](../packaging/verify.py)。

另用同一套源配置命令在 Fedora 44、Fedora Rawhide 46 的 ARM64 容器和 AlmaLinux 10.3 的 x86-64 容器里完成首次安装、哈希比对、运行和卸载。

## 公共 Go 代理和源码 RPM

[双架构发布测试](https://github.com/xujipm/hcutop/actions/runs/52873127028)在 Linux amd64 与 arm64 上从空模块缓存开始，指定 `https://proxy.golang.org` 和 `sum.golang.org`，执行 `go install github.com/xujipm/hcutop/cmd/hcutop@v0.3.2`，检查版本、演示输出和 MIT 许可。两台运行器还将发布的静态程序与本地构建逐字节比对。

用普通用户在断网环境中从[同一份 0.3.2-2 源码 RPM](../packaging/fedora/README.md)重新构建，执行单元测试、许可检查和内置演示。随后在新的同版本容器里安装生成的 RPM，运行 `rpm -V hcutop`，检查程序版本、演示、许可、手册和卸载。所有环境均通过。

| 容器系统 | 主机架构 | Go |
| --- | --- | --- |
| Fedora 44 | ARM64 | 1.26.1 |
| Fedora Rawhide 46 | ARM64 | 1.27.5 |
| AlmaLinux 9.9 | x86-64、ARM64 | 1.27.5 |
| AlmaLinux 10.3 | x86-64 | 1.27.5 |

两个 Fedora 环境的 `rpmlint` 检查均为 0 错误、0 警告。第 2 版打包配置修复了 EL10 普通用户清理临时 Go 缓存时的权限问题。该调整不改变 v0.3.2 监控程序的代码。以上为本地容器结果，x86-64 使用架构转译。Fedora 和 EPEL 尚未收录该包。

## 模拟八卡采样

Linux ARM64 容器使用普通用户、只读根目录、禁用网络、移除所有 capabilities。挂载测试生成的只读 `/sys`，保留容器自己的 `/proc`。用一个进程关联 8 张模拟加速卡，合计 3,840 MiB。每帧核对设备、进程、队列、显存和命令行字段。

| 条件 | 结果 |
| --- | --- |
| `--backend sysfs --json --count 70 -i 1s` | 70 帧，耗时 70.240 秒 |
| 子进程 CPU 时间除以总经过时间 | 单核的 0.564% |
| 采样耗时中位数 / P95 / 最大 | 16 / 30 / 81 毫秒 |
| 逐帧读取的最高常驻内存 | 10864 KiB |

此处测量的是批处理模式，包含进程归属与 JSON 输出。挂载目录上的文件读取与真实驱动的传感器查询成本不同。结果未包含终端绘制、实体设备和厂商 CLI 的资源消耗。

另用 `strace` 跟踪八卡模拟环境中的两条路径。纯内核模式连续 3 帧没有启动外部程序。自动模式连续 5 帧使用可完整读取的内核指标和 KFD 数据，模拟 `hy-smi` 合计启动两次，分别读取设备清单与工具版本。模拟 SMI 的卡号顺序与 DRM 相反，逐帧核对了所有卡的 VBIOS 和 SMC。

检查的系统调用中，未见写入 sysfs 或 procfs、打开加速卡设备节点、建立网络连接或向作业发信号。观察到的写操作目的地是标准输出与运行时 eventfd，`SIGURG` 为 Go 运行时进程内线程信号，`ioctl` 用于判断标准输出是否为终端。这个检查不覆盖真实 `hy-smi` 的内部行为。若设备或进程数据需要依赖 SMI，普通采样也会执行对应的查询。

## 本地复现

在源码根目录执行。Go 测试使用临时目录，模拟 SMI 脚本只接受测试参数。`kernel_smoke.py` 需要 Docker 和 Python 3，可使用预先缓存的 `python:3.13-slim-bookworm` 镜像。下面以 x86-64 主机为例。

```sh
go mod verify
go vet ./...
go test -race -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -1
go test -run '^$' -fuzz FuzzReport -fuzztime 45s -parallel=2 ./internal/smi
./scripts/build.sh
python3 scripts/smoke.py ./dist/hcutop-linux-amd64
python3 scripts/kernel_smoke.py ./dist/hcutop-linux-amd64 --samples 70
```

## 实机验收

先在一台有代表性的测试节点上以普通用户执行。生产任务优先，只观察现有的稳定负载。无需运行压力测试、重启驱动或改变卡的配置。

1. **记录基线**。记录主机架构、驱动和工具版本。取一段稳定窗口，从现有业务仪表盘记录训练步耗时、tokens/s 或推理 P95/P99 延迟，以及错误与重试。固定负载、批次大小和并发度。
2. **单次读数**。先运行 `hcutop --backend sysfs --no-processes -1`，然后运行 `hcutop --backend sysfs --doctor`。若需核对厂商索引，另运行一次 `hcutop --doctor`。对照节点已有 `hy-smi` 报告中的 PCI 地址、型号和容量。先核对编号再使用 `-d`。不要求不同时间的瞬时利用率完全相同。
3. **低频观察**。以 `hcutop --backend sysfs --no-processes -i 5s` 开始。确认业务指标稳定后加入进程采集，按 `d` 选卡、`i` 看任务、`t` 核对启动器。跨卡作业只应出现一次。驱动缺少必要计数器时再评估 `auto` 或 `hy-smi` 路径。
4. **比较相邻窗口**。比较监控前、监控中和退出后三段等长稳定窗口，重复数次，避开热身与 checkpoint。记录 `sample_ms`、监控进程 CPU/RSS 和同一业务指标。单独评估拟使用的采集模式及间隔。以业务自身正常波动和既定 SLO 为验收依据。
5. **停止条件**。若出现设备错误、读数持续过期、业务延迟抬升或吞吐异常，按 `q` 退出并保留脱敏证据。在定位原因前暂停扩大部署。退出不影响现有作业，不需要卸载驱动或停服务。

## 排障

| 现象 | 检查 |
| --- | --- |
| 没有设备 | 检查 `--doctor`、宿主的 `/sys/class/drm`、驱动及 `hy-smi` 绝对路径。容器可能仅挂载了部分 sysfs |
| 卡号与其他工具不同 | 比较 `id_space` 和 PCI 地址。带板载显示的节点可能从 `card1` 开始，不能简单减一 |
| 版本为 `--` | 按 `5` 或运行 `--doctor` 核对[版本来源](compatibility.md#版本来源)。检查当前容器可见的 DTK 和 HYHAL 路径。`--backend sysfs` 不启动厂商工具，因此不显示 hy-smi 版本 |
| 版本为 `不同` 或 `部分缺失` | 按 `5` 按 PCI 地址核对逐卡版本和各个固件组件。检查容器挂载和用户可读范围 |
| `PID --` 或 `Process data unavailable` | 检查 KFD 拓扑、可读权限和 PID 命名空间。用普通用户对照 `--backend hy-smi --doctor`。不建议为查看进程而放宽全机权限 |
| 进程 CPU 或 HCU% 为 `--` | CPU 需要相邻两次采样。若驱动只提供整卡 HCU%，进程利用率会保留为空 |
| `STALE` | 上次数据已过期或查询失败。检查提示、`--doctor` 或降低采样频率。`r` 重绘缓存，不会追加查询 |
| SSH 字符错位 | 使用 `--ascii --no-color --no-mouse --layout compact`，或用 `-1` 输出纯文本 |
| 需要分享日志 | 先移除主机名、用户名、路径、业务命令和设备标识。不要公开 `--args` 录制的原始文件 |
