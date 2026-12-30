# 采集、兼容性与输出

[返回首页](../README.md) · [验收与排障](validation.md) · [English](../README.en.md)

hcutop 面向已安装海光驱动的 Linux 主机。选择程序包时看主机 CPU 架构。可用指标由驱动、内核导出文件、容器挂载和用户权限共同决定。型号相同的两台机器也可能返回不同字段。

## 采集路径

| 选择 | 设备指标 | 进程数据 | 设备编号 |
| --- | --- | --- | --- |
| `--backend auto`（默认） | 优先 DRM 和 hwmon，核心读数不足时可转用 `hy-smi` | 内核路径优先使用 KFD，映射可靠时可回退到 `--showpids`。SMI 路径使用 `--showpids` | 可完整匹配时用 `hy-smi`，否则使用内核编号并提示 |
| `--backend sysfs` | DRM、hwmon | KFD | 内核 `cardN` 的 N，可能从 1 开始 |
| `--backend hy-smi` | 由本机工具返回 | `--showpids` | `hy-smi` 的设备索引 |
| `--demo` · `--replay FILE` | 模拟或文件 | 同一数据源 | 由样例或报告决定 |

`--no-processes` 跳过实时进程查询、KFD 拓扑映射和进程详情读取。主机 CPU、内存和负载仍来自 `/proc`。`--prometheus` 自动关闭进程采集。`--doctor` 读取一帧，列出数据来源、卡号、缺失指标和警告，不打印进程清单。

### 内核接口

