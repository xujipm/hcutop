package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/xujipm/hcutop/internal/model"
)

func (u *state) processTable(c canvas, y, h int) {
	if h < 3 {
		return
	}
	page := h - 2
	if !u.devicesActive() {
		u.page = page
	}
	start := scroll(u.pos, len(u.rows), page)
	title := u.tr(" PROCESSES", " 进程")
	if u.tab == tree {
		title = u.tr(" PROCESS TREE", " 进程树")
	}
	if !u.devicesActive() {
		title = c.glyph("▸", ">") + title
	}
	if len(u.rows) > page {
		title += fmt.Sprintf(" %d-%d/%d", start+1, start+page, len(u.rows))
	} else {
		title += fmt.Sprintf(" %d", len(u.rows))
	}
	sort := strings.ToUpper(u.Sort.Column)
	if u.Sort.Descending() {
		sort += c.glyph(" ↓", " desc")
	} else {
		sort += c.glyph(" ↑", " asc")
	}
	c.row(y, rail)
	titleStyle := bold(mint).Background(rail)
	c.put(0, y, titleStyle, title)
	c.right(0, y, c.w-1, titleStyle, sort)
	filter := u.filterLabel()
	free := c.w - width(title) - width(sort) - 6
	if free > 0 && filter != "" {
		c.put(width(title)+3, y, ink(gold).Background(rail), clip(filter, free))
	}
	y++
	// PID, owner and command are always available, even on a narrow SSH TTY.
	type column struct {
		key, label string
		w          int
	}
	ids, owner := 5, 9
	if c.w >= 100 {
		ids = 7
		owner = 12
	}
	if c.w < 57 {
		owner = 6
	}
	columns := []column{{"device", "HCU", ids}, {"pid", "PID", 9}, {"user", "USER", owner}, {"vram", "MiB", 8}}
	if c.w >= 61 {
		columns = append(columns, column{"util", "HCU%", 6})
	}
	if c.w >= 52 {
		columns = append(columns, column{"cpu", "CPU%", 8})
	}
	if c.w >= 72 {
		columns = append(columns, column{"rss", "RSS GiB", 9})
	}
	if c.w >= 84 {
		columns = append(columns, column{"time", "ELAPSED", 10})
	}
	x := 2
	for _, col := range columns {
		st := ink(muted)
		if col.key == u.Sort.Column {
			st = bold(mint)
		}
		if col.key == "user" || col.key == "device" {
			c.put(x, y, st, col.label)
		} else {
			c.right(x, y, col.w-2, st, col.label)
		}
		u.region(x, y, col.w, "sort", slices.Index(model.Columns, col.key))
		x += col.w
	}
	c.put(x, y, ink(muted), "COMMAND")
	if len(u.rows) == 0 {
		msg := u.tr("No visible HCU processes", "当前没有可见的海光进程")
		switch {
		case u.snap.ProcSource == "disabled":
			msg = u.tr("Process collection disabled", "已关闭进程采集")
		case !u.snap.ProcKnown():
			msg = u.tr("Process data unavailable", "无法读取进程数据")
		case u.query != "" || u.user != "" || u.isolated != nil:
			msg = u.tr("No matches   Esc clears filters", "没有匹配的进程   Esc 清除筛选")
		}
		c.put(2, y+1, ink(muted), msg)
		return
	}
	for i := start; i < min(start+page, len(u.rows)); i++ {
		row := u.rows[i]
		p := row.p
		y++
		u.region(0, y, c.w, "process", i)
		bg := night
		isSelected := i == u.pos && !u.devicesActive()
		if isSelected {
			bg = focus
			c.row(y, bg)
			c.put(0, y, bold(mint).Background(bg), c.glyph("▸", ">"))
		}
		if u.tags[who(p)] {
			c.put(1, y, bold(gold).Background(bg), "*")
		}
		x = 2
		for _, col := range columns {
			var str string
			fg := white
			switch col.key {
			case "device":
				str = model.DeviceString(p.Devices)
				fg = mint
				if row.ancestor {
					str = "-"
				}
			case "pid":
				str = strconv.Itoa(p.PID)
			case "user":
				str = p.User
				fg = lilac
			case "vram":
				str = value(p.VRAM, "")
				fg = blue
			case "util":
				str = percent(p.Util)
				fg = mint
			case "cpu":
				str = percent(p.CPU)
			case "rss":
				str = gib(p.RSS)
			case "time":
				str = elapsed(p.Age)
			}
			if row.ancestor || str == "--" {
				fg = muted
			}
			st := ink(fg).Background(bg)
			if col.key == "user" || col.key == "device" {
				if width(str) >= col.w {
					str = clip(str, col.w-2) + c.glyph("…", "~")
				}
				c.put(x, y, st, str)
			} else {
				if width(str) > col.w-2 {
					str = clip(str, col.w-3) + c.glyph("…", "~")
				}
				c.right(x, y, col.w-2, st, str)
			}
			x += col.w
		}
		cmd := p.Label()
		st := ink(white).Background(bg)
		if row.ancestor {
			st = ink(muted).Background(bg)
		}
		if isSelected {
			st = st.Bold(true)
		}
		if cmd == "" {
			cmd = "?"
		}
		c.put(x, y, st, skip(row.prefix+cmd, u.skip))
	}
}

func (u *state) userTable(c canvas) {
	u.page = c.h - 6
	c.row(2, rail)
	c.put(1, 2, bold(mint).Background(rail), u.tr("USERS   Enter to isolate an owner", "用户   回车筛选该用户的进程"))
	nameWidth := max(10, min(22, c.w-38))
	head := []string{"USER", "PIDS", "HCU", "VRAM MiB", "CPU%", "RSS GiB"}
	offsets := []int{2, nameWidth + 2, nameWidth + 8, nameWidth + 14, nameWidth + 25, nameWidth + 34}
	for i, label := range head {
		if offsets[i]+len(label) <= c.w {
			c.put(offsets[i], 3, ink(muted), label)
		}
	}
	start := scroll(u.uid, len(u.accounts), u.page)
	if len(u.accounts) == 0 {
		msg := "No matching processes"
		if !u.snap.ProcKnown() {
			msg = "Process data unavailable"
		}
		c.put(2, 4, ink(muted), msg)
	}
	for i := start; i < min(start+u.page, len(u.accounts)); i++ {
		a := u.accounts[i]
		y := 4 + i - start
		bg := night
		if i == u.uid {
			bg = focus
			c.row(y, bg)
			c.put(0, y, bold(mint).Background(bg), c.glyph("▸", ">"))
		}
		u.region(0, y, c.w, "user", i)
		for j, text := range []string{clip(a.name, nameWidth-1), strconv.Itoa(a.count), strconv.Itoa(len(a.devices)), value(a.mem, ""), percent(a.cpu), gib(a.rss)} {
			if offsets[j]+len(head[j]) > c.w {
				continue
			}
			fg := []tcell.Color{lilac, white, mint, blue, white, white}[j]
			c.put(offsets[j], y, ink(fg).Background(bg), text)
		}
		if c.w >= 82 {
			ids := make([]int, 0, len(a.devices))
			for id := range a.devices {
				ids = append(ids, id)
			}
			slices.Sort(ids)
			c.put(nameWidth+47, y, ink(muted).Background(bg), "HCU "+model.DeviceString(ids))
		}
	}
}
