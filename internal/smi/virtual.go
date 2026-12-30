package smi

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xujipm/hcutop/internal/model"
)

var virtualHeader = regexp.MustCompile(`(?i)^Device\s+([0-9]+):$`)

// VirtualReport handles saved "hy-smi virtual ... --show-device-info" reports.
// Their IDs are local to the report. Keep them separate from normal telemetry
// and never join them to the PID table of a physical host.
func VirtualReport(data []byte) []model.Device {
	var out []model.Device
	seen := map[int]bool{}
	var d *model.Device
	finish := func() {
		if d != nil && d.PhysicalID != nil && d.Total != nil && *d.Total > 0 && d.Used != nil && !seen[d.ID] {
			seen[d.ID] = true
			d.Normalize()
			out = append(out, *d)
		}
	}
	for line := range strings.SplitSeq(ansi.ReplaceAllString(string(data), ""), "\n") {
		line = strings.TrimSpace(line)
		if m := virtualHeader.FindStringSubmatch(line); m != nil {
			finish()
			d = nil
			if id := index(m[1]); id >= 0 {
				d = &model.Device{ID: id, Name: "Hygon", Mode: "virtual report"}
			}
			continue
		}
		if d == nil {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch key(k) {
		case "physicaldevice":
			if n := index(v); n >= 0 {
				d.PhysicalID = &n
			}
		case "computeunits":
			if n := index(v); n > 0 {
				d.ComputeUnits = &n
				d.Name = strconv.Itoa(n) + " CU"
			}
		case "globalmemory":
			d.Total = memory("", v)
		case "usagememory":
			used, _, _ := strings.Cut(v, "(")
			d.Used = memory("", strings.TrimSpace(used))
		}
	}
	finish()
	slices.SortFunc(out, func(a, b model.Device) int { return a.ID - b.ID })
	return out
}
