package monitor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xujipm/hcutop/internal/model"
)

func isolatedRoots(t *testing.T) roots {
	t.Helper()
	for _, product := range []string{"DTK", "HYHAL"} {
		for _, suffix := range []string{"_HOME", "_ROOT", "_VERSION"} {
			t.Setenv(product+suffix, "")
		}
	}
	return tempRoots(t)
}

func TestPlatformVersions(t *testing.T) {
	fs := isolatedRoots(t)
	root := filepath.Dir(fs.etc)
	put(t, fs.proc+"/sys/kernel/osrelease", "5.10.0-182.0.0.95.oe2203sp3.x86_64\n")
	put(t, fs.etc+"/os-release", "NAME=\"ignored\"\nPRETTY_NAME=\"openEuler 22.03 LTS-SP3\"\n")
	put(t, fs.sys+"/module/hydcu/version", "6.3.31-V1.5.3.beta")
	put(t, root+"/opt/dtk-25.04.2/.dtk_version", "DTK-25.04.2\nextra build metadata\n")
	put(t, root+"/opt/dtk-25.04.2/.info/version", "6.3.1")
	put(t, root+"/opt/dtk-26.04.1/.dtk_version", "DTK-26.04.1")
	put(t, root+"/opt/hyhal-1.3.2/bin/hy-smi", "")
	for name, target := range map[string]string{"dtk": "dtk-25.04.2", "hyhal": "hyhal-1.3.2"} {
		if err := os.Symlink(target, root+"/opt/"+name); err != nil {
			t.Fatal(err)
		}
	}
	info := fs.systemInfo("")
	if info.OS != "openEuler 22.03 LTS-SP3" || info.Kernel != "5.10.0-182.0.0.95.oe2203sp3.x86_64" || info.Driver != "6.3.31-V1.5.3.beta" || info.DTK != "25.04.2" || info.HYHAL != "1.3.2" {
		t.Fatal(info)
	}
	if info.HYHALSource != "hyhal directory" || info.DTKSource != "dtk/.dtk_version" || info.DriverSource != "/sys/module/hydcu/version" {
		t.Fatal(info)
	}
	t.Setenv("DTK_HOME", root+"/opt/dtk-26.04.1")
	t.Setenv("HYHAL_VERSION", "HYHAL_VERSION='2.1.1'")
	info = fs.systemInfo("")
	if info.DTK != "26.04.1" || info.HYHAL != "2.1.1" || info.HYHALSource != "HYHAL_VERSION" {
		t.Fatal(info)
	}
}

func TestMissingAndAlternateMetadata(t *testing.T) {
	fs := isolatedRoots(t)
	root := filepath.Dir(fs.etc)
	put(t, root+"/usr/lib/os-release", "NAME='Example Linux'\nVERSION_ID=\"9.0\"")
	put(t, root+"/opt/dtk/.info/version-dev", "7.6.5")
	put(t, root+"/opt/dtk/.info/version-libs", "7.6.5")
	put(t, root+"/opt/dtk-30.1/.dtk_version", "30.1")
	put(t, root+"/opt/hyhal/version", "HIP version: 6.3.99")
	t.Setenv("HYHAL_VERSION", "missing")
	t.Setenv("DTK_HOME", "relative")
	info := fs.systemInfo("")
	if info.OS != "Example Linux 9.0" || info.Kernel != "" || info.Driver != "" || info.DTK != "" || info.HYHAL != "" || info.SMI != "" {
		t.Fatal(info)
	}
	put(t, root+"/opt/dtk/.info/version", "25.04.2\n")
	put(t, root+"/opt/hyhal/.hyhal_version", "HYHAL-2.3.4")
	info = fs.systemInfo("")
	if info.DTK != "25.04.2" || info.HYHAL != "2.3.4" {
		t.Fatal(info)
	}
}

func TestSysfsOnlyAndCached(t *testing.T) {
	fs := isolatedRoots(t)
	root := filepath.Dir(fs.etc)
	dev := fakeDRM(t, fs, 1, 34, 45)
	put(t, fs.sys+"/module/hycu/version", "6.3.28-V1.3.0b")
	put(t, dev+"/vbios_version", "6.312.000000A.000001")
	put(t, dev+"/firmware_version", "00.05.00.00")
	put(t, dev+"/product_name", "K100_AI")
	put(t, root+"/opt/dtk/.dtk_version", "DTK-25.04.2")
	l, err := newLive(Options{Backend: "sysfs", NoProcesses: true, Timeout: time.Second}, fs)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		s, err := l.Read(t.Context())
		if err != nil || l.Path() != "" || s.System.Driver != "6.3.28-V1.3.0b" || s.System.SMI != "" || s.System.DTK != "25.04.2" || s.Devices[0].Name != "K100_AI" || s.Devices[0].VBIOS != "6.312.000000A.000001" || s.Devices[0].FirmwareText() != "00.05.00.00" {
			t.Fatal(s, err)
		}
		put(t, dev+"/vbios_version", "2.3.4")
		put(t, dev+"/firmware_version", "1.2.3")
		put(t, root+"/opt/dtk/.dtk_version", "25.04.3")
	}
}

