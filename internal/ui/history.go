// Package ui is the interactive read-only terminal interface.
package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/xujipm/hcutop/internal/model"
)

// Sample windows are bounded in both dimensions. Removed devices and exited
// processes leave the cache immediately. Start ticks protect against PID reuse.
const historyLen = 180

type point struct{ busy, mem, heat, watts float64 }
type line struct {
	points []point
	head   int
}

func (l *line) add(p point) {
	if len(l.points) < historyLen {
		l.points = append(l.points, p)
		return
	}
	l.points[l.head] = p
	l.head = (l.head + 1) % historyLen
}

func (l *line) values(column, width int) []float64 {
	if l == nil || width <= 0 {
		return nil
	}
	n := len(l.points)
	nshow := min(n, width)
	values := make([]float64, nshow)
	for i := range values {
		p := l.points[(l.head+n-nshow+i)%n]
		switch column {
		case 0:
			values[i] = p.busy
		case 1:
			values[i] = p.mem
		case 2:
			values[i] = p.heat
		case 3:
			values[i] = p.watts
		}
	}
	return values
}

type identity struct {
	pid   int
	start uint64
}

func who(p model.Process) identity { return identity{p.PID, p.Start} }

type history struct {
	total     line
	cards     map[int]*line
	processes map[identity]*line
	scope     string
	times     []time.Time
}

func (h *history) add(s model.Snapshot) {
	g := model.Get
	sum := model.Summarize(s.Devices)
	var scope strings.Builder
	scope.WriteString(s.IDSpace)
	for _, d := range s.Devices {
		fmt.Fprintf(&scope, "/%d:%s", d.ID, d.Bus)
	}
	if h.scope != scope.String() {
		h.cards = nil
		h.processes = nil
		h.total = line{}
		h.times = nil
		h.scope = scope.String()
	}
	if len(h.times) >= historyLen {
		copy(h.times, h.times[1:])
		h.times = h.times[:historyLen-1]
	}
	h.times = append(h.times, s.Time)
	cards := map[int]*line{}
	for _, d := range s.Devices {
		l := h.cards[d.ID]
		if l == nil {
			l = &line{}
		}
		l.add(point{g(d.Util), g(d.Memory), g(d.Temp), g(d.Power)})
		cards[d.ID] = l
	}
	h.cards = cards
	h.total.add(point{g(sum.Util), g(model.Percent(sum.Used, sum.Total)), g(sum.Peak), g(sum.Power)})
	procs := make(map[identity]*line, min(1024, len(s.Processes)))
	for i, p := range s.Processes {
		if i >= 1024 {
			break
		}
		id := who(p)
		l := h.processes[id]
		if l == nil {
			l = &line{}
		}
		l.add(point{g(p.CPU), g(p.VRAM), g(p.Util), g(p.RSS)})
		procs[id] = l
	}
	h.processes = procs
}

// Preserve the requested time span on narrow terminals. Each column is the
// mean of a disjoint bin; a missing sample leaves its column blank.
func compress(values []float64, cols int) []float64 {
	if cols <= 0 {
		return nil
	}
	if len(values) <= cols {
		return values
	}
	bins := make([]float64, cols)
	for i := range bins {
		samples := values[i*len(values)/cols : (i+1)*len(values)/cols]
		for _, v := range samples {
			if v < 0 {
				bins[i] = -1
				break
			}
			bins[i] += v / float64(len(samples))
		}
	}
	return bins
}

func (h history) span(n int) string {
	n = min(n, len(h.times))
	if n < 2 {
		return ""
	}
	d := h.times[len(h.times)-1].Sub(h.times[len(h.times)-n])
	if d <= 0 {
		return ""
	}
	return d.Round(time.Second).String()
}
