package monitor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xujipm/hcutop/internal/model"
)

func put(t testing.TB, f, val string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(f), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(val), 0644); err != nil {
		t.Fatal(err)
	}
}

func tempRoots(t testing.TB) roots {
	root := t.TempDir()
	return roots{root + "/sys", root + "/proc", root + "/etc"}
}

func fakeDRM(t testing.TB, fs roots, id, bus, gpu int) string {
	t.Helper()
	d := fmt.Sprintf("%s/class/drm/card%d/device", fs.sys, id)
	put(t, d+"/uevent", fmt.Sprintf("DRIVER=hycu\nPCI_SLOT_NAME=0000:%02x:00.0\n", bus))
	for k, v := range map[string]string{
		"gpu_busy_percent": "50", "mem_info_vram_used": "34359738368", "mem_info_vram_total": "68719476736",
		"hwmon/hwmon2/temp1_input": "55600", "hwmon/hwmon2/temp2_input": "74100", "hwmon/hwmon2/power1_input": "125000000",
		"hwmon/hwmon2/power1_cap": "350000000", "hwmon/hwmon2/freq1_input": "1000000000",
	} {
		put(t, d+"/"+k, v)
	}
	n := fmt.Sprintf("%s/topology/nodes/%d/", fs.kfd(), id)
	put(t, n+"gpu_id", fmt.Sprint(gpu))
	put(t, n+"properties", fmt.Sprintf("domain 0\nlocation_id %d\n", bus<<8))
	return d
}

func fakeHost(t testing.TB, fs roots) {
	put(t, fs.etc+"/passwd", "worker:x:813:814::/nonexistent:/bin/false")
	put(t, fs.proc+"/stat", "cpu 30 10 0 60 0 0 0 0 0 0\n")
	put(t, fs.proc+"/uptime", "640.00 170.0\n")
	put(t, fs.proc+"/meminfo", "MemTotal: 8192 kB\nMemAvailable: 3072 kB\nSwapTotal: 0 kB\nSwapFree: 0 kB")
	put(t, fs.proc+"/loadavg", "1.0 2.0 3.0 1/2 42")
	put(t, fs.proc+"/321/stat", "321 (worker) job) R 194 1 2 3 4 5 6 7 8 9 10 20 0 0 0 0 1 0 4000 10 20")
	put(t, fs.proc+"/321/status", "Uid:\t813 813 813 813\nVmRSS:\t512 kB\n")
	put(t, fs.proc+"/321/cmdline", "binary\x00private-argument")
	put(t, fs.proc+"/194/stat", "194 (torchrun) S 1 1 2 3 4 5 6 7 8 9 10 20 0 0 0 0 1 0 3000 10 20")
}