- 只枚举 `/sys/class/drm/cardN/device` 下识别为 `hycu`、`hydcu` 或厂商 ID `0x1d94` 的设备。读取 `gpu_busy_percent`、`mem_info_vram_used` 和 `mem_info_vram_total`。显存以字节读入，统一换算为 MiB。
- 从相关 hwmon 目录读取 `temp*_input`、`power1_average` 或 `power1_input`、`power1_cap`、`freq1_input`、`freq2_input`。输入单位分别按毫摄氏度、微瓦、赫兹处理。温度通道优先使用 `temp*_label`，没有标签时按 edge、junction、mem、core 顺序解释，建议在目标节点核对。
- Linux 明确报告 `suspended`、`suspending`、`resuming` 或 `error` 时，内核路径跳过该卡的传感器读取，自动模式本轮也跳过全卡 SMI 调用。状态缺失或在查询间隙改变时，无法保证驱动不会唤醒设备。强制 `hy-smi` 模式由厂商工具处理电源状态。参见 [Linux 运行时电源管理](https://docs.kernel.org/power/runtime_pm.html)。
- 通过 `/sys/class/kfd/kfd/topology/nodes` 的 `domain`、`location_id` 匹配 PCI 地址。地址缺失时可用 `drm_render_minor` 对照 `renderD*`。匹配冲突时不凭枚举顺序推断。相关接口见 [HYGON-AI/hcu-dcgm](https://github.com/HYGON-AI/hcu-dcgm/blob/master/pkg/dcgm/sysfs.go)。
- 对 KFD 的 `proc/<pid>` 目录读取 `vram_<gpu_id>` 和 `queues/*/gpuid`。保留已分配显存但暂无队列的卡，也保留有队列但显存未知的卡。`has_queue` 只说明看到队列，不能据此推断计算利用率。
- 仅对已识别的计算进程及其有限祖先链读取 `/proc/<pid>/stat` 和 `status`。本地 `/etc/passwd` 无匹配时显示数字 UID。不读取进程环境变量。只有显式传入 `--args` 时才读取计算进程的 `cmdline`，上限 4 KiB。进程可能在读取中退出，容器内外的 PID 命名空间也可能不同。

### 厂商工具

默认优先查找 [HYHAL 目录](https://developer.sourcefind.cn/document/74da671f-1b65-11f1-a4a0-0242ac150003?id=981ee5f1-1c32-11f1-a4a0-0242ac150003&version=74da671f-1b65-11f1-a4a0-0242ac150003) 下的 `/opt/hyhal/bin/hy-smi`，再检查系统目录、DTK 目录和 PATH。需要指定版本时请提供可信程序的绝对路径。hcutop 不下载、不安装、不修改驱动或管理工具。

[查询实现](../internal/smi/runner.go) 固定了全部参数组合。每个调用都直接传递参数，不通过 shell。下表按用途列出所有可能的调用。每轮只用到其中一部分。

| 用途 | 固定参数 |
| --- | --- |
| 内核读数完整时对齐卡号和名称 | `--showbus --showproductname` |
| 设备查询首选 | `--showuse --showmeminfo vram --showtemp --showpower --showmaxpower --showclocks --showbus --showproductname --json` |
| 文本兼容 | `--showuse --showmeminfo vram --showtemp --showpower --showmaxpower --showclocks --showbus --showproductname` |
| 精简文本 | `--showuse --showmeminfo vram --showtemp --showpower` |
| 最后尝试汇总表 | 无参数 |
| 活跃进程 | `--showpids` |

只有在需要 SMI 设备读数时才探测兼容格式。首次找到可解析的格式后缓存使用。一次采样的管理命令共享 `--timeout`（默认 5 秒）。超时后结束本次启动的查询子进程，进程查询出错后冷却 30 秒。外部工具及不可中断的内核读取仍受系统自身行为约束。

没有调频、功耗设置、风扇设置、重置、故障注入、驱动加载或向计算进程发信号的入口。不执行 `-a`、`--showhcuutil` 和带宽统计。关于耗时统计项可参看 [HCU Exporter 采集成本](https://github.com/HYGON-AI/hcu-exporter#采集成本与-metrics-level)。

## 格式依据

| 资料 | 核对内容 |
| --- | --- |
| [光合开发者社区 · 监控 HCU 运行信息](https://developer.sourcefind.cn/document/74da671f-1b65-11f1-a4a0-0242ac150003?id=d97eb008-1c32-11f1-a4a0-0242ac150003&version=74da671f-1b65-11f1-a4a0-0242ac150003) | 8 卡汇总表、功耗、显存及 HCU 百分比、解码和编码列 |
| [硬件信息](https://developer.sourcefind.cn/document/74da671f-1b65-11f1-a4a0-0242ac150003?id=34b1154d-1c32-11f1-a4a0-0242ac150003&version=74da671f-1b65-11f1-a4a0-0242ac150003) · [软件信息](https://developer.sourcefind.cn/document/74da671f-1b65-11f1-a4a0-0242ac150003?id=5bbf1e55-1c32-11f1-a4a0-0242ac150003&version=74da671f-1b65-11f1-a4a0-0242ac150003) · [输出选项](https://developer.sourcefind.cn/document/74da671f-1b65-11f1-a4a0-0242ac150003?id=6423887c-1c32-11f1-a4a0-0242ac150003&version=74da671f-1b65-11f1-a4a0-0242ac150003) | `HCU[n]` 字段、VRAM 与 GTT 的口径、时钟级别、无进程输出和 JSON 卡号 |
| [GPUStack Z100L](https://github.com/gpustack/gpustack/issues/1508) · [K100_AI](https://github.com/gpustack/gpustack/discussions/5046) | 实际日志格式，含附在 JSON 前后的诊断行 |
| [gpuworks 测试数据](https://github.com/flitai-io/gpuworks/tree/master/internal/agent/gpu/testdata) · [hy-smi-exporter 测试数据](https://github.com/di-matrix-ai/hy-smi-exporter/tree/main/internal/hysmi/testdata) | 汇总宽表和窄表、分卡文本、`card_0` 对象、数组、已有 virtual 报告 |
| [rookie-J/hy-smi](https://github.com/rookie-J/hy-smi) · [hysmi-top](https://github.com/mcocdaa/hysmi-top) | 命令参考、进程索引列表、内核传感器和终端交互场景 |

这些资料用于比对字段和行为。仓库中的测试数据和界面演示由项目自行构造。文档或样例可解析不代表某款板卡或固件通过实机验收。

## 输出约定

`hcutop --json` 默认输出一帧。`--count N` 或 `--watch` 逐行输出 JSON，每行自包含，便于按行处理。`hcutop --demo --json` 可直接查看完整结构。字段定义见 [model.go](../internal/model/model.go)。

| 字段 | 含义 |
| --- | --- |
| `schema`、`time`、`sample_ms` | `hcutop/v1`、采样开始时间（RFC 3339）、本次采集耗时（毫秒） |
| `source`、`id_space` | 来源为 `sysfs`、`hy-smi`、`demo` 或 `replay`。编号体系为 `drm`、`hy-smi`、`demo` 或离线报告的 `virtual` |
| `process_source`、`processes_partial`、`warnings` | 区分 KFD、SMI、报告、模拟、`disabled` 和 `unavailable`。部分可见时会给出提示，避免将未知归属当成 0 个进程 |
| `host` | 主机名、CPU、内存、交换区、平均负载和运行时间 |
| `devices[]` | 卡号、PCI 地址、型号、`util_pct`、`vram_used_mib`、`vram_total_mib`、`vram_pct`、温度、功率、上限、时钟和可用附加字段 |
| `processes[]` | 每个 PID 一行，含用户、`devices`、总显存、CPU、RSS 和运行时长。有可靠分卡数据时输出 `allocations[]` |
| `parents[]` | 用于进程树的有限祖先链，不计入显存汇总 |

- `_pct` 以百分数表示。`_mib` 使用 2²⁰ 字节，`_c` 为摄氏度，`_w` 为瓦，`_mhz` 为兆赫，`_s` 为秒。主要缺失值为 `null`，可选字段可能省略。不要将缺失值补为零。
- `-d` 过滤设备和关联的 PID。跨卡进程保留原有的卡号列表和总显存。每卡明细无法确定时留空。过滤只改变展示与导出范围，不能用作权限隔离，也不会把 SMI 全卡查询变成单卡查询。
- `--prometheus` 输出一次纯文本，指标使用比率、字节、摄氏度、瓦和赫兹。省略缺失值，标签中不含用户和命令。示例可运行 `hcutop --demo --prometheus`。
- `--replay` 接受 hcutop JSON/NDJSON（最多 32 MiB、10,000 帧）或一份原始 SMI 报告（最多 2 MiB）。保存的 `virtual --show-device-info` 仅用于离线读取显存分配和物理卡信息，不关联宿主机进程。回放按 `-i` 的间隔播放，保留原始数据时间，末帧停留。
- 历史保存在内存中，每条最多 180 点，最多跟踪 1,024 个进程的曲线。每轮最多保留 4,096 个计算进程、512 个父进程。交互退出后不写历史。批处理退出码为 0（成功）、1（采集或输入错误）、2（命令行错误）。
