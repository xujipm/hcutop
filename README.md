# hcutop

**海光 HCU / DCU 服务器的只读终端监控工具。** 在一次 SSH 会话里看多卡负载、追踪占显存的进程、找到对应的用户和启动器。一个 Linux 二进制文件，支持离线拷贝，运行时无需 Go、Python 包或驻留服务。

[![Linux checks](https://github.com/xujipm/hcutop/actions/workflows/test.yml/badge.svg)](https://github.com/xujipm/hcutop/actions/workflows/test.yml)
[下载](https://github.com/xujipm/hcutop/releases/latest) · [English](README.en.md) · [数据来源与兼容性](docs/compatibility.md) · [验证记录与实机验收](docs/validation.md)

![hcutop 中文总览，版本信息、八张卡的型号、主机负载、历史曲线和多卡进程](docs/images/overview-zh.png)

*上图来自 `hcutop --demo --lang zh`。模拟数据用于展示界面。真实节点的指标取决于驱动版本和当前用户权限。*

## 快速开始

**默认每轮采集完成后等待 1 秒。** 按 `-` 降低采样频率，按 `+` 加快，按 `p` 暂停或继续采集。按 `Space` 可[标记要关注的进程](#标记进程有什么用)。

### 通过软件源安装

选择一种方式即可。三个软件源由本项目在 GitHub Pages 上维护，支持 Linux x86-64 和 ARM64。首次使用 yum 或 apt 需要按链接中的步骤添加公钥和源。已手工安装过的用户可用 `type -a hcutop` 检查是否仍在运行旧版本。

| 安装方式 | 首次安装 |
| --- | --- |
| [yum / dnf](https://xujipm.github.io/hcutop/#yum) | 先安装 `hcutop-release` 配置包，见[下方完整命令](#yum-首次安装) |
| [apt](https://xujipm.github.io/hcutop/#apt) | [添加项目公钥和源](docs/install.md#apt)后运行 `sudo apt update && sudo apt install hcutop` |
| [pip 项目源](https://xujipm.github.io/hcutop/#pip) · 在 Python 3 虚拟环境中执行 | `python3 -m pip install --upgrade --index-url https://xujipm.github.io/hcutop/simple/ hcutop` |

安装后运行 `hcutop --version`，再用 `hcutop --demo --lang zh` 试用。参见[完整安装、升级与卸载说明](docs/install.md)。Fedora 和 EPEL 尚未收录 hcutop，发行版维护者可以下载[源码 RPM 和构建说明](packaging/fedora/README.md)。

### yum 首次安装

如果提示 `No match for argument: hcutop`，先执行 `yum repolist --enabled | grep -i hcutop`。没有输出说明当前还没有启用项目源。直接重复 `yum install hcutop` 无法添加这个源。

在使用 DNF 的系统上以 root 身份进入空目录，复制下面整段。第一步安装的 `hcutop-release` 只提供源配置、公钥和许可证。第二步才安装监控程序。两条命令对其他源的禁用仅限本次操作。

```sh
pkg=hcutop-release-1-1.noarch.rpm
curl -fsSL --proto '=https' --proto-redir '=https' "https://xujipm.github.io/hcutop/yum/$pkg" -o "$pkg" &&
echo "eba5e80f36d1e5ede9f862893ad79c44820a0d45985b1e8868ea7e276684b790  $pkg" | sha256sum -c - &&
yum -y --disablerepo='*' install "./$pkg" &&
yum -y --disablerepo='*' --enablerepo=hcutop --refresh install hcutop &&
/usr/bin/hcutop --version
```

以后可直接用 `yum install hcutop` 或 `yum update hcutop`。没有外网的服务器可用[离线包](https://github.com/xujipm/hcutop/releases/latest)。若仍运行旧版本，先执行 `type -a hcutop` 并核对 `/usr/bin/hcutop --version`。

### 单文件或离线安装

| Linux 主机架构 | 文件 |
| --- | --- |
| 海光 CPU、其他 x86-64 主机 · `uname -m` 显示 `x86_64` | [hcutop-linux-amd64](https://github.com/xujipm/hcutop/releases/latest/download/hcutop-linux-amd64) |
| ARM64 主机 · `uname -m` 显示 `aarch64` | [hcutop-linux-arm64](https://github.com/xujipm/hcutop/releases/latest/download/hcutop-linux-arm64) |
| 校验文件 | [SHA256SUMS](https://github.com/xujipm/hcutop/releases/latest/download/SHA256SUMS) |

在 x86-64 Linux 的空目录中执行以下命令。内网节点可先在联网机器下载同一版本的程序和校验文件，拷入后从 `grep` 这行开始。ARM64 把文件名中的 `amd64` 换成 `arm64`。

```sh
base=https://github.com/xujipm/hcutop/releases/download/v0.3.2
curl -fLO "$base/hcutop-linux-amd64" &&
curl -fLO "$base/SHA256SUMS" &&
grep '  hcutop-linux-amd64$' SHA256SUMS | sha256sum -c - &&
install -Dm755 hcutop-linux-amd64 "$HOME/.local/bin/hcutop" &&
export PATH="$HOME/.local/bin:$PATH" &&
hcutop --version
```

`export` 对当前会话生效。若下次登录仍提示“未找到命令”，把这条 `export` 写入当前 shell 的启动文件。也可以直接用 `"$HOME/.local/bin/hcutop"` 启动。

```sh
hcutop --demo --lang zh           # 先试界面，不访问设备
hcutop --doctor                   # 查询一次，检查卡号、指标和进程来源
hcutop --lang zh                  # 交互监控，按 ? 看帮助，q 退出
```

> **生产节点建议**　先以普通用户运行 `hcutop --backend sysfs --no-processes -1`。确认读数后，用 `hcutop --backend sysfs -i 5s` 低频观察。该模式不启动 `hy-smi`。本版本已做 Linux 容器、模拟内核和公开输出回放测试，尚未在海光实卡上测量训练吞吐或推理延迟。只读查询也有开销，首次上线请按[实机验收步骤](docs/validation.md#实机验收)检查。

## 标记进程有什么用

同一台服务器上跑着很多任务时，可以只看自己关心的几个进程。比如想对照两张卡上训练进程的显存和 CPU 占用，列表重新排序后也不用再找 PID。

1. 在总览用 `↑` `↓` 或 `j` `k` 选中进程。如果光标在设备表，按 `d` 切回进程表。
2. 按 **空格**，行首会出现 `*`。移到另一行再按空格，就同时标记了两个进程。在同一行再按空格可取消标记。
3. 按 **`v`** 只看已标记进程，再按一次恢复列表。卡号、用户和搜索筛选仍然生效。进程树还会保留上级进程以便追溯。
4. 在总览按 `Esc` 先清除当前筛选。没有筛选时，按 `Esc` 一次清空标记。

标记仅保存在当前会话中。进程从采样中消失或退出 hcutop 后，标记会清除。标记不会暂停、结束任务或改变显卡设置。

运行 `hcutop --demo --lang zh`，依次按 `空格` → `j` → `空格` → `v`，即可复现下图。

![只看标记的两个训练进程，比较显存和 CPU 占用](docs/images/marked.png)

## 核对节点环境

总览的 `MODEL` 列逐卡显示型号。设备表上方直接列出 **驱动、DTK、hy-smi、Linux 内核**，常用窗口还会显示系统发行版、HYHAL、VBIOS 和固件摘要。80×24 的终端可以同时看到八张卡和进程表。内核号很长时，窗口会自动调整列宽。

- 按 `5` 查看完整版本和来源，逐卡对照 PCI 地址、VBIOS 与 SMC、MEC、SDMA 等固件。按 `Esc` 返回。也可在总览按 `d` 选卡，再按 `Enter` 查看单卡详情。
- `SMC 00.04.06.00 +5` 表示还有五个固件组件。`不同` 表示卡间版本存在差异，`部分缺失` 表示部分卡未提供该项。`--` 表示当前来源不可用，`…` 表示显示空间不足。
- `hcutop --doctor` 列出版本及采集来源。`-1` 和 `--json` 可导出这些信息。旧记录回放时不会填入查看机器的版本。

版本查询会缓存。`--backend sysfs` 不启动管理工具，因此 hy-smi 版本显示为 `--`。若需查看这项版本，可选默认的 `auto` 模式。DTK 和 HYHAL 取自当前进程可见的安装信息，容器中可能与宿主机不同。详见[版本来源](docs/compatibility.md#版本来源)。

<details>
<summary>查看系统页和逐卡固件示例</summary>

![系统页演示，逐卡显示型号、PCI 地址、VBIOS 和固件版本](docs/images/system.png)

</details>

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
| `1` · `2` / `g` · `3` / `t` · `4` / `u` · `5` | 总览、趋势、进程树、用户、系统 |
| `↑` `↓` · `j` `k` · `Tab` · `PgUp` `PgDn` | 选择、翻页。支持鼠标滚轮、标签和表头点击 |
| `d` · `i` · `Enter` · `Esc` | 切换卡与进程焦点、筛选本卡进程、查看详情、返回或清除筛选 |
| `s` / `F3` · `Ctrl+U` | 搜索、清空搜索框 |
| `Space` · `v` | 标记或取消标记当前进程、在只看标记与原列表间切换 |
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
hcutop --json --count 30 > run.ndjson
hcutop --replay run.ndjson                # 离线逐帧复盘
hcutop --replay hy-smi.txt -1             # 也可直接读已有的 hy-smi 报告
```

- **默认采集**　`auto` 优先使用 DRM、hwmon 和 KFD。按需用 `hy-smi` 的固定查询对齐 PCI 地址、读取型号和版本、补充进程或提供设备读数。`--backend sysfs` 只通过内核接口读取设备。设备编号请以 `--doctor` 的 `IDs` 为准，DRM 的 `card1` 可能对应 `hy-smi` 的 0 号卡。
- **共享服务器**　默认间隔 1 秒，`-i` 可设为 1 至 60 秒。每轮完成后再计时，同一实例不会重叠采样。错误时交互界面保留最后读数，标记 `STALE` 并延长重试间隔。没有调频、复位、改功耗上限、发信号给作业或加载驱动的操作。
- **数据解释**　`--` 表示指标不可用。进程表的 MiB 是该 PID 的跨卡总量，设备详情只显示可确切归属的本卡用量。进程 CPU 从相邻两次采样计算，多线程进程可以超过 100%。查看 [JSON 字段和限制](docs/compatibility.md#输出约定)。
- **隐私**　默认只展示进程名。`--args` 会读取命令行，可能包含凭据。`--no-processes` 跳过进程采集。导出文件可含主机名、用户名、PID、PCI 地址等，请妥善保管。

## 从源码构建

```sh
go build -o hcutop ./cmd/hcutop
./hcutop --demo
go test ./...
./scripts/build.sh
```

需要 Go 1.25 或更新版本。发布包使用 Go 1.27.5，禁用 CGO，校验文件位于 `dist/`。已有 Go 的 Linux 节点也可执行 `go install github.com/xujipm/hcutop/cmd/hcutop@v0.3.2`，程序写入 `GOBIN` 或默认的 `$(go env GOPATH)/bin`。

## 许可证

hcutop 自有代码使用 [MIT 许可证](LICENSE)。第三方依赖保留各自的[许可声明](internal/cli/notices.txt)。运行 `hcutop --licenses` 可离线查看两者。

总览布局和交互参考 [nvitop 的设备面板](https://github.com/XuehaiPan/nvitop/blob/main/nvitop/tui/screens/main/panels/device.py) 和[快捷键](https://github.com/XuehaiPan/nvitop#keybindings-for-monitor-mode)。命令及兼容性核对参考 [光合开发者社区 HY-SMI 手册](https://developer.sourcefind.cn/document/74da671f-1b65-11f1-a4a0-0242ac150003?id=360c3472-1b67-11f1-a4a0-0242ac150003&version=74da671f-1b65-11f1-a4a0-0242ac150003)、[rookie-J/hy-smi](https://github.com/rookie-J/hy-smi) 和 [mcocdaa/hysmi-top](https://github.com/mcocdaa/hysmi-top)。hcutop 是独立实现的社区项目。
