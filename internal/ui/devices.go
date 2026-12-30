package ui

import (
	"fmt"
	"strconv"

	"github.com/gdamore/tcell/v2"
	"github.com/xujipm/hcutop/internal/model"
)

func (u *state) dashboard(c canvas) {
	y := 2
	if c.h == 11 {
		y = 1
	}
	y += u.versionBand(c, y)
	if c.h >= 16 {
		u.hostLine(c, y)
		y++
	}
	room := c.h - y - 2
	if len(u.snap.Devices) == 0 {
		c.put(1, y+1, ink(gold), u.tr("No matching device IDs", "未找到所选设备"))
		return
	}
	compact := u.Layout == "compact" || c.h < 19
	maxCards := max(1, room-4-min(5, max(1, room/4)))
	count := min(len(u.snap.Devices), maxCards)
	start := scroll(u.card, len(u.snap.Devices), count)
	u.deviceTable(c, y, start, count)
	if u.deviceFocus {
		u.page = count
	}
	y += count + 2
	space := c.h - 2 - y
	required := min(max(3, len(u.rows)), 9) + 2
	if u.Layout == "full" {
		required = 5
	}
	if !compact && space-required >= 4 && c.w >= 66 {
		height := min(8, space-required)
		u.overviewPlots(c, y, height)
		y += height
	}
	u.processTable(c, y, c.h-2-y)
}

func (u *state) deviceTable(c canvas, y, start, count int) {
	s := u.snap
	summary := model.Summarize(s.Devices)
	c.row(y, rail)
	title := u.tr(" DEVICES", " 设备")
	if u.devicesActive() {
		title = c.glyph("▸", ">") + title
	}
	if count < len(s.Devices) {
		title += fmt.Sprintf(" %d-%d/%d", start+1, start+count, len(s.Devices))
	}
	if s.IDSpace == "drm" {
		title += " [DRM]"
	}
	c.put(0, y, bold(mint).Background(rail), title)
	totals := "Avg " + percent(summary.Util) + "   VRAM " + gbRatio(summary.Used, summary.Total) + " GiB   " + power(summary.Power)
	if c.w >= 96 {
		totals += "   Peak " + value(summary.Peak, "C")
	}
	if width(totals)+width(title)+2 < c.w {
		c.right(0, y, c.w-1, ink(white).Background(rail), totals)
	}
	y++
	// Each column is enabled by width; the two live bars share spare cells.
	name, trend, mem, pwr, clk, pids := 11, 0, 0, 0, 0, 0
	if c.w >= 52 {
		pwr = 6
	}
	if c.w >= 62 {
		mem = 11
	}
	if c.w >= 76 {
		mem = 13
	}
	if c.w >= 86 {
		pwr = 10
	}
	if c.w >= 94 {
		pids = 5
	}
	if c.w >= 100 && u.Layout != "compact" {
		trend = min(26, 12+(c.w-100)/4)
	}
	if c.w >= 110 {
		clk = 7
	}
	available := c.w - 5 - trend - 12 - mem - 6 - pwr - clk - pids - 1
	for _, d := range s.Devices {
		name = max(name, min(width(d.Name)+1, 28, available-6))
	}
	bar := (available - name) / 2
	x := 5 + name
	mx := x + bar + 6 + trend
	memX := mx + bar + 6
	tx := memX + mem
	px := tx + 6
	cx := px + pwr
	hx := cx + clk
	hst := ink(muted)
	c.put(1, y, hst, "ID")
	c.put(5, y, hst, "MODEL")
	c.put(x, y, hst, "HCU")
	c.put(mx, y, hst, "VRAM")
	if trend > 0 {
		c.put(x+bar+6, y, hst, "HISTORY")
	}
	if mem > 0 {
		unit := "MiB"
		if mem < 13 {
			unit = "GiB"
		}
		c.right(memX, y, mem-1, hst, "VRAM "+unit)
	}
	c.right(tx, y, 5, hst, "TEMP")
	if pwr == 6 {
		c.right(px, y, 5, hst, "W")
	} else if pwr > 0 {
		c.right(px, y, 9, hst, "W/CAP")
	}
	if clk > 0 {
		c.right(cx, y, 6, hst, "MHz")
	}
	if pids > 0 {
		c.right(hx, y, 4, hst, "PIDS")
	}
	numProcesses := map[int]int{}
	for _, p := range s.Processes {
		for _, id := range p.Devices {
			numProcesses[id]++
		}
	}
	for i := start; i < start+count; i++ {
		y++
		d := s.Devices[i]
		u.region(0, y, c.w, "device", i)
		bg := night
		if u.deviceFocus && i == u.card {
			bg = focus
			c.row(y, bg)
			c.put(0, y, bold(mint).Background(bg), c.glyph("▸", ">"))
		} else if u.isolated != nil && d.ID == u.isolated.ID {
			c.put(0, y, bold(gold), "*")
		}
		styleOf := func(fg tcell.Color) style { return ink(fg).Background(bg) }
		c.put(1, y, styleOf(mint).Bold(true), strconv.Itoa(d.ID))
		c.put(5, y, styleOf(white), elide(c, d.Name, name-1))
		cc := mint
		if d.Util == nil {
			cc = muted
		}
		c.segment(x, y, bar, mint, bg, d.Util)
		c.right(x+bar, y, 5, styleOf(cc).Bold(true), percent(d.Util))
		if trend > 0 {
			c.spark(x+bar+6, y, trend-2, styleOf(mint), u.hist.cards[d.ID].values(0, trend-2))
		}
		mc := level(d.Memory, blue, 90, 98)
		c.segment(mx, y, bar, mc, bg, d.Memory)
		c.right(mx+bar, y, 5, styleOf(mc).Bold(true), percent(d.Memory))
		if mem > 0 {
			text := ratio(d.Used, d.Total)
			if mem < 13 {
				text = gbRatio(d.Used, d.Total)
			}
			c.right(memX, y, mem-1, styleOf(white), text)
		}
		c.right(tx, y, 5, styleOf(level(d.Temp, white, 78, 88)), value(d.Temp, "C"))
		if pwr > 0 {
			text := value(d.Power, "")
			if pwr > 6 {
				text = ratio(d.Power, d.Cap)
			}
			c.right(px, y, pwr-1, styleOf(white), text)
		}
		if clk > 0 {
			c.right(cx, y, 6, styleOf(muted), value(d.SCLK, ""))
		}
		if pids > 0 {
			text := "--"
			if s.ProcKnown() && !s.PartialProcesses {
				text = strconv.Itoa(numProcesses[d.ID])
			}
			c.right(hx, y, 4, styleOf(muted), text)
		}
	}
}
