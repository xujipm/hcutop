%bcond check 1
%global goipath github.com/xujipm/hcutop
Version:        0.3.2
%global tag     v%{version}
%gometa -L -f

Name:           hcutop
Release:        2%{?dist}
Summary:        Read-only terminal monitor for Hygon HCU and DCU accelerators

# hcutop is MIT. The Go dependencies add Apache-2.0 and BSD-3-Clause.
License:        Apache-2.0 AND BSD-3-Clause AND MIT
URL:            %{gourl}
Source0:        %{gosource}
# Generated with go_vendor_archive create -c go-vendor-tools.toml hcutop.spec
Source1:        https://github.com/xujipm/hcutop/releases/download/%{tag}/%{name}-%{version}-vendor.tar.bz2
Source2:        go-vendor-tools.toml
BuildRequires:  golang >= 1.25
BuildRequires:  go-vendor-tools
BuildRequires:  bzip2

%description
hcutop shows Hygon accelerator utilization, memory, temperature, firmware
and processes in a terminal. It reads Linux kernel metrics and can use the
vendor command for additional device information. It supports JSON
and Prometheus snapshots and offline replay without accelerator hardware.

%prep
%goprep -p1
tar -xf %{S:1}

%generate_buildrequires
%go_vendor_license_buildrequires -c %{S:2}

%build
%global gomodulesmode GO111MODULE=on
# EL10 unpacks toolchain modules during offline builds. Keep the temporary
# cache removable by the unprivileged builder during RPM cleanup.
export GOTOOLCHAIN=local GOPROXY=off
export GOMODCACHE="%{gobuilddir}/pkg/mod"
export GOFLAGS="${GOFLAGS:+$GOFLAGS }-modcacherw"
%gobuild -o %{gobuilddir}/bin/hcutop %{goipath}/cmd/hcutop

%install
%go_vendor_license_install -c %{S:2}
install -Dpm0755 %{gobuilddir}/bin/hcutop %{buildroot}%{_bindir}/hcutop
install -Dpm0644 docs/hcutop.1 %{buildroot}%{_mandir}/man1/hcutop.1

%check
export GOTOOLCHAIN=local GOPROXY=off
export GOMODCACHE="%{gobuilddir}/pkg/mod"
export GOFLAGS="${GOFLAGS:+$GOFLAGS }-modcacherw"
%go_vendor_license_check -c %{S:2}
%if %{with check}
%gotest ./...
%{buildroot}%{_bindir}/hcutop --version | grep -Fx "hcutop %{version}"
%{buildroot}%{_bindir}/hcutop --demo -1 | grep -F 'K100_AI'
%endif

%files -f %{go_vendor_license_filelist}
%doc README.en.md
%{_bindir}/hcutop
%{_mandir}/man1/hcutop.1*

%changelog
* Thu Dec 31 2026 xujipm <3202911+xujipm@users.noreply.github.com> - 0.3.2-2
- Use a writable per-build module cache for unprivileged EL10 builds

* Thu Dec 31 2026 xujipm <3202911+xujipm@users.noreply.github.com> - 0.3.2-1
- Initial package