func TestKernelAndHost(t *testing.T) {
	fs := tempRoots(t)
	fakeHost(t, fs)
	fakeDRM(t, fs, 2, 0x62, 567)
	d := fakeDRM(t, fs, 1, 0x88, 945)
	put(t, fs.sys+"/class/drm/card0/device/uevent", "DRIVER=ast")
	put(t, fs.sys+"/class/drm/card3/device/uevent", "DRIVER=amdgpu")
	put(t, fs.kfd()+"/proc/321/vram_567", "8388608")
	put(t, fs.kfd()+"/proc/321/vram_945", "2097152")
	put(t, fs.kfd()+"/proc/321/queues/7/gpuid", "945")
	put(t, fs.kfd()+"/proc/322/vram_567", "0")
	put(t, fs.kfd()+"/proc/323/queues/0/gpuid", "567")
	l, err := newLive(Options{Backend: "sysfs", Timeout: time.Second}, fs)
	if err != nil || l.Path() != "" {
		t.Fatalf("unexpected CLI %v %v", l, err)
	}
	put(t, fs.proc+"/stat", "cpu 40 10 0 100 0 0 0 0 0 0")
	snap, err := l.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Devices) != 2 || snap.IDSpace != "drm" || snap.Devices[0].ID != 1 {
		t.Fatal(snap.Devices)
	}
	dev := snap.Devices[0]
	if *dev.Power != 125 || *dev.Cap != 350 || *dev.Temp != 55.6 || *dev.Junction != 74.1 || *dev.SCLK != 1000 || *dev.Used != 32768 || *dev.Memory != 50 {
		t.Fatal(dev)
	}
	if len(snap.Processes) != 2 || snap.ProcSource != "kfd" || snap.Processes[1].VRAM != nil {
		t.Fatal(snap.Processes)
	}
	p := snap.Processes[0]
	if p.PID != 321 || p.Name != "worker) job" || p.User != "worker" || p.Command != "" || p.PPID != 194 || *p.RSS != 0.5 || *p.Age != 600 || p.CPU != nil {
		t.Fatalf("process = %+v", p)
	}
	if !slices.Equal(p.Devices, []int{1, 2}) || *p.VRAM != 10 || *p.LocalVRAM(1) != 2 || !p.Alloc[0].Queued || p.Alloc[1].Queued {
		t.Fatal(p)
	}
	if *snap.Host.CPU != 20 || *snap.Host.RAM != 5 || snap.Host.Load[2] != 3 || snap.Parents[0].Name != "torchrun" {
		t.Fatal(snap)
	}
	put(t, d+"/gpu_busy_percent", "N/A")
	snap, err = l.Read(t.Context())
	if err != nil || snap.Devices[0].Util != nil || model.Get(snap.Processes[0].CPU) != 0 {
		t.Fatal(snap, err)
	}
}

func TestTemperatureChannelLabels(t *testing.T) {
	fs := tempRoots(t)
	hw := fakeDRM(t, fs, 1, 0x34, 8) + "/hwmon/hwmon2/"
	put(t, hw+"temp1_label", "Junction")
	put(t, hw+"temp2_label", "edge")
	put(t, hw+"temp3_label", "board")
	put(t, hw+"temp3_input", "53333")
	put(t, hw+"temp4_label", "HBM")
	put(t, hw+"temp4_input", "67800")
	d := fs.discover(false)[0].sample("")
	if model.Get(d.Temp) != 74.1 || model.Get(d.Junction) != 55.6 || model.Get(d.MemTemp) != 67.8 || d.Core != nil {
		t.Fatal(d)
	}
}

func TestPCIMappingAndNoSteadyChild(t *testing.T) {
	fs := tempRoots(t)
	fakeDRM(t, fs, 1, 0x57, 131)
	fakeDRM(t, fs, 2, 0x66, 730)
	put(t, fs.kfd()+"/proc/7/vram_131", "524288")
	put(t, fs.kfd()+"/proc/7/queues/1/gpuid", "131")
	t.Setenv("CALL_LOG", fs.etc+"/log")
	put(t, fs.etc+"/log", "")
	bin := fs.etc + "/hy-smi"
	put(t, bin, `#!/bin/sh
echo "$*" >> "$CALL_LOG"
echo 'Driver Version: 6.3.31-V1.5.3'
echo 'HCU[0] : PCI Bus: 0000:66:00.0'
echo 'HCU[1] : PCI Bus: 0000:57:00.0'
echo 'HCU[1] : Card Series: K100_AI'
echo 'HCU[1] : VBIOS version: 1.2.3'
echo 'HCU[1] : SMC Firmware Version: 00.05.00.00'
`)
	if err := os.Chmod(bin, 0700); err != nil {
		t.Fatal(err)
	}
	l, err := newLive(Options{Backend: "auto", Path: bin, Timeout: 2 * time.Second}, fs)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		s, err := l.Read(t.Context())
		if err != nil || s.IDSpace != "hy-smi" || s.Devices[1].Name != "K100_AI" || s.Processes[0].Devices[0] != 1 || s.ProcSource != "kfd" {
			t.Fatal(s, err)
		}
		if s.System.Driver != "6.3.31-V1.5.3" || s.Devices[1].VBIOS != "1.2.3" || s.Devices[1].Firmware["SMC"] != "00.05.00.00" || s.Devices[0].VBIOS != "" {
			t.Fatal("metadata on wrong card", s)
		}
	}
	if log := text(fs.etc + "/log"); log != "--showbus --showproductname --showdriverversion --showvbios --showfwinfo\n--version" {
		t.Fatalf("unexpected repeated calls: %s", log)
	}
	if align(l.cards, []model.Device{{Bus: "0000:66:00.0"}, {Bus: "0000:66:00.0"}}) {
		t.Fatal("ambiguous PCI accepted")
	}
}

