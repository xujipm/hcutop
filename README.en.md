# hcutop

A read-only terminal monitor for Hygon HCU / DCU servers. Inspect a cluster node over SSH, compare cards, follow GPU workers back to their launcher and replay snapshots offline. The Linux release is a single static executable. No Python packages, Go runtime installation or daemon required.

[简体中文](README.md) · [Releases](https://github.com/xujipm/hcutop/releases/latest) · [Linux tests](https://github.com/xujipm/hcutop/actions/workflows/test.yml)

![Eight simulated HCUs, host usage, history and the process table](docs/images/overview.png)

*Captured from `hcutop --demo --lang en`. Real devices expose different subsets of these fields.*

## Try it

Download [Linux x86-64](https://github.com/xujipm/hcutop/releases/latest/download/hcutop-linux-amd64) or [Linux ARM64](https://github.com/xujipm/hcutop/releases/latest/download/hcutop-linux-arm64) with the matching [checksums](https://github.com/xujipm/hcutop/releases/latest/download/SHA256SUMS). Choose the architecture of the **host CPU**. The following example is for an empty directory on x86-64 Linux with GNU coreutils.

```sh
base=https://github.com/xujipm/hcutop/releases/download/v0.1.0
curl -fLO "$base/hcutop-linux-amd64" &&
curl -fLO "$base/SHA256SUMS" &&
grep '  hcutop-linux-amd64$' SHA256SUMS | sha256sum -c - &&
install -Dm755 hcutop-linux-amd64 "$HOME/.local/bin/hcutop"
export PATH="$HOME/.local/bin:$PATH"
hcutop --demo
```

For an air-gapped node, copy the binary and checksum file to the server and start at the `grep` step. For ARM64, replace `amd64` with `arm64` throughout.

**First live use** — Start as a regular user with `hcutop --backend sysfs --no-processes -1`. Run `hcutop --doctor` to identify the data source, card numbering, process visibility and missing fields. `hcutop --backend sysfs -i 5s` is a conservative starting point for a busy host. See the [validation report](docs/validation.md). Public reports, simulated sysfs/KFD trees and Linux executables have been tested. Training throughput, inference latency and driver behavior on physical Hygon hardware remain unverified.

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
hcutop --json --count 30 -i 2s > run.ndjson
hcutop --replay run.ndjson
hcutop --replay hy-smi.txt -1
hcutop --prometheus
hcutop --help
```

- `auto` prefers Linux DRM, hwmon and KFD. It may use the system's `hy-smi` for PCI mapping, process data or device telemetry. `--backend sysfs` never starts the vendor utility. The `drm` ID space uses the literal number in `cardN`, which can differ from the `hy-smi` index.
- The collector waits two seconds after each sample by default. It serializes queries, backs off on errors in the UI and marks stale readings. It has no device controls or workload signal commands. Monitoring has a cost. Measure application performance on your driver and workload before wider deployment.
- `--` indicates missing readings. Process CPU uses two snapshots and can exceed 100%. Per-process HCU utilization depends on driver output. The monitor does not infer it from total device usage.
- `--args` opts into command-line collection and may reveal secrets. Use `--no-processes` for device and host readings only. JSON includes local machine and user information. Prometheus mode emits device metrics to stdout without opening a port.
- See the [collector reference](docs/compatibility.md) for the fixed command lists, format sources and JSON units.

## Build

```sh
go build -o hcutop ./cmd/hcutop
go test ./...
./scripts/build.sh
```

Go 1.25 or later. Release builds use Go 1.27.5 with CGO disabled. Run `hcutop --licenses` for third-party notices. The [main README](README.md) credits the interface and format references.
