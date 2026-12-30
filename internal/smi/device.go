// Package smi parses Hygon's CLI formats and runs a small, fixed set of queries.
package smi

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xujipm/hcutop/internal/model"
)

var (
	ansi     = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")
	field    = regexp.MustCompile(`(?i)^\s*(?:HCU|DCU|GPU|card)\s*\[\s*([0-9]+)\s*\]\s*:?\s*([^:]+):\s*(.*)$`)
	card     = regexp.MustCompile(`(?i)^(?:card|hcu|dcu|gpu)[ _\[-]*(\d+)\]?$`)
	pci      = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{4,8}:)?[0-9a-f]{2}:[01][0-9a-f]\.[0-7]\b`)
	number   = regexp.MustCompile(`^([-+]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?)\s*([a-zA-Z%°/]*)$`)
	clockMHz = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*mhz`)
	nonKey   = regexp.MustCompile(`[^a-z0-9%]+`)
)

func key(s string) string { return nonKey.ReplaceAllString(strings.ToLower(s), "") }
func index(s string) int {
	n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 16)
	if err != nil {
		return -1
	}
	return int(n)
}

func Bus(s string) string {
	b := strings.ToLower(pci.FindString(s))
	if len(b) == 7 {
		return "0000:" + b
	}
	if len(b) == 16 && strings.HasPrefix(b, "0000") {
		return b[4:]
	}
	return b
}

func metric(s string) model.Value {
	m := number.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return nil
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return nil
	}
	switch strings.ToLower(m[2]) {
	case "", "%", "w", "c", "°c", "mhz", "b", "byte", "bytes", "kib", "mib", "gib", "kb", "mb", "gb":
	default:
		return nil
	}
	return model.Num(n)
}

func pct(s string) model.Value {
	v := metric(s)
	if v != nil && *v <= 100 {
		return v
	}
	return nil
}

func memory(k, val string) model.Value {
	v := metric(val)
	if v == nil {
		return nil
	}
	label := key(val)
	if label == "" || (label[len(label)-1] >= '0' && label[len(label)-1] <= '9') {
		label = key(k)
	}
	var mult float64 = 1
	switch {
	case strings.HasSuffix(label, "gib"):
		mult = 1024
	case strings.HasSuffix(label, "mib"):
		mult = 1
	case strings.HasSuffix(label, "kib"):
		mult = 1.0 / 1024
	case strings.HasSuffix(label, "gb"):
		mult = 1e9 / model.MiB
	case strings.HasSuffix(label, "mb"):
		mult = 1e6 / model.MiB
	case strings.HasSuffix(label, "kb"):
		mult = 1e3 / model.MiB
	case strings.HasSuffix(label, "bytes"), strings.HasSuffix(label, "byte"), strings.HasSuffix(label, "b"):
		mult = 1.0 / model.MiB
	default:
		return nil // Unlabelled values differ across drivers.
	}
	return model.Num(*v * mult)
}

func clock(val string) model.Value {
	if m := clockMHz.FindStringSubmatch(val); m != nil {
		return metric(m[1])
	}
	return metric(val)
}

func validText(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "n/a", "na", "unknown", "not supported", "-", "none":
		return false
	}
	return true
}

func set(d *model.Device, raw, val string) {
	k := key(raw)
	val = strings.TrimSpace(val)
	if !validText(val) {
		return
	}
	switch k {
	case "driverversion", "hcudriverversion", "dcudriverversion":
		d.Driver = versionValue(val)
	case "vbios", "vbiosversion":
		d.VBIOS = versionValue(val)
	case "deviceid":
		d.DeviceID = model.Clean(val, 32)
	case "cardseries", "productname", "name", "cardmodel", "devicename", "model":
		if d.Name == "" || k == "cardseries" {
			d.Name = model.Clean(val, 96)
		}
	case "bus", "pcibus", "pcibusid", "busid", "bdf", "pcibdf", "pcibusaddress":
		if b := Bus(val); b != "" {
			d.Bus = b
		}
	case "hcuuse%", "dcuuse%", "gpuuse%", "hcu%", "dcu%", "gpu%", "hcuutilization%", "dcuutilization%", "gpuutilization%", "hcuusage%", "dcuusage%", "hcubusy%", "utilization%", "hcuutil%", "gpuuse", "dcuuse", "hcuuse":
		d.Util = pct(val)
	case "vram%", "vramutilization%", "vramuse%", "vramusage%", "hcumemoryuse%", "dcumemoryuse%", "gpumemoryuse%":
		d.Memory = pct(val)
	case "temp", "tempc", "temperaturec", "temperature", "temperaturesensoredgec", "temperatureedgec", "edgetemperaturec", "gputemperaturec":
		d.Temp = metric(val)
	case "temperaturesensorjunctionc", "junctiontemperaturec", "hotspotc":
		d.Junction = metric(val)
	case "temperaturesensorcorec", "coretemperaturec":
		d.Core = metric(val)
	case "temperaturesensormemc", "temperaturesensormemoryc", "memorytemperaturec":
		d.MemTemp = metric(val)
	case "avgpwr", "power", "powerw", "averagepowerw", "averagegraphicspackagepowerw", "currentgraphicspackagepowerw", "graphicspackagepowerw":
		d.Power = metric(val)
	case "pwrcap", "powercapw", "maxpowerw", "maxgraphicspackagepowerw", "maxpackagepowerw":
		d.Cap = metric(val)
	case "sclk", "sclkmhz", "sclkclocklevel", "gfxclkclocklevel", "sclkclockspeedmhz":
		d.SCLK = clock(val)
	case "mclk", "mclkmhz", "mclkclocklevel", "mclkclockspeedmhz":
		d.MCLK = clock(val)
	case "dec%", "decoderuse%":
		d.Decode = pct(val)
	case "enc%", "encoderuse%":
		d.Encode = pct(val)
	case "perf", "performancelevel":
		d.Perf = model.Clean(val, 32)
	case "mode":
		d.Mode = model.Clean(val, 32)
	case "health", "healthstatus", "healthstate":
		d.Health = model.Clean(val, 64)
	default:
		if component := firmwareComponent(k); component != "" {
			d.AddFirmware(component, versionValue(val))
			return
		}
		if strings.HasPrefix(k, "vis") || strings.Contains(k, "visible") {
			return
		}
		switch {
		case strings.HasPrefix(k, "vramtotalused"), strings.HasPrefix(k, "usedvram"), strings.HasPrefix(k, "vramused"):
			d.Used = memory(k, val)
		case strings.HasPrefix(k, "vramtotal"), strings.HasPrefix(k, "totalvram"):
			d.Total = memory(k, val)
		}
	}
}