func TestProcessUnavailable(t *testing.T) {
	fs := tempRoots(t)
	fakeDRM(t, fs, 1, 0x57, 131)
	l, _ := newLive(Options{Backend: "sysfs", Timeout: time.Second}, fs)
	s, err := l.Read(t.Context())
	if err != nil || s.ProcKnown() || len(s.Warnings) == 0 {
		t.Fatal(s, err)
	}
	l.opts.NoProcesses = true
	s, err = l.Read(t.Context())
	if err != nil || s.ProcSource != "disabled" || len(s.Warnings) != 0 {
		t.Fatal(s, err)
	}
}

func TestCmdlineOptInAndPIDReuse(t *testing.T) {
	fs := tempRoots(t)
	fakeHost(t, fs)
	h := fs.newHost(true)
	s := model.Snapshot{Processes: []model.Process{{PID: 321}}}
	h.enrich(t.Context(), &s)
	if s.Processes[0].Command != "binary private-argument" {
		t.Fatal(s)
	}
	put(t, fs.proc+"/321/stat", strings.Replace(text(fs.proc+"/321/stat"), "4000", "5000", 1))
	s.Processes = []model.Process{{PID: 321}}
	h.enrich(t.Context(), &s)
	if s.Processes[0].CPU != nil {
		t.Fatal("PID reuse contaminated delta")
	}
}

func BenchmarkKernel8Cards(b *testing.B) {
	fs := tempRoots(b)
	fakeHost(b, fs)
	for i := 1; i <= 8; i++ {
		fakeDRM(b, fs, i, i*7, i*29)
		put(b, fmt.Sprintf("%s/proc/%d/vram_%d", fs.kfd(), 320+i, i*29), "2097152")
	}
	l, _ := newLive(Options{Backend: "sysfs", Timeout: time.Second}, fs)
	for b.Loop() {
		s, err := l.Read(context.Background())
		if err != nil || len(s.Processes) != 8 {
			b.Fatalf("invalid sample: %v", err)
		}
	}
}

func TestSuspendSkipsVendorAndSensors(t *testing.T) {
	fs := tempRoots(t)
	d := fakeDRM(t, fs, 1, 0x23, 721)
	bin := fs.etc + "/hy-smi"
	put(t, bin, "#!/bin/sh\necho called > \"$CALL_LOG\"\necho 'HCU[0] : PCI Bus: 0000:23:00.0'\necho 'Driver Version: 6.3.1'\n")
	if err := os.Chmod(bin, 0700); err != nil {
		t.Fatal(err)
	}
	log := fs.etc + "/log"
	t.Setenv("CALL_LOG", log)
	l, err := newLive(Options{Backend: "auto", Path: bin, NoProcesses: true, Timeout: 5 * time.Second}, fs)
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"suspending", "suspended", "resuming", "error"} {
		put(t, d+"/power/runtime_status", state)
		s, err := l.Read(t.Context())
		if err != nil || s.Devices[0].Runtime != state || s.Devices[0].Measured() {
			t.Fatal(state, s, err)
		}
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Fatal("vendor tool ran on suspended card")
	}
	put(t, d+"/power/runtime_status", "active")
	s, err := l.Read(t.Context())
	if err != nil || s.IDSpace != "hy-smi" || s.Devices[0].ID != 0 || !s.Devices[0].Complete() || text(log) != "called" {
		t.Fatal(s, err)
	}
}
