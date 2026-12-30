#!/usr/bin/env python3
"""Package the checked, static release binaries without modifying their bytes."""
import argparse
import base64
import csv
import hashlib
import io
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import time
import zipfile

ROOT = Path(__file__).resolve().parents[1]
PROJECT = "https://github.com/xujipm/hcutop"
SUMMARY = "Read-only terminal monitor for Hygon HCU and DCU servers"
CONTACT = "hcutop maintainers <3202911+xujipm@users.noreply.github.com>"
NOTICES = ROOT / "internal/cli/notices.txt"
ARCHES = {"amd64": (62, "x86_64"), "arm64": (183, "aarch64")}


def copy(src, dst, mode):
    dst.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(src, dst)
    dst.chmod(mode)


def deb(binary, target, arch, version):
    with tempfile.TemporaryDirectory() as tmp:
        pkg = Path(tmp) / "pkg"
        copy(binary, pkg / "usr/bin/hcutop", 0o755)
        copy(NOTICES, pkg / "usr/share/doc/hcutop/THIRD-PARTY-NOTICES", 0o644)
        size = sum((p.stat().st_size + 1023) // 1024 for p in pkg.rglob("*") if p.is_file())
        (pkg / "DEBIAN").mkdir()
        (pkg / "DEBIAN/control").write_text(f"""Package: hcutop
Version: {version}-1
Architecture: {arch}
Section: admin
Priority: optional
Maintainer: {CONTACT}
Installed-Size: {size}
Homepage: {PROJECT}
Description: {SUMMARY}
 Interactive card and process views, resource history and offline replay.
 No daemon, device management operations or bundled hardware driver.
""", encoding="utf-8")
        path = target / f"hcutop_{version}-1_{arch}.deb"
        subprocess.run(["dpkg-deb", "--root-owner-group", "-Zxz", "-z6",
                        "--build", pkg, path], check=True)


def rpm(binary, target, arch, version):
    with tempfile.TemporaryDirectory() as tmp:
        top = Path(tmp)
        copy(binary, top / "SOURCES/hcutop", 0o755)
        copy(NOTICES, top / "SOURCES/THIRD-PARTY-NOTICES", 0o644)
        spec = top / "hcutop.spec"
        spec.write_text(f"""%global debug_package %{{nil}}
%global __os_install_post %{{nil}}
%global _build_id_links none
%global _binary_payload w6.xzdio
Name: hcutop
Version: {version}
Release: 1
Summary: {SUMMARY}
URL: {PROJECT}
License: LicenseRef-hcutop
Source0: hcutop
Source1: THIRD-PARTY-NOTICES
AutoReqProv: no

%description
Interactive card and process views, resource history and offline replay.
No daemon, device management operations or bundled hardware driver.

%install
install -Dm755 %{{SOURCE0}} %{{buildroot}}/usr/bin/hcutop
install -Dm644 %{{SOURCE1}} %{{buildroot}}/usr/share/doc/hcutop/THIRD-PARTY-NOTICES

%files
/usr/bin/hcutop
%dir /usr/share/doc/hcutop
%doc /usr/share/doc/hcutop/THIRD-PARTY-NOTICES
""", encoding="utf-8")
        subprocess.run(["rpmbuild", "-bb", "--quiet", "--target", arch,
                        "--define", f"_topdir {top}", "--define", f"_tmppath {top}",
                        "--define", "_buildhost hcutop",
                        "--define", "use_source_date_epoch_as_buildtime 1",
                        "--define", "clamp_mtime_to_source_date_epoch 1", spec], check=True)
        path, = (top / "RPMS" / arch).glob("*.rpm")
        copy(path, target / path.name, 0o644)


def wheel(binary, target, arch, version):
    # pip moves .data/scripts into the environment's bin directory. Keeping
    # the ELF there avoids a Python wrapper and preserves signals and the TTY.
    tag = f"py3-none-linux_{arch}"
    dist = f"hcutop-{version}"
    info = dist + ".dist-info"
    files = {
        f"{dist}.data/scripts/hcutop": binary.read_bytes(),
        f"{info}/METADATA": (f"Metadata-Version: 2.1\nName: hcutop\nVersion: {version}\n"
            f"Summary: {SUMMARY}\nHome-page: {PROJECT}\nRequires-Python: >=3\n\n"
            f"Static Linux executable for Hygon servers. See {PROJECT} for usage.\n").encode(),
        f"{info}/WHEEL": (f"Wheel-Version: 1.0\nGenerator: hcutop\n"
            f"Root-Is-Purelib: false\nTag: {tag}\n").encode(),
        f"{info}/THIRD-PARTY-NOTICES": NOTICES.read_bytes(),
    }
    records = io.StringIO(newline="")
    writer = csv.writer(records, lineterminator="\n")
    for name, data in files.items():
        digest = base64.urlsafe_b64encode(hashlib.sha256(data).digest()).rstrip(b"=").decode()
        writer.writerow([name, "sha256=" + digest, len(data)])
    writer.writerow([f"{info}/RECORD", "", ""])
    files[f"{info}/RECORD"] = records.getvalue().encode()
    stamp = time.gmtime(int(os.environ["SOURCE_DATE_EPOCH"]))[:6]
    with zipfile.ZipFile(target / f"{dist}-{tag}.whl", "w") as z:
        for name, data in files.items():
            member = zipfile.ZipInfo(name, stamp)
            member.create_system = 3
            member.external_attr = (0o100755 if ".data/scripts/" in name else 0o100644) << 16
            z.writestr(member, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("source", type=Path, help="directory containing both binaries and SHA256SUMS")
    p.add_argument("dest", type=Path, help="empty output directory")
    args = p.parse_args()
    if "SOURCE_DATE_EPOCH" not in os.environ:
        p.error("set SOURCE_DATE_EPOCH to the source revision's Unix timestamp")
    version = re.search(r'(?m)^const Version = "(\d+\.\d+\.\d+)"$',
                        (ROOT / "internal/model/model.go").read_text()).group(1)
    if args.dest.exists() and any(args.dest.iterdir()):
        p.error("dest must be empty")
    args.dest.mkdir(exist_ok=True, parents=True)
    sums = (args.source / "SHA256SUMS").read_text().splitlines()
    for arch, (machine, platform) in ARCHES.items():
        binary = args.source / f"hcutop-linux-{arch}"
        raw = binary.read_bytes()
        if (raw[:6] != b"\x7fELF\x02\x01" or int.from_bytes(raw[18:20], "little") != machine or
                f"{hashlib.sha256(raw).hexdigest()}  {binary.name}" not in sums):
            p.error(f"ELF architecture or checksum mismatch for {binary.name}")
        deb(binary, args.dest, arch, version)
        rpm(binary, args.dest, platform, version)
        wheel(binary, args.dest, platform, version)


if __name__ == "__main__":
    main()