type deviceSet map[int]*model.Device

func (ds deviceSet) get(i int) *model.Device {
	if ds[i] == nil {
		ds[i] = &model.Device{ID: i}
	}
	return ds[i]
}

func scalar(v any) string {
	switch n := v.(type) {
	case string:
		return n
	case json.Number:
		return n.String()
	}
	return ""
}

func (ds deviceSet) addJSON(data any, id int, depth int, sys *model.SystemInfo) {
	if depth > 6 {
		return
	}
	switch v := data.(type) {
	case []any:
		for _, record := range v {
			ds.addJSON(record, -1, depth+1, sys)
		}
	case map[string]any:
		if id < 0 {
			for k, x := range v {
				switch key(k) {
				case "deviceindex", "cardindex", "index", "hcuid", "dcuid", "gpuindex", "hcuidx", "dcuidx", "hcu", "dcu":
					if i := index(scalar(x)); i >= 0 {
						id = i
					}
				}
			}
		}
		for k, x := range v {
			if m := card.FindStringSubmatch(k); m != nil {
				ds.addJSON(x, index(m[1]), depth+1, sys)
				continue
			}
			if id >= 0 {
				if val := scalar(x); val != "" {
					set(ds.get(id), k, val)
				} else if key(k) == "firmware" || key(k) == "firmwareversions" {
					if fw, ok := x.(map[string]any); ok {
						for name, v := range fw {
							ds.get(id).AddFirmware(name, versionValue(scalar(v)))
						}
					}
				}
			} else {
				switch key(k) {
				case "devices", "cards", "gpus", "data", "system", "versions":
					ds.addJSON(x, -1, depth+1, sys)
				default:
					setSystem(sys, k, scalar(x))
				}
			}
		}
	}
}

// Drivers can prefix JSON with diagnostics or append warnings even on a
// non-zero exit. Ignore surrounding lines, never treat stderr as a metric.
func extractJSON(raw []byte) any {
	attempts := 0
	for len(raw) > 0 && attempts < 8 {
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 {
			break
		}
		if raw[0] == '{' || raw[0] == '[' {
			var out any
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			if decoder.Decode(&out) == nil {
				return out
			}
			attempts++
		}
		i := bytes.IndexByte(raw, '\n')
		if i < 0 {
			break
		}
		raw = raw[i+1:]
	}
	return nil
}

func (ds deviceSet) text(raw []byte, sys *model.SystemInfo) {
	var header []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(strings.Trim(line, "|"))
		if m := field.FindStringSubmatch(line); m != nil {
			if i := index(m[1]); i >= 0 {
				set(ds.get(i), m[2], m[3])
			}
			header = nil
			continue
		}
		if k, v, ok := strings.Cut(line, ":"); ok && len(k) < 64 {
			setSystem(sys, k, v)
		}
		cols := strings.Fields(strings.ReplaceAll(line, "|", " "))
		if len(cols) < 2 {
			header = nil
			continue
		}
		switch strings.ToUpper(cols[0]) {
		case "DCU", "HCU", "GPU":
			if strings.Contains(strings.ToLower(line), "temp") || strings.Contains(line, "%") {
				header = cols
			}
			continue
		}
		if header == nil {
			continue
		}
		i := index(cols[0])
		if i < 0 {
			header = nil
			continue
		}
		// Header-driven: old reports may have Fan/SCLK/MCLK, newer ones Dec/Enc.
		if len(cols) != len(header) {
			continue
		}
		d := ds.get(i)
		for k := 1; k < len(cols); k++ {
			set(d, header[k], cols[k])
		}
	}
}

// Devices accepts JSON, per-card key/value logs, or a summary table. Records
// containing only identification fields are useful for matching PCI BDFs.
func Devices(raw []byte) []model.Device {
	devices, _ := Report(raw)
	return devices
}

// Report keeps global metadata separate from per-card fields.
func Report(raw []byte) ([]model.Device, model.SystemInfo) {
	raw = ansi.ReplaceAll(raw, nil)
	ds := deviceSet{}
	var sys model.SystemInfo
	if obj := extractJSON(raw); obj != nil {
		ds.addJSON(obj, -1, 0, &sys)
	}
	ds.text(raw, &sys)
	out := make([]model.Device, 0, len(ds))
	for _, d := range ds {
		if !d.Measured() && d.Name == "" && d.DeviceID == "" && d.Bus == "" && d.Total == nil && d.Junction == nil && d.Core == nil && d.VBIOS == "" && len(d.Firmware) == 0 && d.Driver == "" {
			continue
		}
		d.Normalize()
		out = append(out, *d)
	}
	slices.SortFunc(out, func(a, b model.Device) int { return a.ID - b.ID })
	return out, sys
}
