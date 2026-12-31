# 安装、升级和卸载 hcutop

[项目首页](../README.md) · [复制安装命令](https://xujipm.github.io/hcutop/) · [离线下载](https://github.com/xujipm/hcutop/releases/latest)

用 `uname -m` 查看**主机 CPU 架构**。下列方式均支持 Linux `x86_64` 和 `aarch64`。选择一种即可。yum、apt 和 pip 使用 GitHub Pages 上的项目源。`xujipm.github.io/hcutop/` 会跳转至 `xuji.me/hcutop/`，内网出口需允许这两个 HTTPS 域名。

所有包都包含同一架构对应的静态程序，不启动服务，不安装或更改显卡驱动。只有系统级安装需要管理员权限。日常监控建议用普通用户。

## yum / dnf

### 首次配置项目源

若 `yum install hcutop` 提示 `No match for argument: hcutop`，用 `yum repolist --enabled | grep -i hcutop` 检查本机启用的仓库。若没有结果且没有手动管理的同名仓库，先在空目录以 root 执行以下命令。普通用户可用 `sudo -i` 进入管理员会话。适用于使用 DNF 的系统。

```sh
pkg=hcutop-release-1-1.noarch.rpm
curl -fsSL --proto '=https' --proto-redir '=https' "https://xujipm.github.io/hcutop/yum/$pkg" -o "$pkg" &&
echo "eba5e80f36d1e5ede9f862893ad79c44820a0d45985b1e8868ea7e276684b790  $pkg" | sha256sum -c - &&
yum -y --disablerepo='*' install "./$pkg" &&
yum -y --disablerepo='*' --enablerepo=hcutop --refresh install hcutop &&
/usr/bin/hcutop --version
```

`hcutop-release` 只安装源文件、公钥和许可证，无安装脚本。首个 RPM 的 SHA-256 由上述命令固定，之后 yum 校验元数据和软件包签名。若系统要求预先导入本地包签名密钥，可使用下方手动配置方式。已经安装好配置包时，直接执行第二条 yum 命令即可。

若仓库已经有记录却找不到包，请执行 `yum repolist --all | grep -i hcutop`、`uname -m` 和 `yum --disablerepo='*' --enablerepo=hcutop --refresh list --showduplicates hcutop`。如果提示源不存在，先检查 `/etc/yum.repos.d/hcutop.repo`。若提示域名、TLS 或网络错误，先核对出口访问权限，也可以用离线包。若配置文件被管理员修改过，检查 `.rpmnew` 后再决定是否采用新配置。

### 手动配置公钥和源

适用于支持仓库签名校验的 yum / dnf。先进入一个可写的空目录。已经是 root 时去掉命令中的 `sudo`。首次安装时核对导入公钥的完整指纹。

```sh
base=https://xujipm.github.io/hcutop
curl -fsSL "$base/key.asc" -o hcutop.asc &&
curl -fsSL "$base/hcutop.repo" -o hcutop.repo &&
echo '25478a948ed729a76d55afce68be3eeee475a5f35b32f22f7538d8dd863fda8c  hcutop.asc' | sha256sum -c - &&
echo 'e8a1ca56a8219cbbcbb9a4c2ab808ee4df13e9de4682be15353e17caa46a8d47  hcutop.repo' | sha256sum -c - &&
sudo install -Dm644 hcutop.asc /etc/pki/rpm-gpg/RPM-GPG-KEY-hcutop &&
sudo install -Dm644 hcutop.repo /etc/yum.repos.d/hcutop.repo &&
sudo yum -y --disablerepo='*' --enablerepo=hcutop --refresh install hcutop
```

更新可用 `sudo yum update hcutop`。使用 dnf 的系统把命令中的 `yum` 换成 `dnf`。若刚发布的版本尚未出现，可执行 `sudo dnf --refresh upgrade hcutop`。配置只选择 `hcutop` 包，开启 RPM 包签名和仓库元数据签名校验。请保留两项校验。

卸载用 `sudo yum remove hcutop`。通过配置包启用的源可用 `sudo yum --disablerepo='*' remove hcutop-release` 单独卸载，已安装的监控程序会保留。若是手动配置的源，停止使用时可移除 `/etc/yum.repos.d/hcutop.repo` 和 `/etc/pki/rpm-gpg/RPM-GPG-KEY-hcutop`。已导入 RPM 数据库的公钥由系统单独管理。

## apt

适用于支持 `signed-by` 和 ASCII 公钥的 Debian / Ubuntu 系统。先进入一个可写的空目录。已经是 root 时去掉 `sudo`。

```sh
base=https://xujipm.github.io/hcutop
curl -fsSL "$base/key.asc" -o hcutop.asc &&
curl -fsSL "$base/hcutop.list" -o hcutop.list &&
echo '25478a948ed729a76d55afce68be3eeee475a5f35b32f22f7538d8dd863fda8c  hcutop.asc' | sha256sum -c - &&
echo '4de9e0947e5fbbbc10956f456d16ea4fd109e8e2e0af35eeee21460b18d1697e  hcutop.list' | sha256sum -c - &&
sudo install -Dm644 hcutop.asc /etc/apt/keyrings/hcutop.asc &&
sudo install -Dm644 hcutop.list /etc/apt/sources.list.d/hcutop.list &&
sudo apt update && sudo apt install hcutop
```

更新用 `sudo apt update && sudo apt install --only-upgrade hcutop`。APT 用此源专属公钥校验签名索引，再通过索引中的哈希校验软件包。不要关闭签名校验。

卸载用 `sudo apt remove hcutop`。停止使用源时可移除 `/etc/apt/sources.list.d/hcutop.list` 和 `/etc/apt/keyrings/hcutop.asc`，再执行 `sudo apt update`。

## pip

在已有的 Python 3 虚拟环境中直接运行安装命令。新建环境时需要系统提供 `venv` 和 pip。指定项目索引只对这条命令生效。本项目未发布至 PyPI。

```sh
python3 -m venv "$HOME/.venvs/hcutop"
. "$HOME/.venvs/hcutop/bin/activate"
python3 -m pip install --upgrade --index-url https://xujipm.github.io/hcutop/simple/ hcutop
hcutop --version
```

更新时在同一虚拟环境中重复 `python3 -m pip install --upgrade --index-url https://xujipm.github.io/hcutop/simple/ hcutop`。卸载用 `python3 -m pip uninstall hcutop`。无需激活环境也可直接运行 `"$HOME/.venvs/hcutop/bin/hcutop"`。wheel 包内含原生可执行文件，启动监控时无需 Python 解释器。[项目索引](https://xujipm.github.io/hcutop/simple/hcutop/)提供每个 wheel 的 SHA-256。

## 检查安装与命令路径

```sh
type -a hcutop
hcutop --version
hcutop --demo --lang zh
```

在演示模式下，依次按 `空格`、`j`、`空格`、`v` 对照两个任务。按 `q` 退出。确认后可运行 `hcutop --backend sysfs --no-processes -1` 做一次只读检查。见[实机验收](validation.md#实机验收)。

- yum 和 apt 安装到 `/usr/bin/hcutop`。如果之前手动安装到 `$HOME/.local/bin`，先执行 `/usr/bin/hcutop --version` 对比。Bash 可用 `hash -r` 清空命令缓存。若旧目录排在前面，仍需调整 `PATH`，或备份旧文件后再移走旧副本。
- 直接下载的二进制文件可在当前目录用 `./hcutop` 启动。安装到个人目录后，执行 `export PATH="$HOME/.local/bin:$PATH"`，需长期生效时将这行写入对应的 shell 启动文件。
- 若服务器不能联网，请采用[单文件或离线安装](../README.md#单文件或离线安装)。无需打开外网访问权限。

## 核对公钥

yum 和 apt 公钥指纹为 `A56C 6BB2 5694 80FF 94C4 EFAF 58AD 9C37 C50F 5D99`。可将 `gpg --show-keys --fingerprint hcutop.asc` 的输出与[源码中的公钥](../packaging/key.asc)核对。若 TLS、SHA-256 或签名检查失败，请先核对下载内容与网络代理，勿跳过校验。
