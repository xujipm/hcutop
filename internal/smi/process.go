package smi

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xujipm/hcutop/internal/model"
)

var (
	pidLine   = regexp.MustCompile(`(?i)^PID\s*[:=]\s*([0-9]+)\s*$`)
	pidTable  = regexp.MustCompile(`(?i)^(PID)\s+.*(?:PASID|PROCESS NAME).*VRAM`)
	pidMemory = regexp.MustCompile(`(?i)VRAM\s+USED\s*\(([^)]+)\)`)
)

func pidNum(s string) int {
	n, _ := strconv.ParseUint(s, 10, 31)
	if n > 0 && n <= 4194304 {
		return int(n)
	}
	return 0
}

func ids(val string) []int {
	fields := strings.FieldsFunc(val, func(r rune) bool { return strings.ContainsRune(",[]'\" \t", r) })
	var result []int
	for _, s := range fields {
		if id := index(s); id >= 0 {
			result = append(result, id)
		}
	}
	slices.Sort(result)
	return slices.Compact(result)
}

func setProcess(p *model.Process, k, val string) {
	k = key(k)
	switch k {
	case "hcuindex", "dcuindex", "gpuindex", "hcuindices", "dcuindices", "gpuindices", "hcuids", "dcuids":
		p.Devices = ids(val)
	case "hcu%", "dcu%", "gpu%", "hcuuse%", "dcuuse%":
		p.Util = pct(strings.Trim(val, "[] '\""))
	case "processname", "name", "comm":
		p.Name = model.Clean(val, 128)
	default:
		if strings.HasPrefix(k, "vramused") || strings.HasPrefix(k, "vramusage") {
			p.VRAM = memory(k, val)
		}
	}
}

// Processes returns false when no supported format was observed. A table
// heading or an error on its own is not evidence that the device is idle.
func Processes(raw []byte) ([]model.Process, bool) {
	raw = ansi.ReplaceAll(raw, nil)
	records := map[int]*model.Process{}
	record := func(pid int) *model.Process {
		if pid <= 0 {
			return nil
		}
		if records[pid] == nil {
			records[pid] = &model.Process{PID: pid}
		}
		return records[pid]
	}
	var p *model.Process
	idle := false
	var header string
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(strings.ToLower(line), "no kfd pids currently running") {
			idle = true
			continue
		}
		if m := pidLine.FindStringSubmatch(line); m != nil {
			p = record(pidNum(m[1]))
			header = ""
			continue
		}
		if pidTable.MatchString(line) {
			header = strings.ToUpper(line)
			p = nil
			continue
		}
		if p != nil {
			if k, v, ok := strings.Cut(line, ":"); ok {
				setProcess(p, k, strings.TrimSpace(v))
			}
			continue
		}
		if header != "" {
			cols := strings.Fields(line)
			if len(cols) < 2 {
				continue
			}
			row := record(pidNum(cols[0]))
			if row == nil {
				continue
			}
			if strings.Contains(header, "PROCESS NAME") {
				row.Name = model.Clean(cols[1], 128)
			}
			// "GPU(s)" reports a count, never a device number. Read the numeric
			// fields from the right so whitespace in the command does not shift VRAM.
			if m := pidMemory.FindStringSubmatch(header); m != nil && strings.Contains(header, "SDMA") && strings.Contains(header, "OCCUPANCY") && len(cols) >= 5 {
				row.VRAM = memory("vramused"+m[1], cols[len(cols)-3])
			}
		}
	}
	result := make([]model.Process, 0, len(records))
	for _, p := range records {
		result = append(result, *p)
	}
	slices.SortFunc(result, func(a, b model.Process) int { return a.PID - b.PID })
	return result, idle || len(result) > 0
}
