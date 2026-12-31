# Building an RPM from source

This is a packaging proposal for Fedora and EPEL. The GitHub Pages repository is maintained by this project. Inclusion in either distribution requires a separate community review.

The spec uses the distribution's Go compiler, flags and RPM macros. Its inputs are the upstream tag, a dependency archive generated with [Go Vendor Tools](https://fedora.gitlab.io/sigs/go/go-vendor-tools/scenarios/) and a small TOML file. The build runs Go tests, validates the license expression and runs the CLI against built-in demo data. No HCU, device driver, private signing key or network access is needed during the RPM build.

## Review files for 0.3.2-2

[Spec](https://xujipm.github.io/hcutop/fedora/0.3.2-2/hcutop.spec) · [Source RPM](https://xujipm.github.io/hcutop/fedora/0.3.2-2/hcutop-0.3.2-2.fc46.src.rpm) · [Checksums](https://xujipm.github.io/hcutop/fedora/0.3.2-2/SHA256SUMS) · [Signature](https://xujipm.github.io/hcutop/fedora/0.3.2-2/SHA256SUMS.asc)

Revision 2 keeps the Go module cache writable inside the temporary build directory. This lets an unprivileged EL10 builder remove toolchain modules during the final RPM cleanup. The application code and dependencies are unchanged from v0.3.2. The original release includes revision 1, which can also be rebuilt on EL10 by setting `GOMODCACHE` to a separate private temporary directory outside the build tree.

Use a clean build environment with Go 1.25 or later, `rpm-build`, `go-rpm-macros`, `go-vendor-tools`, `askalono-cli`, `bzip2`, `gcc`, `tar` and the standard RPM build tools. The verification commands below also require `curl`, `gpg`, `gpgv` and GNU coreutils. Run as an ordinary user from the project checkout. First check the fingerprint of [the signing key](../key.asc) against `A56C 6BB2 5694 80FF 94C4 EFAF 58AD 9C37 C50F 5D99`.

```sh
set -eu
base=https://xujipm.github.io/hcutop/fedora/0.3.2-2
dir="$(mktemp -d)"
gpg --batch --dearmor -o "$dir/key.gpg" packaging/key.asc
cd "$dir"
for name in SHA256SUMS SHA256SUMS.asc hcutop.spec hcutop-0.3.2-2.fc46.src.rpm \
            go-vendor-tools.toml hcutop-0.3.2-vendor.tar.bz2 key.asc
do
  curl -fsSL --proto '=https' --proto-redir '=https' "$base/$name" -o "$name"
done
gpgv --keyring "$dir/key.gpg" SHA256SUMS.asc SHA256SUMS
sha256sum -c SHA256SUMS
rpmbuild --rebuild --define "_topdir $dir/build" hcutop-0.3.2-2.fc46.src.rpm
```

## Reproduce the build from the upstream tag

Start a new shell in a checkout containing the revision 2 spec. Install `rpmlint` for the last command.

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
