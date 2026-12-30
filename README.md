# hcutop

**海光 HCU / DCU 服务器的只读终端监控工具。** 在一次 SSH 会话里看多卡负载、追踪占显存的进程、找到对应的用户和启动器。一个 Linux 二进制文件，支持离线拷贝，运行时无需 Go、Python 包或驻留服务。

[![Linux checks](https://github.com/xujipm/hcutop/actions/workflows/test.yml/badge.svg)](https://github.com/xujipm/hcutop/actions/workflows/test.yml)
[下载](https://github.com/xujipm/hcutop/releases/latest) · [English](README.en.md) · [数据来源与兼容性](docs/compatibility.md) · [验证记录与实机验收](docs/validation.md)

![hcutop 中文总览，八张卡、主机负载、历史曲线和多卡进程](docs/images/overview-zh.png)

*上图来自 `hcutop --demo --lang zh`。模拟数据用于展示界面。真实节点的指标取决于驱动版本和当前用户权限。*

## 快速开始

| Linux 主机架构 | 文件 |
| --- | --- |
| 海光 CPU、其他 x86-64 主机 · `uname -m` 显示 `x86_64` | [hcutop-linux-amd64](https://github.com/xujipm/hcutop/releases/latest/download/hcutop-linux-amd64) |
| ARM64 主机 · `uname -m` 显示 `aarch64` | [hcutop-linux-arm64](https://github.com/xujipm/hcutop/releases/latest/download/hcutop-linux-arm64) |
| 校验文件 | [SHA256SUMS](https://github.com/xujipm/hcutop/releases/latest/download/SHA256SUMS) |

在 x86-64 Linux 的空目录中执行以下命令。内网节点可先在联网机器下载同一版本的程序和校验文件，拷入后从 `grep` 这行开始。ARM64 把文件名中的 `amd64` 换成 `arm64`。

```sh
base=https://github.com/xujipm/hcutop/releases/download/v0.1.0
curl -fLO "$base/hcutop-linux-amd64" &&
curl -fLO "$base/SHA256SUMS" &&
grep '  hcutop-linux-amd64$' SHA256SUMS | sha256sum -c - &&
install -Dm755 hcutop-linux-amd64 "$HOME/.local/bin/hcutop"
```

```sh
export PATH="$HOME/.local/bin:$PATH"
hcutop --demo --lang zh           # 先试界面，不访问设备
hcutop --doctor                   # 查询一次，检查卡号、指标和进程来源
hcutop --lang zh                  # 交互监控，按 ? 看帮助，q 退出
```

> **生产节点建议**　先以普通用户运行 `hcutop --backend sysfs --no-processes -1`。确认读数后，用 `hcutop --backend sysfs -i 5s` 低频观察。该模式不启动 `hy-smi`。本版本已做 Linux 容器、模拟内核和公开输出回放测试，尚未在海光实卡上测量训练吞吐或推理延迟。只读查询也有开销，首次上线请按[实机验收步骤](docs/validation.md#实机验收)检查。

## 从异常卡定位到任务

1. 在总览按 `2`，对比每张卡的计算与显存曲线。方向键选卡，`z` 切换最近 30、60、120、180 个采样点。
2. 按 `i`，总览的进程表只保留这张卡上的任务。也可以在总览按 `d` 选卡，按回车查看温度、频率、功耗和本卡显存分配。
3. 按 `t` 看进程树，找到 `torchrun` 等启动器。选中进程按回车查看 CPU、显存、RSS、父进程和可用的分卡数据。按 `Esc` 逐级返回。
4. 按 `u` 按用户汇总，回车筛选该用户。跨卡进程按 PID 只统计一次。按 `s` 搜索进程、用户、PID 或卡号。

![多卡曲线演示，绿色为计算利用率，蓝色为显存占用](docs/images/history.png)

<details>
<summary>展开查看进程树示例和按键表</summary>

![进程树演示](docs/images/tree.png)

| 按键 | 操作 |
| --- | --- |
| `1` · `2` / `g` · `3` / `t` · `4` / `u` | 总览、趋势、进程树、用户 |
| `↑` `↓` · `j` `k` · `Tab` · `PgUp` `PgDn` | 选择、翻页。支持鼠标滚轮、标签和表头点击 |
| `d` · `i` · `Enter` · `Esc` | 切换卡与进程焦点、筛选本卡进程、查看详情、返回或清除筛选 |
| `s` / `F3` · `Ctrl+U` | 搜索、清空搜索框 |
| `Space` · `v` | 标记进程、只看标记项 |
| `,` · `.` · `/` | 前一排序列、后一排序列、反序 |
| `o` 再按 `n u p g s c m t` 之一 | 按卡号、用户名、PID、显存、卡利用率、CPU、RSS、时间排序。第二键大写反序 |
| `←` `→` · `^` | 横向滚动命令、回到起点 |
| `a` · `c` · `f` | 自动、紧凑、完整布局 |
| `p` · `+` · `-` · `r` / `F5` | 暂停或继续采样、加快、减慢、重绘缓存 |
| `?` / `F1` · `q` / `Ctrl+C` | 帮助、退出监控 |

</details>

## 常用命令

```sh
hcutop -1                                # 纯文本快照，管道默认使用该模式
hcutop -d 0,2-4 --sort vram               # 看指定卡，显存从高到低
hcutop -u "$(id -un)" --sort cpu          # 查看本用户
hcutop --pid 12345                        # 跟踪一个 PID
hcutop --layout compact --ascii --no-mouse
hcutop --backend hy-smi --smi-path /opt/hyhal/bin/hy-smi --doctor
hcutop --prometheus                       # 单次指标文本，不监听端口
hcutop --json --count 30 -i 2s > run.ndjson
hcutop --replay run.ndjson                # 离线逐帧复盘
hcutop --replay hy-smi.txt -1             # 也可直接读已有的 hy-smi 报告
```

- **默认采集**　`auto` 优先使用 DRM、hwmon 和 KFD。按需用 `hy-smi` 的固定查询对齐 PCI 地址、补充进程或提供设备读数。`--backend sysfs` 强制只用内核接口。设备编号请以 `--doctor` 的 `IDs` 为准，DRM 的 `card1` 可能对应 `hy-smi` 的 0 号卡。
- **共享服务器**　默认间隔 2 秒，最短 1 秒。每轮完成后再计时，同一实例不会重叠采样。错误时交互界面保留最后读数，标记 `STALE` 并延长重试间隔。没有调频、复位、改功耗上限、发信号给作业或加载驱动的操作。
- **数据解释**　`--` 表示指标不可用。进程表的 MiB 是该 PID 的跨卡总量，设备详情只显示可确切归属的本卡用量。进程 CPU 从相邻两次采样计算，多线程进程可以超过 100%。查看 [JSON 字段和限制](docs/compatibility.md#输出约定)。
- **隐私**　默认只展示进程名。`--args` 会读取命令行，可能包含凭据。`--no-processes` 跳过进程采集。导出文件可含主机名、用户名、PID、PCI 地址等，请妥善保管。

## 从源码构建

```sh
go build -o hcutop ./cmd/hcutop
./hcutop --demo
go test ./...
./scripts/build.sh
```

需要 Go 1.25 或更新版本。发布包使用 Go 1.27.5，禁用 CGO，校验文件位于 `dist/`。第三方声明见 [notices.txt](internal/cli/notices.txt) 或 `hcutop --licenses`。

交互参考 [nvitop](https://github.com/XuehaiPan/nvitop#keybindings-for-monitor-mode)。命令及兼容性核对参考 [光合开发者社区 HY-SMI 手册](https://developer.sourcefind.cn/document/74da671f-1b65-11f1-a4a0-0242ac150003?id=d97eb008-1c32-11f1-a4a0-0242ac150003&version=74da671f-1b65-11f1-a4a0-0242ac150003)、[rookie-J/hy-smi](https://github.com/rookie-J/hy-smi) 和 [mcocdaa/hysmi-top](https://github.com/mcocdaa/hysmi-top)。hcutop 是独立实现的社区项目。
