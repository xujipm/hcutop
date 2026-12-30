// Package monitor gathers a read-only view of the HCU and host. All paths
// are fixed kernel interfaces or the explicitly selected CLI binary.
package monitor

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/xujipm/hcutop/internal/model"
	"github.com/xujipm/hcutop/internal/smi"
)

type roots struct{ sys, proc, etc string }

func readLimit(file string, n int64) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, n))
	return strings.TrimSpace(string(b)), err
}

func text(file string) string { s, _ := readLimit(file, 4096); return s }
func integer(s string) (int, bool) {
	n, err := strconv.ParseUint(s, 10, 31)
	return int(n), err == nil
}

func fields(s, sep string) map[string]string {
	r := map[string]string{}
	for line := range strings.SplitSeq(s, "\n") {
		k, v, ok := strings.Cut(line, sep)
		if ok {
			r[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return r
}

type drmDevice struct {
	base, hw, driver    string
	vbios, firmware     string
	inspected, ready    bool
	id                  int
	render              int
	bus, name, deviceID string
	gpuID               int
	tempFiles           [4]string
}

// virtual VGA on card0 and non-Hygon render objects must never appear as
// accelerators. Use identifiers from DRM, not arbitrary PCI bridges.
func (fs roots) discover(guardOnly bool) []drmDevice {
	dir := filepath.Join(fs.sys, "class/drm")
	nodes, _ := os.ReadDir(dir)
	var devices []drmDevice
	for _, node := range nodes {
		name := node.Name()
		if !strings.HasPrefix(name, "card") {
			continue
		}
		id, ok := integer(strings.TrimPrefix(name, "card"))
		if !ok {
			continue
		}
		dev := filepath.Join(dir, name, "device")
		uevent := fields(text(dev+"/uevent"), "=")
		driver := uevent["DRIVER"]
		if path, err := os.Readlink(dev + "/driver"); err == nil {
			driver = filepath.Base(path)
		}
		vendor := strings.ToLower(text(dev + "/vendor"))
		if driver != "hycu" && driver != "hydcu" && vendor != "0x1d94" {
			continue
		}
		bus := smi.Bus(uevent["PCI_SLOT_NAME"])
		if bus == "" {
			if p, err := os.Readlink(dev); err == nil {
				bus = smi.Bus(filepath.Base(p))
			}
		}
		d := drmDevice{base: dev, id: id, bus: bus, driver: driver, deviceID: model.Clean(text(dev+"/device"), 32), render: -1}
		if !guardOnly && d.skipReason() == "" {
			d.prepareSensors()
		}
		entries, _ := os.ReadDir(dev + "/drm")
		for _, e := range entries {
			if suffix, ok := strings.CutPrefix(e.Name(), "renderD"); ok {
				if n, ok := integer(suffix); ok {
					d.render = n
					break
				}
			}
		}
		devices = append(devices, d)
	}
	slices.SortFunc(devices, func(a, b drmDevice) int { return a.id - b.id })
	return devices
}

// A suspended card exposes enough PCI identity to exclude it. Defer
// probing the product name and sensor channels until it becomes active.
func (d *drmDevice) prepareSensors() {
	d.ready = true
	dev := d.base
	d.name = model.Clean(text(dev+"/product_name"), 80)
	hwmons, _ := os.ReadDir(dev + "/hwmon")
	for _, h := range hwmons {
		if !strings.HasPrefix(h.Name(), "hwmon") {
			continue
		}
		hw := filepath.Join(dev, "hwmon", h.Name())
		if d.hw == "" {
			d.hw = hw
		}
		if hname := text(hw + "/name"); hname == "hycu" || hname == "hydcu" {
			d.hw = hw
			break
		}
	}
	if d.hw != "" {
		d.tempFiles = sensorFiles(d.hw)
	}
}

func (fs roots) kfd() string { return filepath.Join(fs.sys, "class/kfd/kfd") }
func (fs roots) mapKFD(cards []drmDevice) {
	dir := fs.kfd() + "/topology/nodes"
	nodes, _ := os.ReadDir(dir)
	for _, n := range nodes {
		root := filepath.Join(dir, n.Name())
		gpu, ok := integer(text(root + "/gpu_id"))
		if !ok || gpu == 0 {
			continue
		}
		props := fields(text(root+"/properties"), " ")
		loc, locOK := integer(props["location_id"])
		domain, domainOK := integer(props["domain"])
		minor, minorOK := integer(props["drm_render_minor"])
		bdf := ""
		if locOK && domainOK && loc <= 65535 && domain <= 65535 {
			bdf = fmt.Sprintf("%04x:%02x:%02x.%x", domain, loc>>8, (loc>>3)&31, loc&7)
		}
		for i, d := range cards {
			sameBus := bdf != "" && d.bus == bdf
			sameMinor := minorOK && d.render == minor
			// A BDF mismatch takes precedence over a reused render minor.
			if sameBus || (sameMinor && (d.bus == "" || bdf == "")) {
				cards[i].gpuID = gpu
				break
			}
		}
	}
}

// Only accept a one-to-one mapping. Never assume DRM cardN == hy-smi N
// (servers frequently also have a BMC display adapter).
func align(cards []drmDevice, identities []model.Device) bool {
	if len(cards) == 0 || len(cards) != len(identities) {
		return false
	}
	byBus := map[string]model.Device{}
	for _, d := range identities {
		if d.Bus != "" {
			byBus[d.Bus] = d
		}
	}
	if len(byBus) != len(cards) {
		return false
	}
	seen := map[string]bool{}
	for _, c := range cards {
		if _, ok := byBus[c.bus]; !ok || seen[c.bus] {
			return false
		}
		seen[c.bus] = true
	}
	for i := range cards {
		c := &cards[i]
		d := byBus[c.bus]
		c.id = d.ID
		if d.Name != "" && d.Name != "Hygon" {
			c.name = d.Name
		}
	}
	return true
}

// Drivers may number the temperature channels differently. Only assume the
// conventional order for unlabeled channels. A known label takes priority.
func sensorFiles(hw string) [4]string {
	var paths [4]string
	for i := range paths {
		base := hw + "/temp" + strconv.Itoa(i+1)
		index := i
		switch strings.ToLower(text(base + "_label")) {
		case "edge", "gpu", "hcu", "dcu", "die":
			index = 0
		case "junction", "hotspot", "hot spot":
			index = 1
		case "mem", "memory", "vram", "hbm":
			index = 2
		case "core":
			index = 3
		case "":
			if paths[index] != "" {
				continue
			}
		default:
			continue
		}
		paths[index] = base + "_input"
	}
	return paths
}

func scaled(file string, scale float64) model.Value {
	if file == "" {
		return nil
	}
	n, err := strconv.ParseFloat(text(file), 64)
	if err != nil {
		return nil
	}
	return model.Num(n / scale)
}

// Avoid sensor reads and global management queries when Linux explicitly
// reports runtime suspension or a transition. State changes can race a read.
func (c drmDevice) skipReason() string {
	switch state := text(c.base + "/power/runtime_status"); state {
	case "suspended", "suspending", "resuming", "error":
		return state
	}
	return ""
}

func (c drmDevice) sample(skip string) model.Device {
	d := model.Device{ID: c.id, Bus: c.bus, Name: c.name, DeviceID: c.deviceID}
	if skip != "" {
		d.Runtime = skip
		d.Normalize()
		return d
	}
	d.Util = scaled(c.base+"/gpu_busy_percent", 1)
	if model.Get(d.Util) > 100 {
		d.Util = nil
	}
	d.Used = scaled(c.base+"/mem_info_vram_used", model.MiB)
	d.Total = scaled(c.base+"/mem_info_vram_total", model.MiB)
	if c.hw != "" {
		d.Temp = scaled(c.tempFiles[0], 1e3)
		d.Junction = scaled(c.tempFiles[1], 1e3)
		d.MemTemp = scaled(c.tempFiles[2], 1e3)
		d.Core = scaled(c.tempFiles[3], 1e3)
		d.Power = scaled(c.hw+"/power1_average", 1e6)
		if d.Power == nil {
			d.Power = scaled(c.hw+"/power1_input", 1e6)
		}
		d.Cap = scaled(c.hw+"/power1_cap", 1e6)
		d.SCLK = scaled(c.hw+"/freq1_input", 1e6)
		d.MCLK = scaled(c.hw+"/freq2_input", 1e6)
	}
	d.Normalize()
	return d
}
