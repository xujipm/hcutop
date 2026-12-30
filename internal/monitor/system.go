package monitor

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/xujipm/hcutop/internal/model"
)

// Never source an installation script or run a compiler, package manager,
// uname, modinfo or a compute runtime just to discover a version.
func (fs roots) systemInfo(bin string) model.SystemInfo {
	root := filepath.Dir(fs.etc)
	s := model.SystemInfo{Kernel: text(fs.proc + "/sys/kernel/osrelease")}
	for _, path := range []string{fs.etc + "/os-release", filepath.Join(root, "usr/lib/os-release")} {
		release, _ := readLimit(path, 16<<10)
		parts := fields(release, "=")
		value := func(k string) string { return strings.Trim(parts[k], "\"'") }
		s.OS = cmp.Or(value("PRETTY_NAME"), strings.TrimSpace(value("NAME")+" "+value("VERSION_ID")))
		if s.OS != "" {
			break
		}
	}
	for _, driver := range []string{"hycu", "hydcu"} {
		if v := versionToken(text(fs.sys + "/module/" + driver + "/version")); v != "" {
			if s.Driver != "" && v != s.Driver {
				// No single system-wide driver if both modules differ.
				s.Driver, s.DriverSource = "", ""
				break
			}
			s.Driver, s.DriverSource = v, "/sys/module/"+driver+"/version"
		}
	}
	s.DTK, s.DTKSource = installation(root, bin, "dtk")
	s.HYHAL, s.HYHALSource = installation(root, bin, "hyhal")
	return s
}

var versionPattern = regexp.MustCompile(`^[vV]?([0-9]+(?:\.[0-9]+)+[a-zA-Z0-9.+_~-]*)$`)

func versionToken(raw string) string {
	words := strings.Fields(raw)
	if len(words) > 0 {
		if m := versionPattern.FindStringSubmatch(strings.Trim(words[0], "\"'")); m != nil {
			return model.Clean(m[1], 128)
		}
	}
	return ""
}

func productVersion(product, raw string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(raw), "\n")
	line = strings.Trim(line, "\"'")
	name := strings.ToLower(line)
	for _, prefix := range []string{product + "_version", product + " version", product} {
		if strings.HasPrefix(name, prefix) {
			line = strings.TrimLeft(line[len(prefix):], " \t:=-_")
			break
		}
	}
	return versionToken(line)
}

// Only consider configured or active installations. A higher version in an
// unrelated /opt subdirectory says nothing about the running environment.
func installation(root, bin, product string) (string, string) {
	prefix := strings.ToUpper(product)
	var dirs []string
	for _, key := range []string{prefix + "_HOME", prefix + "_ROOT"} {
		if path := os.Getenv(key); filepath.IsAbs(path) {
			dirs = append(dirs, filepath.Clean(path))
		}
	}
	if v := productVersion(product, os.Getenv(prefix+"_VERSION")); v != "" {
		return v, prefix + "_VERSION"
	}
	if path, err := filepath.EvalSymlinks(bin); bin != "" && err == nil {
		dir := filepath.Dir(filepath.Dir(path))
		base := strings.ToLower(filepath.Base(dir))
		if base == product || base == "."+product || strings.HasPrefix(base, product+"-") {
			dirs = append(dirs, dir)
		}
	}
	dirs = append(dirs, filepath.Join(root, "opt", product), filepath.Join(root, "usr/local", product))
	for _, dir := range slices.Compact(dirs) {
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil || !filepath.IsAbs(resolved) {
			continue
		}
		for _, rel := range []string{"." + product + "_version", ".info/" + product + "_version", ".info/version", "VERSION", "version", "version.txt"} {
			path := filepath.Join(resolved, rel)
			st, err := os.Lstat(path)
			if err != nil || !st.Mode().IsRegular() {
				continue
			}
			line, _ := readLimit(path, 1024)
			if v := productVersion(product, line); v != "" {
				return v, product + "/" + rel
			}
		}
		base := filepath.Base(resolved)
		if strings.HasPrefix(strings.ToLower(base), product+"-") {
			if v := productVersion(product, base); v != "" {
				return v, product + " directory"
			}
		}
	}
	return "", ""
}

