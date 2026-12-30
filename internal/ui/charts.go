package ui

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/xujipm/hcutop/internal/model"
)

func (u *state) plot(c canvas, x, y, w, h int, title, reading string, l *line, column int, scale float64, color tcell.Color) {
	if h < 2 || w < 5 {
		return
	}
	vs := l.values(column, u.Window)
	lo, hi := math.Inf(1), -1.0
	for _, v := range vs {
		if v >= 0 {
			lo = min(lo, v)
			hi = max(hi, v)
		}
	}
	if scale <= 0 {
		for _, v := range vs {
			scale = max(scale, v)
		}
		scale = max(1, math.Ceil(scale/10)*10)
	}
	c.put(x, y, bold(color), clip(title, w-width(reading)-2))
	c.right(x, y, w, bold(white), reading)
	if hi < 0 {
		c.put(x, y+1, ink(muted), clip(u.tr("No readings", "暂无读数"), w))
		return
	}
	if len(vs) > 1 && h >= 4 {
		caption := fmt.Sprintf("%s   %.0f–%.0f", u.hist.span(len(vs)), lo, hi)
		if c.ascii {
			caption = strings.ReplaceAll(caption, "–", "-")
		}
		if width(caption)+width(title)+width(reading)+5 < w {
			c.put(x+width(title)+3, y, ink(muted), caption)
		}
	}
	if h == 2 && scale == 100 {
		vs = compress(vs, w)
		c.spark(x, y+1, w, ink(color), vs)
		return
	}
	if h > 2 && w >= 27 {
		label := fmt.Sprintf("%.0f", scale)
		if scale >= 10000 {
			label = fmt.Sprintf("%.0fk", scale/1000)
		}
		c.right(x, y+1, 4, ink(muted), label)
		c.put(x, y+h-1, ink(muted), "   0")
		x += 5
		w -= 5
	}
	c.chart(x, y+1, w, h-1, compress(vs, w), scale, color)
}

func (u *state) overviewPlots(c canvas, y, h int) {
	s := model.Summarize(u.snap.Devices)
	l := &u.hist.total
	util, mem := s.Util, model.Percent(s.Used, s.Total)
	title := u.tr("Mean HCU", "平均利用率")
	if u.deviceFocus && u.card < len(u.snap.Devices) {
		d := u.snap.Devices[u.card]
		title = fmt.Sprintf("HCU %d", d.ID)
		l = u.hist.cards[d.ID]
		util, mem = d.Util, d.Memory
	}
	w := (c.w - 5) / 2
	u.plot(c, 1, y, w, h, title, percent(util), l, 0, 100, mint)
	u.plot(c, w+4, y, w, h, u.tr("VRAM used", "显存占用"), percent(mem), l, 1, 100, blue)
}

func (u *state) allCharts(c canvas) {
	n := len(u.snap.Devices)
	if n == 0 {
		return
	}
	cols := min(n, max(1, min(4, c.w/47)))
	rows := min((n+cols-1)/cols, max(1, (c.h-4)/6))
	h := (c.h - 4) / rows
	w := c.w / cols
	u.page = cols * rows
	start := (u.card / u.page) * u.page
	for i := start; i < min(n, start+u.page); i++ {
		d := u.snap.Devices[i]
		l := u.hist.cards[d.ID]
		row, col := (i-start)/cols, (i-start)%cols
		x, y := col*w, 2+row*h
		bg := rail
		fg := white
		if i == u.card {
			bg = focus
			fg = mint
		}
		st := bold(fg).Background(bg)
		header := fmt.Sprintf(" HCU %d  %s", d.ID, clip(d.Name, 11))
		stats := value(d.Temp, "C") + "  " + value(d.Power, "W") + " "
		c.put(x, y, st, strings.Repeat(" ", w-1))
		c.put(x, y, st, header)
		c.right(x, y, w-1, st, stats)
		n1 := (h - 1) / 2
		u.plot(c, x+1, y+1, w-3, n1, u.tr("Compute", "利用率"), percent(d.Util), l, 0, 100, mint)
		u.plot(c, x+1, y+n1+1, w-3, h-1-n1, "VRAM", gbRatio(d.Used, d.Total)+" GiB  "+percent(d.Memory), l, 1, 100, blue)
		for j := y; j < y+h; j++ {
			u.region(x, j, w, "device", i)
		}
	}
}

func (u *state) detailCharts(c canvas, y int, l *line, titles, readings [4]string, scales [4]float64) int {
	cols := 2
	h := min(9, (c.h-y-2)/2)
	if h < 2 {
		return y
	}
	w := (c.w - 5) / cols
	for i := range 4 {
		fg := [4]tcell.Color{mint, blue, gold, lilac}[i]
		u.plot(c, 1+(i%2)*(w+3), y+(i/2)*h, w, h, titles[i], readings[i], l, i, scales[i], fg)
	}
	return y + 2*h
}

