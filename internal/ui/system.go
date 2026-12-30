package ui

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/xujipm/hcutop/internal/model"
)

type versionField struct{ label, value string }

func elide(c canvas, s string, w int) string {
	if width(s) <= w {
		return s
	}
	if w < 1 {
		return ""
	}
	return clip(s, w-1) + c.glyph("…", "~")
}

// Compare the full component list before abbreviating it. Identical SMC
// versions do not imply identical firmware across the rest of the board.
func (u *state) common(get func(model.Device) string) string {
	var value string
	missing := false
	for _, d := range u.snap.Devices {
		v := get(d)
		if v == "" {
			missing = true
			continue
		}
		if value != "" && v != value {
			return u.tr("mixed", "不同")
		}
		value = v
	}
	if value != "" && missing {
		return u.tr("partial", "部分缺失")
	}
	return value
}

func (u *state) versionBand(c canvas, y int) int {
	s := u.snap.System
	driver := versionField{"Driver", u.common(func(d model.Device) string { return cmp.Or(d.Driver, s.Driver) })}
	dtk := versionField{"DTK", s.DTK}
	smi := versionField{"hy-smi", s.SMI}
	kernel := versionField{"Kernel", s.Kernel}
	hal := versionField{"HYHAL", s.HYHAL}
	os := versionField{"OS", s.OS}
	vbios := versionField{"VBIOS", u.common(func(d model.Device) string { return d.VBIOS })}
	fw := versionField{"Firmware", u.common(model.Device.FirmwareText)}
	if len(u.snap.Devices) > 0 {
		d := u.snap.Devices[0]
		if len(d.Firmware) > 1 && fw.value == d.FirmwareText() {
			first, _, _ := strings.Cut(fw.value, "  ")
			fw.value = fmt.Sprintf("%s +%d", first, len(d.Firmware)-1)
		}
	}
	wide := [][]versionField{{driver, dtk, smi, kernel}, {os, hal, vbios, fw}}
	_, _, spare := gridWidths(c.w, wide)
	switch {
	case c.w >= 104 && (spare >= 0 || c.h < 13):
		versionGrid(c, y, wide...)
		return 2
	case c.w >= 70 && c.h >= 13:
		// Give distro kernels (e.g. openEuler or Kylin) a wider column.
		versionGrid(c, y, []versionField{driver, dtk, smi, hal})
		versionGrid(c, y+1, []versionField{kernel, os}, []versionField{vbios, fw})
		return 3
	default:
		// A 44x11 terminal still has two rows for the core platform
		// information and at least one row for both cards and processes.
		versionGrid(c, y, []versionField{driver, dtk})
		versionGrid(c, y+1, []versionField{smi, kernel})
		if c.h >= 16 {
			versionGrid(c, y+2, []versionField{os, hal})
			versionGrid(c, y+3, []versionField{vbios, fw})
			return 4
		}
		return 2
	}
}

func gridWidths(columns int, rows [][]versionField) ([]int, []int, int) {
	n := len(rows[0])
	labels, values := make([]int, n), make([]int, n)
	remaining := columns - 2 - 3*(n-1)
	for _, row := range rows {
		for i, f := range row {
			labels[i] = max(labels[i], width(f.label)+1)
			values[i] = max(values[i], width(cmp.Or(f.value, "--")))
		}
	}
	for i := range n {
		remaining -= labels[i] + values[i]
	}
	return labels, values, remaining
}