func stubSMI(t *testing.T, fs roots, body string) string {
	t.Helper()
	t.Setenv("TEST_LOG", fs.etc+"/calls")
	bin := fs.etc + "/hy-smi"
	put(t, bin, "#!/bin/sh\necho \"$*\" >> \"$TEST_LOG\"\n"+body+"\n")
	if err := os.Chmod(bin, 0700); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestVendorMetadataOnce(t *testing.T) {
	fs := isolatedRoots(t)
	bin := stubSMI(t, fs, `case "$*" in
 --version) echo 'Version 1.19.0 (build)' ;;
 --showbus*) echo 'Driver Version: 6.3.31-V1.5.3'
 echo 'HCU[2] : Card Series: BW101'
 echo 'HCU[2] : PCI Bus: 0000:43:00.0'
 echo 'HCU[2] : VBIOS version: 1.2.3'
 echo 'HCU[2] : MEC Firmware Version: 22'
 echo 'HCU[6] : Card Series: K100_AI'
 echo 'HCU[6] : VBIOS version: 3.2.1'
 echo 'HCU[6] : PCI Bus: 0000:a8:00.0';;
 --showuse*) echo '{"system":{"DTK Version":"25.04.2","HYHAL Version":"2.3.4"},"card2":{"HCU use (%)":37,"PCI Bus":"0000:43:00.0"},"card6":{"HCU use (%)":0,"PCI Bus":"0000:a8:00.0"}}';;
 *) exit 9 ;;
esac`)
	l, err := newLive(Options{Backend: "hy-smi", Path: bin, NoProcesses: true, Timeout: 3 * time.Second}, fs)
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		s, err := l.Read(t.Context())
		if err != nil || s.System.SMI != "1.19.0" || s.System.Driver != "6.3.31-V1.5.3" || s.System.DTK != "25.04.2" || s.System.HYHAL != "2.3.4" || len(s.Devices) != 2 || s.Devices[0].Name != "BW101" || s.Devices[0].VBIOS != "1.2.3" || s.Devices[0].Firmware["MEC"] != "22" || s.Devices[1].VBIOS != "3.2.1" {
			t.Fatal(s, err)
		}
		// Mutating a returned snapshot must not poison cached data.
		s.Devices[0].Firmware["MEC"] = "24"
	}
	log := text(fs.etc + "/calls")
	if strings.Count(log, "--showfwinfo") != 1 || strings.Count(log, "--version") != 1 || strings.Count(log, "--showuse") != 4 || strings.Contains(log, "--showpids") {
		t.Fatal(log)
	}
}

func TestVersionMapping(t *testing.T) {
	d := model.Device{ID: 1, Bus: "0000:33:00.0"}
	match := model.Device{ID: 0, Bus: d.Bus}
	conflict := model.Device{ID: 1, Bus: "0000:55:00.0"}
	if identity(d, []model.Device{match, conflict}, false) == nil || identity(d, []model.Device{conflict}, true) != nil || identity(d, []model.Device{match, match}, false) != nil {
		t.Fatal("unsafe PCI match")
	}
	d.Bus = ""
	if identity(d, []model.Device{conflict}, false) != nil || identity(d, []model.Device{conflict}, true) == nil {
		t.Fatal("cross-source ID match")
	}
}

func TestForcedVendorHonorsSuspend(t *testing.T) {
	fs := isolatedRoots(t)
	dev := fakeDRM(t, fs, 1, 54, 82)
	put(t, dev+"/power/runtime_status", "suspended")
	put(t, dev+"/vbios_version", "8.1")
	bin := stubSMI(t, fs, "exit 1")
	l, err := newLive(Options{Backend: "hy-smi", Path: bin, NoProcesses: true, Timeout: time.Second}, fs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = l.Read(t.Context()); err == nil || !strings.Contains(err.Error(), "suspended") {
		t.Fatal(err)
	}
	if _, err := os.Stat(fs.etc + "/calls"); !os.IsNotExist(err) {
		t.Fatal("queried suspended card")
	}
}

func TestMetadataTimeoutKeepsMeasurements(t *testing.T) {
	fs := isolatedRoots(t)
	fakeDRM(t, fs, 1, 33, 12)
	bin := stubSMI(t, fs, "exec sleep 10")
	l, err := newLive(Options{Backend: "auto", Path: bin, NoProcesses: true, Timeout: time.Second}, fs)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for range 3 {
		s, err := l.Read(t.Context())
		if err != nil || !s.Devices[0].Complete() || s.System.SMI != "" || s.Source != "sysfs" {
			t.Fatal(s, err)
		}
	}
	log := text(fs.etc + "/calls")
	if time.Since(start) > 2*time.Second || !strings.Contains(log, "--showfwinfo") || strings.Count(log, "\n") != 0 {
		t.Fatal("unbounded retries", log)
	}
}

func TestMetricsOnlySkipsVersionCommands(t *testing.T) {
	fs := isolatedRoots(t)
	fakeDRM(t, fs, 1, 0x52, 18)
	bin := stubSMI(t, fs, `echo 'HCU[0] : PCI Bus: 0000:52:00.0'`)
	l, err := newLive(Options{Backend: "auto", Path: bin, SkipVersions: true, NoProcesses: true, Timeout: time.Second}, fs)
	if err != nil {
		t.Fatal(err)
	}
	s, err := l.Read(t.Context())
	if err != nil || s.IDSpace != "hy-smi" || text(fs.etc+"/calls") != "--showbus --showproductname" {
		t.Fatal(s, err)
	}
}
