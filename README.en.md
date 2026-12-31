# hcutop

A read-only terminal monitor for Hygon HCU / DCU servers. Inspect a cluster node over SSH, compare cards, follow GPU workers back to their launcher and replay snapshots offline. The Linux release is a single static executable. No Python packages, Go runtime installation or daemon required.

[简体中文](README.md) · [Releases](https://github.com/xujipm/hcutop/releases/latest) · [Linux tests](https://github.com/xujipm/hcutop/actions/workflows/test.yml)

![Eight simulated HCUs, host usage, history and the process table](docs/images/overview.png)

*Captured from `hcutop --demo --lang en`. Real devices expose different subsets of these fields.*

## Try it

**The default delay is one second after each completed sample.** Use `-` for slower sampling, `+` for faster sampling and `p` to pause or resume.

If yum reports `No match for argument: hcutop`, check `yum repolist --enabled | grep -i hcutop`. On DNF-based systems, install the [project repository](https://xujipm.github.io/hcutop/#yum) first. Run this entire block as root in an empty directory. The first RPM contains the public key, repository definition and license. The repository flags only apply to these commands.

```sh
pkg=hcutop-release-1-1.noarch.rpm
curl -fsSL --proto '=https' --proto-redir '=https' "https://xujipm.github.io/hcutop/yum/$pkg" -o "$pkg" &&
echo "eba5e80f36d1e5ede9f862893ad79c44820a0d45985b1e8868ea7e276684b790  $pkg" | sha256sum -c - &&
yum -y --disablerepo='*' install "./$pkg" &&
yum -y --disablerepo='*' --enablerepo=hcutop --refresh install hcutop &&
/usr/bin/hcutop --version
```

Future updates use `yum update hcutop`. On Debian and Ubuntu, configure the [signed apt source](https://xujipm.github.io/hcutop/#apt) before running `sudo apt update && sudo apt install hcutop`. Both methods install to `/usr/bin/hcutop`. Check `type -a hcutop` for an older manual installation in your path.

Fedora and EPEL do not currently ship hcutop. Distribution maintainers can use the [source RPM and build instructions](packaging/fedora/README.md).

Alternatively, in a Linux Python 3 virtual environment, use the project's own [pip index](https://xujipm.github.io/hcutop/simple/hcutop/). This command leaves the default index unchanged.

```sh
python3 -m pip install --upgrade --index-url https://xujipm.github.io/hcutop/simple/ hcutop
hcutop --version
```

### Single-file or offline installation

Download [Linux x86-64](https://github.com/xujipm/hcutop/releases/latest/download/hcutop-linux-amd64) or [Linux ARM64](https://github.com/xujipm/hcutop/releases/latest/download/hcutop-linux-arm64) with the matching [checksums](https://github.com/xujipm/hcutop/releases/latest/download/SHA256SUMS). Choose the architecture of the **host CPU**. The following example is for an empty directory on x86-64 Linux with GNU coreutils.

```sh
base=https://github.com/xujipm/hcutop/releases/download/v0.3.2
curl -fLO "$base/hcutop-linux-amd64" &&
curl -fLO "$base/SHA256SUMS" &&
grep '  hcutop-linux-amd64$' SHA256SUMS | sha256sum -c - &&
install -Dm755 hcutop-linux-amd64 "$HOME/.local/bin/hcutop" &&
export PATH="$HOME/.local/bin:$PATH" &&
hcutop --version
hcutop --demo
```

For an air-gapped node, copy the binary and checksum file to the server and start at the `grep` step. For ARM64, replace `amd64` with `arm64` throughout.

**First live use** — Start as a regular user with `hcutop --backend sysfs --no-processes -1`. Run `hcutop --doctor` to identify the data source, card numbering, process visibility and missing fields. `hcutop --backend sysfs -i 5s` is a conservative starting point for a busy host. See the [validation report](docs/validation.md). Public reports, simulated sysfs/KFD trees and Linux executables have been tested. Training throughput, inference latency and driver behavior on physical Hygon hardware remain unverified.

## Follow a few processes

In the overview, move between processes with `↑` and `↓` or `j` and `k`. Press `d` if the device table has focus. Use `Space` to add or remove a `*` on each worker you want to compare, even if sorting changes. Press `v` to show only marked processes and press it again to restore the list. Other filters still apply. The tree keeps ancestors for context.

In the overview, `Esc` clears active filters first. With no filters it clears all marks. Marks disappear when the process drops out of the sample or you exit hcutop. They do not send signals, change scheduling or write to devices.

Try `hcutop --demo --lang en` and press `Space` → `j` → `Space` → `v`.

![Comparing memory and CPU use for two marked workers](docs/images/marked-en.png)

## Check the node and its cards

Each row shows the card model. The overview shows the **driver, DTK, hy-smi and Linux kernel versions** above the device table. At 80×24 it also fits the OS, HYHAL, VBIOS, firmware summary, eight cards and a process list. The header adapts to long kernel releases.

Press `5` to see full values, their sources and firmware components for each PCI address. Use `Esc` to go back or `d` and `Enter` to inspect one card. A `+5` next to SMC means five more firmware components. The header shows `mixed` when versions differ and `partial` when some cards lack data. `--` means unavailable. `…` marks a shortened value.

Version probes are cached. `--backend sysfs` never runs hy-smi, so its version remains unknown. Use the default `auto` mode for that field. The DTK and HYHAL versions reflect the installation visible to hcutop, which may differ inside a container. `--doctor` shows the detected sources. Text, JSON and offline replay preserve the recorded versions without reading the viewer's environment.

<details>
<summary>See the system view and per-card firmware</summary>

![System page with firmware components and VBIOS by PCI address](docs/images/system-en.png)

</details>

## Investigate a slow job

1. Press `2` for per-card history. Use the arrows and `Enter` to inspect temperatures, clocks, power and local allocations. `z` changes the window from 30 to 180 samples.
2. Press `i` to keep the device overview visible and show processes on the selected card. `d` moves focus between cards and processes. `Esc` backs out or clears filters.
3. Press `t` for the process tree or `u` for totals by user. Press `Enter` on a user to filter the process table. A multi-card process contributes one row and a single memory total.
4. Search with `s`, tag rows with `Space` and toggle marked rows with `v`. Click a column header or use `,`, `.` and `/` to change the sort column or direction. `o` followed by `g` sorts by VRAM, `oc` by CPU.
5. Press `p` to pause sampling, `+` or `-` to change its frequency, `?` for all controls and `q` to exit.

![Per-card compute and VRAM history](docs/images/history.png)

## Batch and offline use

```sh
hcutop -1 -d 0,2-4
hcutop --user "$(id -un)" --sort vram
hcutop --ascii --no-color --no-mouse --layout compact
hcutop --json --count 30 > run.ndjson
hcutop --replay run.ndjson
hcutop --replay hy-smi.txt -1
hcutop --prometheus
hcutop --help
```

- `auto` prefers Linux DRM, hwmon and KFD. It may use the system's `hy-smi` for PCI mapping, process data or device telemetry. `--backend sysfs` never starts the vendor utility. The `drm` ID space uses the literal number in `cardN`, which can differ from the `hy-smi` index.
- The collector waits one second after each sample by default. `-i` accepts delays from 1 to 60 seconds. It serializes queries, backs off on errors in the UI and marks stale readings. It has no device controls or workload signal commands. Monitoring has a cost. Measure application performance on your driver and workload before wider deployment.
- `--` indicates missing readings. Process CPU uses two snapshots and can exceed 100%. Per-process HCU utilization depends on driver output. The monitor does not infer it from total device usage.
- `--args` opts into command-line collection and may reveal secrets. Use `--no-processes` for device and host readings only. JSON includes local machine and user information. Prometheus mode emits device metrics to stdout without opening a port.
- See the [collector reference](docs/compatibility.md) for the fixed command lists, format sources and JSON units.

## Build

```sh
go build -o hcutop ./cmd/hcutop
go test ./...
./scripts/build.sh
```

Go 1.25 or later. Release builds use Go 1.27.5 with CGO disabled. On Linux you can also run `go install github.com/xujipm/hcutop/cmd/hcutop@v0.3.2`. The [main README](README.md) credits the interface and format references.

## License

hcutop's own code is distributed under the [MIT License](LICENSE). Dependencies retain their [respective licenses](internal/cli/notices.txt). Run `hcutop --licenses` to read both offline.
