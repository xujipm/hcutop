%global debug_package %{nil}
%global _binary_payload w6.xzdio
Name: hcutop-release
Version: 1
Release: 1
Summary: Signed repository configuration for hcutop
URL: https://github.com/xujipm/hcutop
License: MIT
BuildArch: noarch
Source0: hcutop.repo
Source1: key.asc
Source2: LICENSE

%description
Enables the hcutop yum/dnf repository for Linux x86_64 and aarch64.
Contains the repository definition, public signing key and project license.

%install
install -Dm644 %{SOURCE0} %{buildroot}/etc/yum.repos.d/hcutop.repo
install -Dm644 %{SOURCE1} %{buildroot}/etc/pki/rpm-gpg/RPM-GPG-KEY-hcutop

install -Dm644 %{SOURCE2} %{buildroot}/usr/share/licenses/hcutop-release/LICENSE

%files
%license /usr/share/licenses/hcutop-release/LICENSE
%config(noreplace) /etc/yum.repos.d/hcutop.repo
%config(noreplace) /etc/pki/rpm-gpg/RPM-GPG-KEY-hcutop
