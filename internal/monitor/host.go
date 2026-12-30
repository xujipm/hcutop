package monitor

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/xujipm/hcutop/internal/model"
)

type cpuTicks struct{ busy, total uint64 }
type procTicks struct {
	start, cpu uint64
	when       time.Time
}

type hostReader struct {
	roots
	names    map[string]string
	last     cpuTicks
	ticks    map[int]procTicks
	hz       float64
	showArgs bool
}

func (fs roots) newHost(args bool) *hostReader {
	h := &hostReader{roots: fs, showArgs: args, hz: 100, names: map[string]string{}}
	// Both Linux release architectures have 64-bit little-endian aux vectors.
	if data, err := os.ReadFile(fs.proc + "/self/auxv"); err == nil {
		for len(data) >= 16 {
			key, val := binary.LittleEndian.Uint64(data), binary.LittleEndian.Uint64(data[8:])
			if key == 17 && val > 0 && val < 100000 {
				h.hz = float64(val)
				break
			} // AT_CLKTCK
			data = data[16:]
		}
	}
	passwd, _ := readLimit(fs.etc+"/passwd", 2<<20)
	for line := range strings.SplitSeq(passwd, "\n") {
		f := strings.SplitN(line, ":", 4)
		if len(f) >= 3 {
			h.names[f[2]] = model.Clean(f[0], 64)
		}
	}
	return h
}

func cpuSample(line string) cpuTicks {
	var t cpuTicks
	columns := strings.Fields(line)
	if len(columns) < 5 || columns[0] != "cpu" {
		return t
	}
	for i, s := range columns[1:min(9, len(columns))] {
		n, _ := strconv.ParseUint(s, 10, 64)
		t.total += n
		if i != 3 && i != 4 {
			t.busy += n
		} // idle and iowait; do not double-count guest time
	}
	return t
}

func (h *hostReader) cpu() cpuTicks {
	first, _, _ := strings.Cut(text(h.proc+"/stat"), "\n")
	return cpuSample(first)
}

func (h *hostReader) prime() { h.last = h.cpu() }
func firstNum(s string) model.Value {
	f := strings.Fields(s)
	if len(f) == 0 {
		return nil
	}
	n, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return nil
	}
	return model.Num(n)
}

func kib(s string) model.Value {
	v := firstNum(s)
	if v == nil {
		return nil
	}
	return model.Num(*v / 1024)
}

func subtract(a, b model.Value) model.Value {
	if a == nil || b == nil {
		return nil
	}
	return model.Num(*a - *b)
}

func (h *hostReader) host() model.Host {
	var result model.Host
	result.Name, _ = os.Hostname()
	result.Name = model.Clean(result.Name, 128)
	result.Uptime = firstNum(text(h.proc + "/uptime"))
	curr := h.cpu()
	if h.last.total > 0 && curr.total > h.last.total && curr.busy >= h.last.busy {
		result.CPU = model.Num(min(100, 100*float64(curr.busy-h.last.busy)/float64(curr.total-h.last.total)))
	}
	h.last = curr
	mem := fields(text(h.proc+"/meminfo"), ":")
	result.Total = kib(mem["MemTotal"])
	result.RAM = subtract(result.Total, kib(mem["MemAvailable"]))
	result.SwapTotal = kib(mem["SwapTotal"])
	result.Swap = subtract(result.SwapTotal, kib(mem["SwapFree"]))
	load := strings.Fields(text(h.proc + "/loadavg"))
	for _, s := range load[:min(3, len(load))] {
		if n := firstNum(s); n != nil {
			result.Load = append(result.Load, *n)
		}
	}
	return result
}

func parseStat(line string, p *model.Process) (uint64, bool) {
	start, end := strings.IndexByte(line, '('), strings.LastIndexByte(line, ')')
	if start < 0 || end <= start {
		return 0, false
	}
	f := strings.Fields(line[end+1:])
	if len(f) < 20 {
		return 0, false
	}
	p.Name = model.Clean(line[start+1:end], 128)
	p.State = model.Clean(f[0], 4)
	p.PPID, _ = integer(f[1])
	utime, e1 := strconv.ParseUint(f[11], 10, 64)
	stime, e2 := strconv.ParseUint(f[12], 10, 64)
	var e3 error
	p.Start, e3 = strconv.ParseUint(f[19], 10, 64)
	return utime + stime, e1 == nil && e2 == nil && e3 == nil
}

func (h *hostReader) enrich(ctx context.Context, s *model.Snapshot) {
	next := make(map[int]procTicks)
	now := time.Now()
	seen := map[int]bool{}
	read := func(p *model.Process, details bool) {
		seen[p.PID] = true
		root := fmt.Sprintf("%s/%d/", h.proc, p.PID)
		ticks, ok := parseStat(text(root+"stat"), p)
		if !ok {
			return
		}
		if s.Host.Uptime != nil {
			p.Age = model.Num(*s.Host.Uptime - float64(p.Start)/h.hz)
		}
		status := fields(text(root+"status"), ":")
		if uid := strings.Fields(status["Uid"]); len(uid) > 0 {
			p.User = h.names[uid[0]]
			if p.User == "" {
				p.User = uid[0]
			}
		}
		p.RSS = kib(status["VmRSS"])
		if h.showArgs && details {
			cmdline, _ := readLimit(root+"cmdline", 4096)
			p.Command = model.Clean(strings.ReplaceAll(cmdline, "\x00", " "), 4096)
		}
		if last, found := h.ticks[p.PID]; found && last.start == p.Start && ticks >= last.cpu && now.After(last.when) {
			p.CPU = model.Num(100 * float64(ticks-last.cpu) / h.hz / now.Sub(last.when).Seconds())
		}
		next[p.PID] = procTicks{start: p.Start, cpu: ticks, when: now}
	}
	for i := range s.Processes {
		if ctx.Err() != nil {
			break
		}
		read(&s.Processes[i], true)
	}
	// Only walk ancestors of known compute PIDs, never scan every host process.
	for _, proc := range s.Processes {
		parent := proc.PPID
		for depth := 0; depth < 12 && parent > 0 && !seen[parent] && len(s.Parents) < 512; depth++ {
			if ctx.Err() != nil {
				break
			}
			p := model.Process{PID: parent, Name: "?", User: "?"}
			read(&p, false)
			s.Parents = append(s.Parents, p)
			parent = p.PPID
		}
	}
	h.ticks = next
}
