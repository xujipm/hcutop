#!/usr/bin/env python3
"""Test the packaged sysfs backend under Linux with an isolated eight-card tree.

Run on a Docker host. Kernel fixtures are written ONLY under a fresh temporary
directory. The container has no host accelerator device or network access.
"""
import argparse
import json
import os
from pathlib import Path
import statistics
import subprocess
import sys
import tempfile
import time


def prepare(root):
    def put(relpath, value):
        path = root / relpath
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(str(value) + "\n", encoding="ascii")
        path.chmod(0o644)

    put("class/drm/card0/device/uevent", "DRIVER=ast")
    put("module/hydcu/version", "6.3.31-V1.5.3")
    for i in range(8):
        bus = 21 + i * 8
        dev = f"class/drm/card{i+1}/device/"
        put(dev + "uevent", f"DRIVER=hydcu\nPCI_SLOT_NAME=0000:{bus:02x}:00.0")
        put(dev + "vendor", "0x1d94")
        put(dev + "product_name", "K100_AI")
        put(dev + "vbios_version", f"1.2.{i}")
        put(dev + "firmware_version", "00.04.01.00")
        put(dev + "power/runtime_status", "active")
        put(dev + "gpu_busy_percent", [0, 21, 98, 0, 81, 93, 0, 12][i])
        put(dev + "mem_info_vram_used", 2**30 * (i + 1))
        put(dev + "mem_info_vram_total", 2**36)
        put(dev + "hwmon/hwmon1/temp1_input", 42000 + i * 1000)
        put(dev + "hwmon/hwmon1/power1_input", 111000000 + i * 1000000)
        put(dev + "hwmon/hwmon1/freq1_input", 1500000000)
        gpu = 15679 + i * 58
        node = f"class/kfd/kfd/topology/nodes/{i+1}/"
        put(node + "properties", f"domain 0\nlocation_id {bus << 8}")
        put(node + "gpu_id", gpu)
        put(f"class/kfd/kfd/proc/1/vram_{gpu}", 2**28 if i == 0 else 2**29)
        put(f"class/kfd/kfd/proc/1/queues/{i}/gpuid", gpu)
    root.chmod(0o755)
    for path in root.rglob("*"):
        if path.is_dir():
            path.chmod(0o755)


def inside(samples):
    import resource
    start = time.monotonic()
    times, rss = [], []
    command = ["/app/hcutop", "--backend", "sysfs", "--json", "--count", str(samples), "-i", "1s"]
    with subprocess.Popen(command, stdout=subprocess.PIPE, text=True) as proc:
        for raw in proc.stdout:
            obj = json.loads(raw)
            assert obj["process_source"] == "kfd" and obj["id_space"] == "drm"
            assert obj["source"] == "sysfs" and not obj.get("warnings")
            info = obj["system"]
            assert info["kernel"] == os.uname().release and info["os"].startswith("Debian")
            assert info["driver_version"] == "6.3.31-V1.5.3" and not info["hy_smi_version"]
            assert [d["vbios_version"] for d in obj["devices"]] == [f"1.2.{i}" for i in range(8)]
            assert all(d["firmware"]["FW"] == "00.04.01.00" for d in obj["devices"])
            assert [d["id"] for d in obj["devices"]] == list(range(1, 9))
            assert obj["devices"][2]["util_pct"] == 98
            assert obj["devices"][6]["temp_c"] == 48
            job, = obj["processes"]
            assert job["pid"] == 1 and job["user"] == "nobody"
            assert job["vram_mib"] == 3840 and len(job["allocations"]) == 8
            assert all(row["has_queue"] for row in job["allocations"])
            assert "command" not in job
            times.append(obj["sample_ms"])
            try:
                info = Path(f"/proc/{proc.pid}/status").read_text()
                rss.append(int(info.split("VmRSS:")[1].split()[0]))
            except (IndexError, OSError):
                pass  # The process can already have exited on the last frame.
        assert proc.wait() == 0 and len(times) == samples
    duration = time.monotonic() - start
    assert duration >= samples - 1
    usage = resource.getrusage(resource.RUSAGE_CHILDREN)
    print(json.dumps({
        "samples": samples, "seconds": round(duration, 3),
        "one_core_pct": round((usage.ru_utime + usage.ru_stime) / duration * 100, 3),
        "median_ms": statistics.median(times), "p95_ms": sorted(times)[(samples * 95 - 1) // 100],
        "max_ms": max(times), "max_observed_rss_kib": max(rss, default=None)
    }))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("binary", type=Path)
    p.add_argument("--samples", type=int, default=3)
    args = p.parse_args()
    if not args.binary.is_file() or args.samples < 1:
        p.error("provide an existing Linux binary and a positive sample count")
    with tempfile.TemporaryDirectory() as tmp:
        prepare(Path(tmp))
        subprocess.run([
            "docker", "run", "--rm", "--network", "none", "--read-only",
            "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
            "--pids-limit", "48", "--user", "65534:65534",
            "--tmpfs", "/tmp:rw,nosuid,mode=1777,size=16m",
            "-v", f"{Path(tmp).resolve()}:/sys:ro",
            "-v", f"{args.binary.resolve()}:/app/hcutop:ro",
            "-v", f"{Path(__file__).resolve()}:/app/check.py:ro",
            "python:3.13-slim-bookworm", "python", "-B", "/app/check.py",
            "--inside", str(args.samples),
        ], check=True, timeout=args.samples * 2 + 120)


if __name__ == "__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "--inside":
        inside(int(sys.argv[2]))
    else:
        main()