// Align related fields vertically. Give up padding before shortening any
// value, then consume space from the longest values first.
func versionGrid(c canvas, y int, rows ...[]versionField) {
	labels, values, remaining := gridWidths(c.w, rows)
	n := len(labels)
	for remaining < 0 {
		largest := 0
		for i := range n {
			if values[i] > values[largest] {
				largest = i
			}
		}
		values[largest]--
		remaining++
	}
	for j, row := range rows {
		x := 1
		for i, f := range row {
			if i > 0 {
				c.put(x-2, y+j, ink(lineColor), c.glyph("│", "|"))
			}
			c.put(x, y+j, ink(muted), f.label)
			st := bold(white)
			if f.value == "" {
				st = ink(muted)
			}
			if f.value == "mixed" || f.value == "不同" || f.value == "partial" || f.value == "部分缺失" {
				st = bold(gold)
			}
			pad := remaining / n
			if i < remaining%n {
				pad++
			}
			x += labels[i]
			c.put(x, y+j, st, elide(c, cmp.Or(f.value, "--"), values[i]+pad))
			x += values[i] + pad + 3
		}
	}

}

// systemPage reads only the displayed snapshot. Wrap long distro IDs,
// kernel releases and component lists instead of eliding them as in the band.
func (u *state) systemPage(c canvas) {
	type line struct {
		label, value, source string
		title                bool
	}
	var lines []line
	heading := func(label string) { lines = append(lines, line{label: label, title: true}) }
	add := func(label, value, source string) {
		value = model.Clean(cmp.Or(value, "--"), 8192)
		if source != "" && width(value)+width(source)+20 > c.w {
			value += "  (" + source + ")"
			source = ""
		}
		for value != "" {
			part := clip(value, c.w-16)
			if len(part) < len(value) {
				if i := strings.LastIndexByte(part, ' '); i > len(part)/2 {
					part = part[:i]
				}
			}
			if part == "" {
				break
			}
			lines = append(lines, line{label: label, value: part, source: source})
			value = strings.TrimLeft(value[len(part):], " ")
			label, source = "", ""
		}
	}
	s := u.snap.System
	heading(u.tr("SYSTEM", "系统信息"))
	add("OS", s.OS, "")
	add("Kernel", s.Kernel, "")
	add("Driver", s.Driver, s.DriverSource)
	add("DTK", s.DTK, s.DTKSource)
	add("hy-smi", s.SMI, s.SMISource)
	add("HYHAL", s.HYHAL, s.HYHALSource)
	heading(u.tr("DEVICE VERSIONS", "设备版本"))
	for _, d := range u.snap.Devices {
		dev := fmt.Sprintf("%-16s  PCI %s", d.Name, cmp.Or(d.Bus, "--"))
		if d.DeviceID != "" {
			dev += "   ID " + d.DeviceID
		}
		if d.Driver != "" && d.Driver != s.Driver {
			dev += "   Driver " + d.Driver
		}
		add(fmt.Sprintf("HCU %d", d.ID), dev+"   VBIOS "+cmp.Or(d.VBIOS, "--"), "")
		add("Firmware", d.FirmwareText(), "")
	}
	u.page = c.h - 4
	u.systemOffset = min(u.systemOffset, max(0, len(lines)-u.page))
	for i := u.systemOffset; i < min(len(lines), u.systemOffset+u.page); i++ {
		y := 2 + i - u.systemOffset
		l := lines[i]
		if l.title {
			c.row(y, rail)
			c.put(1, y, bold(mint).Background(rail), l.label)
			if i == 0 {
				c.right(0, y, c.w-1, ink(muted).Background(rail), "hcutop "+model.Version)
			}
			continue
		}
		st := ink(white)
		labelStyle := bold(blue)
		if l.label == "Firmware" || l.label == "" {
			st = ink(muted)
			labelStyle = ink(muted)
		}
		if strings.HasPrefix(l.label, "HCU ") {
			labelStyle = bold(mint)
		}
		c.put(2, y, labelStyle, l.label)
		c.put(15, y, st, l.value)
		if l.source != "" {
			c.right(0, y, c.w-2, ink(muted), l.source)
		}
	}
	if len(lines) > u.page {
		top := 2 + u.systemOffset*u.page/len(lines)
		end := 2 + (u.systemOffset+u.page)*u.page/len(lines)
		for y := top; y < max(top+1, end); y++ {
			c.put(c.w-1, y, ink(mint), c.glyph("┃", "|"))
		}
	}
}
