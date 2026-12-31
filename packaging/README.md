# Linux package publication

[Install the packages](../docs/install.md) · [Public repository](https://xujipm.github.io/hcutop/) · [Published files](https://github.com/xujipm/hcutop/tree/gh-pages)

The three sources use the same two static Go executables. The Debian and RPM packages install `/usr/bin/hcutop`, the manual and the licenses. They contain no installation scripts. pip installs the ELF directly into the environment's scripts directory. There is no Python launcher. See the [Fedora and EPEL source build](fedora/README.md) for the separate source RPM.

## First-time yum setup

The noarch repository RPM is built separately. It installs the repository definition, public key and license, with no executables, triggers or scriptlets. Keep the published RPM on the Pages branch across application upgrades. If its contents change, bump its release number, build and sign a new file, and update the hash and filename in the installer documentation, `packaging/index.html` and `packaging/verify.py`.

Preserve the `fedora/` directory on the Pages branch when updating packages. Each versioned subdirectory contains the source RPM proposal and a separately signed checksum list. These files are outside the yum index.

```sh
set -eu
work="$(mktemp -d)"
mkdir -p "$work/SOURCES"
cp packaging/hcutop.repo packaging/key.asc LICENSE "$work/SOURCES/"
rpmbuild -bb --define "_topdir $work" packaging/hcutop-release.spec
rpmsign --define "_gpg_name A56C6BB2569480FF94C4EFAF58AD9C37C50F5D99" \
    --define "_gpg_digest_algo sha256" --addsign "$work"/RPMS/noarch/*.rpm
sha256sum "$work"/RPMS/noarch/*.rpm
```

Place the signed RPM in `yum/` at the root of the Pages checkout. It is fetched by URL before yum can use the architecture-specific repositories.

## Build and stage

Use a clean checkout on Linux, with the Go toolchain from the release notes, Python 3.11+, dpkg-dev, apt-utils, rpm (including rpmbuild and rpmsign), createrepo-c and GnuPG. Have a second, clean checkout of the `gh-pages` branch outside the source tree. Keep its old packages so existing version pins continue to work.

```sh
set -eu
./scripts/build.sh
export SOURCE_DATE_EPOCH="$(git log -1 --format=%ct)"
stage="$(mktemp -d)"
site="$(realpath ../hcutop-pages)"
test "$(git -C "$site" branch --show-current)" = gh-pages
test -z "$(git -C "$site" status --porcelain)"
python3 packaging/build.py dist "$stage"
python3 packaging/repository.py stage "$site" --packages "$stage"
```

`build.py` checks the ELF architecture and hashes against `dist/SHA256SUMS`. Use a new version for changed binaries. Staging refuses to overwrite a published filename. Only public files belong in the Pages tree.

## Sign and index

Use the project signing key in a separate protected keyring. The published fingerprint is `A56C6BB2569480FF94C4EFAF58AD9C37C50F5D99`. Sign the new RPMs **before** generating the repository checksums.

```sh
key=A56C6BB2569480FF94C4EFAF58AD9C37C50F5D99
for pkg in "$stage"/*.rpm; do
    name=$(basename "$pkg")
    arch=$(basename "$pkg" .rpm)
    rpmsign --define "_gpg_name $key" --define "__gpg /usr/bin/gpg" \
        --define "_gpg_digest_algo sha256" --addsign "$site/yum/${arch##*.}/$name"
done
python3 packaging/repository.py index "$site"
for file in "$site"/yum/*/repodata/repomd.xml; do
    gpg --local-user "$key" --digest-algo SHA256 --armor --detach-sign \
        --output "$file.asc" "$file"
done
(
    cd "$site/apt/dists/stable"
    gpg --local-user "$key" --digest-algo SHA256 --clearsign --output InRelease Release
    gpg --local-user "$key" --digest-algo SHA256 --armor --detach-sign --output Release.gpg Release
)
```

Run `python3 packaging/verify.py "$site"` with `rpm2cpio`, `cpio` and `gpgv` installed. It checks the APT and RPM signatures, package hashes, pip links and all six executable payloads against `dist/`. It uses a temporary RPM database. In clean Linux environments, install a fresh copy, upgrade from the previous published version and compare the installed program to its file in `dist/`. Run `hcutop --version` and `hcutop --demo -1` on both architectures.

Publish the complete signed tree in one commit on `gh-pages` with `.nojekyll` at its root. After deployment, repeat the [installation checks](../docs/install.md) using HTTPS. If a key or source definition changes, update the corresponding SHA-256 pins in both `index.html` and `docs/install.md`.
