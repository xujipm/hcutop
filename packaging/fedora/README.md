# Building an RPM from source

This is a packaging proposal for Fedora and EPEL. The GitHub Pages repository is maintained by this project. Inclusion in either distribution requires a separate community review.

The spec uses the distribution's Go compiler, flags and RPM macros. Its inputs are the upstream tag, a dependency archive generated with [Go Vendor Tools](https://fedora.gitlab.io/sigs/go/go-vendor-tools/scenarios/) and a small TOML file. The build runs Go tests, validates the license expression and runs the CLI against built-in demo data. No HCU, device driver, private signing key or network access is needed during the RPM build.

## Reproduce the build

Use a clean Fedora build environment with Go 1.25 or later, `rpm-build`, `go-rpm-macros`, `go-vendor-tools`, `askalono-cli`, `bzip2`, `gcc`, `tar` and the standard RPM build tools. The following example expects a checkout at the same tag as the spec.

```sh
set -eu
version=0.3.2
root="$(mktemp -d)"
mkdir -p "$root/SOURCES"
cp packaging/fedora/hcutop.spec packaging/fedora/go-vendor-tools.toml "$root/SOURCES/"
cd "$root/SOURCES"
curl -fL "https://codeload.github.com/xujipm/hcutop/tar.gz/refs/tags/v$version" \
  -o "hcutop-$version.tar.gz"
go_vendor_archive create -c go-vendor-tools.toml \
  -O "hcutop-$version-vendor.tar.bz2" "hcutop-$version.tar.gz"
rpmbuild -ba --define "_topdir $root" hcutop.spec
rpmlint hcutop.spec "$root"/SRPMS/*.src.rpm "$root"/RPMS/*/hcutop-[0-9]*.rpm
```

The archive step needs access to the modules pinned by `go.mod` and `go.sum`, or a pre-populated module cache. With a local file proxy use `--no-use-module-proxy` to keep your existing `GOPROXY` value. To build offline from the release assets, copy the matching `hcutop-0.3.2-vendor.tar.bz2` into `SOURCES` instead. Compare its SHA-256 with the signed release manifest before use.

For an independent clean-room build, use the resulting SRPM with your target's `mock` configuration. The packages built from this spec follow the distribution's toolchain and may differ byte-for-byte from the upstream static executables. They install `/usr/bin/hcutop` and the same manual. They do not install a repository file.
