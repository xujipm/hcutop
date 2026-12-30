package model

import (
	"cmp"
	"slices"
	"strings"
)

// SystemInfo describes the sampled environment. An empty field means the
// corresponding version is unavailable, including on older recordings.
type SystemInfo struct {
	OS           string `json:"os"`
	Kernel       string `json:"kernel"`
	Driver       string `json:"driver_version"`
	DTK          string `json:"dtk_version"`
	SMI          string `json:"hy_smi_version"`
	HYHAL        string `json:"hyhal_version"`
	DriverSource string `json:"driver_source,omitempty"`
	DTKSource    string `json:"dtk_source,omitempty"`
	SMISource    string `json:"hy_smi_source,omitempty"`
	HYHALSource  string `json:"hyhal_source,omitempty"`
}

// Fill preserves more specific sources, such as the loaded kernel module.
func (s *SystemInfo) Fill(fallback SystemInfo) {
	s.OS = cmp.Or(s.OS, fallback.OS)
	s.Kernel = cmp.Or(s.Kernel, fallback.Kernel)
	if s.Driver == "" {
		s.Driver, s.DriverSource = fallback.Driver, fallback.DriverSource
	}
	if s.DTK == "" {
		s.DTK, s.DTKSource = fallback.DTK, fallback.DTKSource
	}
	if s.SMI == "" {
		s.SMI, s.SMISource = fallback.SMI, fallback.SMISource
	}
	if s.HYHAL == "" {
		s.HYHAL, s.HYHALSource = fallback.HYHAL, fallback.HYHALSource
	}
}

func (s *SystemInfo) normalize() {
	for _, p := range []*string{&s.OS, &s.Kernel, &s.Driver, &s.DTK, &s.SMI, &s.HYHAL,
		&s.DriverSource, &s.DTKSource, &s.SMISource, &s.HYHALSource} {
		*p = Clean(*p, 128)
	}
}

// AddFirmware accepts e.g. SMC, MEC2 and SDMA. Component numbers can be
// zero-padded or hexadecimal and must not be treated as metrics.
func (d *Device) AddFirmware(component, version string) {
	component, version = strings.ToUpper(Clean(component, 32)), Clean(version, 96)
	if component == "" || !strings.ContainsAny(version, "0123456789") || len(d.Firmware) >= 64 {
		return
	}
	if d.Firmware == nil {
		d.Firmware = make(map[string]string)
	}
	d.Firmware[component] = version
}

// Show the management controller first, then the other components in a
// stable order so they don't jump around between terminal refreshes.
func (d Device) FirmwareText() string {
	keys := make([]string, 0, len(d.Firmware))
	for k := range d.Firmware {
		if k != "SMC" {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	if _, ok := d.Firmware["SMC"]; ok {
		keys = append([]string{"SMC"}, keys...)
	}
	var parts []string
	for _, k := range keys {
		if k == "FW" {
			parts = append(parts, d.Firmware[k])
		} else {
			parts = append(parts, k+" "+d.Firmware[k])
		}
	}
	return strings.Join(parts, "  ")
}