func (l *Live) awake() bool {
	return !slices.ContainsFunc(l.cards, func(d drmDevice) bool { return d.skipReason() != "" })
}

// Get PCI identity and firmware together. The inner limit protects a
// working sysfs display even if the optional management tool stalls.
func (l *Live) identify(ctx context.Context) error {
	if !l.awake() {
		l.retryProbe = time.Now()
		return nil
	}
	l.inspected = true
	probe, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cards, err := l.cli.Identify(probe, !l.opts.SkipVersions)
	l.inventory = cards
	if err == nil && !l.opts.SkipVersions && l.platform.Driver == "" && l.cli.System.Driver == "" &&
		!slices.ContainsFunc(cards, func(d model.Device) bool { return d.Driver != "" }) && l.awake() {
		l.cli.Driver(probe)
	}
	if probe.Err() != nil {
		l.checkedSMI = true // no additional version probes after a timeout
	}
	return err
}

// A card number can be reused. Match by unique PCI address across sources.
// For SMI-to-SMI only, a common index is usable when one query omits PCI.
func identity(d model.Device, cards []model.Device, sameSpace bool) *model.Device {
	var match *model.Device
	for i := range cards {
		c := &cards[i]
		if c.DeviceID != "" && d.DeviceID != "" && !strings.EqualFold(c.DeviceID, d.DeviceID) {
			continue
		}
		if d.Bus != "" && c.Bus != "" {
			if d.Bus != c.Bus {
				continue
			}
		} else if !sameSpace || d.ID != c.ID {
			continue
		}
		if match != nil {
			return nil
		}
		match = c
	}
	return match
}

func (l *Live) versions(ctx context.Context, s *model.Snapshot) {
	if l.opts.SkipVersions {
		return
	}
	s.System = l.platform
	if l.cli != nil {
		// A global SMI invocation can touch every card. Only sample when
		// the normal path chose SMI and none of the visible cards sleeps.
		if s.Source == "hy-smi" && !l.inspected && ctx.Err() == nil {
			_ = l.identify(ctx)
		}
		if l.inspected && !l.checkedSMI && ctx.Err() == nil && l.awake() {
			l.checkedSMI = true
			probe, cancel := context.WithTimeout(ctx, time.Second)
			l.cli.Version(probe)
			cancel()
		}
		s.System.Fill(l.cli.System)
	}
	seen := make(map[string]int, len(s.Devices))
	for _, d := range s.Devices {
		if d.Bus != "" {
			seen[d.Bus]++
		}
	}
	for i := range s.Devices {
		d := &s.Devices[i]
		if meta := identity(*d, l.inventory, s.Source == "hy-smi"); meta != nil && seen[d.Bus] <= 1 {
			d.Bus = cmp.Or(d.Bus, meta.Bus)
			d.DeviceID = cmp.Or(d.DeviceID, meta.DeviceID)
			if d.Name == "" || d.Name == "Hygon" {
				d.Name = meta.Name
			}
			d.VBIOS = cmp.Or(d.VBIOS, meta.VBIOS)
			d.Driver = cmp.Or(d.Driver, meta.Driver)
			if len(d.Firmware) == 0 {
				d.Firmware = meta.Firmware
			} else {
				for component, v := range meta.Firmware {
					if d.Firmware[component] == "" {
						d.AddFirmware(component, v)
					}
				}
			}
		}
		if s.Source == "sysfs" && d.Runtime == "" {
			c := &l.cards[i] // same order until Snapshot.Normalize
			if !c.inspected && c.skipReason() == "" {
				c.inspected = true
				if d.VBIOS == "" {
					c.vbios = model.Clean(text(c.base+"/vbios_version"), 128)
				}
				if len(d.Firmware) == 0 {
					c.firmware = model.Clean(text(c.base+"/firmware_version"), 96)
					if c.firmware == "" {
						c.firmware = model.Clean(text(c.base+"/fw_version"), 96)
					}
				}
			}
			d.VBIOS = cmp.Or(d.VBIOS, c.vbios)
			if len(d.Firmware) == 0 && c.firmware != "" {
				d.AddFirmware("FW", c.firmware)
			}
		}
	}
}