func (u *state) cardDetails(c canvas) {
	d := u.snap.Devices[u.card]
	u.page = 1
	c.row(2, rail)
	label := fmt.Sprintf(" HCU %d  %s   %s", d.ID, d.Name, d.Bus)
	if d.PhysicalID != nil {
		label += fmt.Sprintf("  Physical HCU %d", *d.PhysicalID)
	}
	c.put(0, 2, bold(mint).Background(rail), label)
	if width(label)+width(d.DeviceID) < c.w-2 {
		c.right(0, 2, c.w-1, ink(muted).Background(rail), d.DeviceID)
	}
	c.put(1, 3, ink(white), fmt.Sprintf("VRAM %s MiB   Power %s W   Mode %s %s", ratio(d.Used, d.Total), ratio(d.Power, d.Cap), d.Mode, d.Perf))
	c.put(1, 4, ink(white), fmt.Sprintf("Temp %s  Hotspot %s  Memory %s  Core %s", value(d.Temp, "C"), value(d.Junction, "C"), value(d.MemTemp, "C"), value(d.Core, "C")))
	c.put(1, 5, ink(muted), fmt.Sprintf("SCLK %s  MCLK %s  Dec %s  Enc %s  %s", value(d.SCLK, " MHz"), value(d.MCLK, " MHz"), percent(d.Decode), percent(d.Encode), d.Health))
	versionGrid(c, 6, []versionField{{"Driver", cmp.Or(d.Driver, u.snap.System.Driver)}, {"VBIOS", d.VBIOS}})
	c.put(1, 7, ink(blue), "Firmware")
	c.put(11, 7, ink(white), elide(c, cmp.Or(d.FirmwareText(), "--"), c.w-12))
	y := u.detailCharts(c, 8, u.hist.cards[d.ID], [4]string{"HCU", "VRAM", "Temp", "Power"}, [4]string{percent(d.Util), percent(d.Memory), value(d.Temp, "C"), value(d.Power, "W")}, [4]float64{100, 100, 100, model.Get(d.Cap)})
	if c.h-y < 5 {
		return
	}
	c.row(y, rail)
	c.put(0, y, bold(mint).Background(rail), " TASKS   PID       USER        LOCAL MiB    COMMAND")
	for _, r := range u.rows {
		p := r.p
		if !p.Has(d.ID) {
			continue
		}
		y++
		if y >= c.h-2 {
			break
		}
		c.put(9, y, ink(white), strconv.Itoa(p.PID))
		c.put(19, y, ink(lilac), clip(p.User, 10))
		c.put(31, y, ink(blue), value(p.LocalVRAM(d.ID), ""))
		c.put(44, y, ink(white), p.Label())
	}
}

func (u *state) processDetails(c canvas) {
	p := u.rows[u.pos].p
	u.page = 1
	c.row(2, rail)
	c.put(1, 2, bold(mint).Background(rail), fmt.Sprintf("PID %d  %s  %s   PPID %d   %s", p.PID, p.Name, p.User, p.PPID, p.State))
	c.put(1, 3, ink(white), fmt.Sprintf("HCU %s   VRAM %s MiB   RSS %s GiB   Elapsed %s", model.DeviceString(p.Devices), value(p.VRAM, ""), gib(p.RSS), elapsed(p.Age)))
	c.put(1, 4, ink(muted), skip(p.Label(), u.skip))
	y := 5
	if len(p.Alloc) > 0 && c.h > 14 {
		var parts []string
		for _, a := range p.Alloc {
			status := "alloc"
			if a.Queued {
				status = "queue"
			}
			parts = append(parts, fmt.Sprintf("#%d %s MiB (%s)", a.Device, value(a.VRAM, ""), status))
		}
		c.put(1, y, ink(blue), strings.Join(parts, "   "))
		y++
	}
	y = u.detailCharts(c, y, u.hist.processes[who(p)], [4]string{"CPU", "VRAM", "HCU", "RSS"}, [4]string{percent(p.CPU), value(p.VRAM, " MiB"), percent(p.Util), value(p.RSS, " MiB")}, [4]float64{0, 0, 100, 0})
	if c.h-y < 4 {
		return
	}
	c.row(y, rail)
	c.put(1, y, bold(mint).Background(rail), u.tr("ANCESTORS", "父进程"))
	parent := p.PPID
	lookup := map[int]model.Process{}
	for _, a := range u.snap.Parents {
		lookup[a.PID] = a
	}
	for _, a := range u.snap.Processes {
		lookup[a.PID] = a
	}
	for y++; y < c.h-2 && parent > 0; y++ {
		a, ok := lookup[parent]
		if !ok {
			break
		}
		c.put(1, y, ink(muted), fmt.Sprintf("%7d   %s   %s", a.PID, a.User, a.Name))
		delete(lookup, parent)
		parent = a.PPID
	}
}
