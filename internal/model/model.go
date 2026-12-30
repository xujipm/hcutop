// Package model defines the snapshot shared by live, offline, and terminal modes.
// Nil measurements mean unknown. In particular, an unavailable reading is never 0%.
package model

import (
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const Schema = "hcutop/v1"
const Version = "0.3.0"
const MiB = 1024 * 1024

type Value = *float64

func Num(n float64) Value {
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return nil
	}
	return &n
}

func Percent(used, total Value) Value {
	if used == nil || total == nil || *total <= 0 {
		return nil
	}
	return Num(*used * 100 / *total)
}

func Add(a, b Value) Value {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	return Num(*a + *b)
}

func Or(a, b Value) Value {
	if a != nil {
		return a
	}
	return b
}

func Get(a Value) float64 {
	if a == nil {
		return -1
	}
	return *a
}

type Device struct {
	PhysicalID   *int              `json:"physical_id,omitempty"`
	ComputeUnits *int              `json:"compute_units,omitempty"`
	Runtime      string            `json:"runtime_status,omitempty"`
	ID           int               `json:"id"`
	Name         string            `json:"name"`
	Bus          string            `json:"pci_bus"`
	DeviceID     string            `json:"device_id,omitempty"`
	Driver       string            `json:"driver_version,omitempty"`
	VBIOS        string            `json:"vbios_version,omitempty"`
	Firmware     map[string]string `json:"firmware,omitempty"`
	Util         Value             `json:"util_pct"`
	Used         Value             `json:"vram_used_mib"`
	Total        Value             `json:"vram_total_mib"`
	Memory       Value             `json:"vram_pct"`
	Temp         Value             `json:"temp_c"`
	Junction     Value             `json:"junction_c,omitempty"`
	Core         Value             `json:"core_c,omitempty"`
	MemTemp      Value             `json:"memory_c,omitempty"`
	Power        Value             `json:"power_w"`
	Cap          Value             `json:"power_cap_w"`
	SCLK         Value             `json:"sclk_mhz"`
	MCLK         Value             `json:"mclk_mhz"`
	Decode       Value             `json:"decode_pct,omitempty"`
	Encode       Value             `json:"encode_pct,omitempty"`
	Mode         string            `json:"mode,omitempty"`
	Perf         string            `json:"perf,omitempty"`
	Health       string            `json:"health,omitempty"`
}

func (d *Device) Normalize() {
	d.Driver = Clean(d.Driver, 96)
	d.VBIOS = Clean(d.VBIOS, 128)
	if fw := d.Firmware; len(fw) > 0 {
		d.Firmware = nil
		for k, v := range fw {
			d.AddFirmware(k, v)
		}
	}
	if d.Name == "" {
		d.Name = "Hygon"
	}
	if pct := Percent(d.Used, d.Total); pct != nil {
		d.Memory = pct
	}
	d.Temp = Or(d.Temp, Or(d.Core, d.Junction))
}

func (d Device) Measured() bool {
	return d.Util != nil || d.Used != nil || d.Memory != nil || d.Temp != nil || d.Power != nil || d.SCLK != nil
}

func (d Device) Complete() bool {
	return d.Util != nil && d.Used != nil && Get(d.Total) > 0 && d.Temp != nil && d.Power != nil
}

// A PID is one row even when it uses several cards. Per-device numbers exist
// only when the data source provides them. Do not duplicate or divide totals.
type Allocation struct {
	Device int   `json:"device"`
	VRAM   Value `json:"vram_mib"`
	Queued bool  `json:"has_queue"`
}

type Process struct {
	PID     int          `json:"pid"`
	PPID    int          `json:"ppid,omitempty"`
	Start   uint64       `json:"start_ticks,omitempty"`
	Devices []int        `json:"devices"`
	Alloc   []Allocation `json:"allocations,omitempty"`
	VRAM    Value        `json:"vram_mib"`
	Util    Value        `json:"util_pct"`
	CPU     Value        `json:"cpu_pct"`
	RSS     Value        `json:"rss_mib"`
	Age     Value        `json:"elapsed_s"`
	User    string       `json:"user"`
	Name    string       `json:"name"`
	Command string       `json:"command,omitempty"`
	State   string       `json:"state,omitempty"`
}

func (p Process) Label() string {
	if p.Command != "" {
		return p.Command
	}
	return p.Name
}

func (p Process) Has(id int) bool { return slices.Contains(p.Devices, id) }

// LocalVRAM reports only amounts attributable to exactly this card.
func (p Process) LocalVRAM(id int) Value {
	for _, a := range p.Alloc {
		if a.Device == id {
			return a.VRAM
		}
	}
	if len(p.Devices) == 1 && p.Has(id) {
		return p.VRAM
	}
	return nil
}

type Host struct {
	Name      string    `json:"name"`
	CPU       Value     `json:"cpu_pct"`
	RAM       Value     `json:"ram_used_mib"`
	Total     Value     `json:"ram_total_mib"`
	Swap      Value     `json:"swap_used_mib"`
	SwapTotal Value     `json:"swap_total_mib"`
	Load      []float64 `json:"load"`
	Uptime    Value     `json:"uptime_s"`
}

type Snapshot struct {
	Schema           string     `json:"schema"`
	Time             time.Time  `json:"time"`
	Source           string     `json:"source"`
	IDSpace          string     `json:"id_space"`
	ProcSource       string     `json:"process_source"`
	PartialProcesses bool       `json:"processes_partial,omitempty"`
	SampleMS         int64      `json:"sample_ms"`
	Host             Host       `json:"host"`
	System           SystemInfo `json:"system"`
	Devices          []Device   `json:"devices"`
	Processes        []Process  `json:"processes"`
	Parents          []Process  `json:"parents,omitempty"`
	Warnings         []string   `json:"warnings,omitempty"`
}

func (s *Snapshot) Warn(message string) {
	if message != "" && !slices.Contains(s.Warnings, message) && len(s.Warnings) < 16 {
		s.Warnings = append(s.Warnings, message)
	}
}

func (s *Snapshot) Normalize() {
	s.Schema = Schema
	s.System.normalize()
	if s.Processes == nil {
		s.Processes = []Process{}
	}
	if s.Devices == nil {
		s.Devices = []Device{}
	}
	for i := range s.Devices {
		s.Devices[i].Normalize()
	}
	if s.System.Driver == "" && len(s.Devices) > 0 {
		driver := s.Devices[0].Driver
		if driver != "" && !slices.ContainsFunc(s.Devices, func(d Device) bool { return d.Driver != driver }) {
			s.System.Driver = driver
			s.System.DriverSource = "device"
		}
	}
	slices.SortFunc(s.Devices, func(a, b Device) int { return a.ID - b.ID })
	for i := range s.Processes {
		p := &s.Processes[i]
		if p.Name == "" {
			p.Name = "?"
		}
		if p.User == "" {
			p.User = "?"
		}
		if p.Devices == nil {
			p.Devices = []int{}
		}
		if len(p.Devices) == 0 {
			s.PartialProcesses = true
			s.Warn("some PIDs have no device mapping")
		}
		slices.Sort(p.Devices)
		p.Devices = slices.Compact(p.Devices)
	}
}

func (s Snapshot) ProcKnown() bool {
	return s.ProcSource != "" && s.ProcSource != "unavailable" && s.ProcSource != "disabled"
}

// Clean is applied at display boundaries, including replay. Strip controls,
// bidi overrides and non-printing format characters from untrusted names.
func Clean(s string, limit int) string {
	if len(s) > limit {
		s = s[:limit]
		for len(s) > 0 && !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s))
}
