package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/xujipm/hcutop/internal/model"
)

func (u *state) region(x, y, w int, action string, index int) {
	u.hits = append(u.hits, hit{x, y, w, action, index})
}

func (u *state) tr(en, zh string) string {
	if u.Chinese && !u.ASCII {
		return zh
	}
	return en
}

func (u *state) paint(screen tcell.Screen) {
	w, h := screen.Size()
	c := canvas{screen, w, h, u.ASCII, u.Mono}
	screen.SetStyle(c.mode(ink(white)))
	screen.Clear()
	screen.HideCursor()
	u.hits = u.hits[:0]
	if w < 44 || h < 11 {
		c.put(0, 0, bold(mint), "hcutop")
		c.put(0, 2, ink(white), fmt.Sprintf("%dx%d | resize to 44x11", w, h))
		c.put(0, 3, ink(muted), "q quit")
		screen.Show()
		return
	}
	u.header(c)
	if u.help {
		u.helpScreen(c)
		screen.Show()
		return
	}
	switch {
	case u.snap.Time.IsZero():
		c.put(2, 4, bold(mint), u.tr("Reading Hygon device metrics ...", "正在读取海光设备指标 ..."))
		if u.failure != "" {
			c.put(2, 4, bold(coral), u.tr("Waiting for a readable HCU          ", "尚未读到可用的海光设备       "))
			c.put(2, 5, ink(white), clip(u.failure, w-4))
			c.put(2, 7, ink(muted), "hcutop --doctor   /   hcutop --demo")
		}
	case u.detail == "device" && u.card < len(u.snap.Devices):
		u.cardDetails(c)
	case u.detail == "process" && u.pos < len(u.rows):
		u.processDetails(c)
	case u.tab == graphs:
		u.allCharts(c)
	case u.tab == users:
		u.userTable(c)
	case u.tab == tree:
		u.processTable(c, 2, c.h-4)
	case u.tab == system:
		u.systemPage(c)
	default:
		u.dashboard(c)
	}
	u.footer(c)
	screen.Show()
}

func (u *state) header(c canvas) {
	c.row(0, rail)
	brand := " hcutop "
	if c.w >= 72 {
		brand = " hcutop " + model.Version + " "
	}
	c.put(0, 0, chip(mint), brand)
	s := u.snap
	stateText, col := "LIVE", mint
	switch {
	case s.Source == "demo":
		stateText, col = "DEMO", gold
	case s.Source == "replay":
		stateText, col = "REPLAY", lilac
	case s.Time.IsZero():
		stateText, col = "WAIT", muted
	}
	if u.paused {
		stateText, col = "PAUSED", gold
	}
	if u.stale() {
		stateText, col = "STALE", coral
	}
	start := width(brand) + 2
	c.put(start, 0, bold(col).Background(rail), c.glyph("● ", "* ")+stateText)
	status := fmt.Sprintf("RO  %s", u.Interval)
	if c.w >= 72 {
		status = "READ ONLY   " + u.Interval.String()
	}
	if !s.Time.IsZero() {
		status += "   " + s.Time.Local().Format("15:04:05")
	}
	c.right(0, 0, c.w-1, bold(muted).Background(rail), status)
	edge := c.w - 1 - width(status) - 2
	if edge > start+10 {
		name := s.Host.Name
		if c.w >= 86 && s.Source != "" && s.Source != "demo" {
			name += "   " + s.Source + " / " + s.ProcSource
		}
		c.put(start+10, 0, ink(white).Background(rail), clip(name, edge-start-10))
	}
	if c.h == 11 && u.tab == overview && u.detail == "" && !u.help {
		return
	}
	labels := []string{u.tr("Overview", "总览"), u.tr("History", "趋势"), u.tr("Tree", "进程树"), u.tr("Users", "用户"), u.tr("System", "系统")}
	if c.w < 56 {
		labels = []string{"HCU", "Plot", "Tree", "User", "Sys"}
	}
	x := 0
	for i, title := range labels {
		label := fmt.Sprintf(" %d %s ", i+1, title)
		st := ink(muted)
		if u.tab == i {
			st = bold(mint).Background(focus)
		}
		c.put(x, 1, st, label)
		u.region(x, 1, width(label), "tab", i)
		x += width(label) + 1
	}
	if s.Time.IsZero() {
		return
	}
	label := fmt.Sprintf("%d HCU  /  %d PID", len(s.Devices), len(s.Processes))
	if !s.ProcKnown() {
		label = fmt.Sprintf("%d HCU  /  PID --", len(s.Devices))
	} else if s.PartialProcesses {
		label += " *"
	}
	if c.w >= 98 && s.Source != "demo" && s.Source != "replay" {
		label += "    " + fmt.Sprintf("%d ms", s.SampleMS)
	}
	if width(label) < c.w-x-1 {
		c.right(0, 1, c.w-1, ink(muted), label)
	}
}

func (u *state) stale() bool {
	return u.failure != "" || (!u.paused && !u.finished && !u.received.IsZero() && u.now.Sub(u.received) > max(6*time.Second, 2*u.Interval))
}

func (u *state) footer(c canvas) {
	y := c.h - 2
	s := u.snap
	st := ink(muted)
	text := ""
	switch {
	case u.search:
		text = " " + u.tr("Find", "查找") + " > " + u.query
		st = bold(gold)
		c.s.ShowCursor(min(c.w-1, width(text)), y)
	case u.sortPending:
		text = " o > n:HCU  u:User  p:PID  g:VRAM  s:Util  c:CPU  m:RSS  t:Time"
		st = bold(gold)
	case u.stale():
		text = " STALE  " + u.failure
		if u.failure == "" {
			text = " STALE  Waiting for the collector"
		}
		if !u.received.IsZero() {
			text += fmt.Sprintf("  (age %.0fs)", u.now.Sub(u.received).Seconds())
		}
		st = bold(coral)
	case u.paused:
		text = u.tr(" Paused   p to resume sampling", " 已暂停采集   p 继续")
		st = bold(gold)
	case u.finished && len(s.Warnings) == 0:
		text = u.tr(" End of replay   Last sample held", " 回放结束   已停留在最后一帧")
		st = bold(lilac)
	case len(s.Warnings) > 0:
		text = " ! " + strings.Join(s.Warnings, " | ")
		st = ink(gold)
	case u.detail != "":
		text = u.tr(" Esc back    Up/Down previous/next", " Esc 返回   上下键切换")
	case u.tab == graphs:
		text = fmt.Sprintf(" %s    %d samples max    z zoom", c.glyph("HCU ━  VRAM ┄", "HCU / VRAM"), u.Window)
	case u.tab == system:
		text = u.tr(" Versions from the current sample   -- unavailable", " 当前采样的环境与设备版本   -- 表示不可用")
	case len(u.tags) > 0 && u.canMark():
		if u.taggedOnly {
			text = u.tr(" * Marked only    v restore list    Space unmark", " * 只看标记    v 恢复列表    空格取消标记")
		} else {
			text = u.tr(" * Marked    v show marked only    Space toggle mark", " * 已标记    v 只看标记    空格添加或取消")
		}
		st = ink(gold)
	case s.Source == "demo":
		text = u.tr(" Synthetic data   No hardware access", " 模拟数据   未访问硬件")
	case s.Source == "replay":
		text = u.tr(" Offline replay   No hardware access", " 离线回放   未访问硬件")
	case s.Source != "":
		text = fmt.Sprintf(" IDs: %s   %s", s.IDSpace, u.tr("Unknown values are shown as --", "缺失指标显示为 --"))
	}
	c.put(0, y, st, clip(text, c.w))
	c.row(y+1, rail)
	type hint struct{ k, v string }
	keys := []hint{{"q", u.tr("Quit", "退出")}, {"?", u.tr("Help", "帮助")}}
	pause := hint{"p", u.tr("Pause", "暂停")}
	if u.paused {
		pause.v = u.tr("Resume", "继续")
	}
	back := hint{"Esc", u.tr("Back", "返回")}
	switch {
	case u.search:
		keys = []hint{{"Enter", u.tr("Apply", "应用")}, {"Esc", u.tr("Cancel", "取消")}, {"^U", u.tr("Clear", "清空")}}
	case u.tab == system:
		keys = append(keys, back, hint{"j/k", u.tr("Scroll", "滚动")}, hint{"PgUp/Dn", u.tr("Page", "翻页")}, pause)
	default:
		open := hint{"Enter", u.tr("Details", "详情")}
		find := hint{"s", u.tr("Find", "查找")}
		focus := hint{"d", u.tr("Devices", "设备")}
		if u.detail != "" {
			open = back
		} else if u.tab == users {
			open.v = u.tr("Filter", "筛选")
		}
		if u.devicesActive() {
			find = hint{"i", u.tr("Isolate", "筛选进程")}
			focus.v = u.tr("Processes", "进程")
			if u.tab == graphs {
				focus = hint{"z", u.tr("Zoom", "缩放")}
			}
		}
		keys = append(keys, open)
		if len(u.tags) > 0 && !u.devicesActive() && u.tab != users {
			label := u.tr("Marked only", "只看标记")
			if u.taggedOnly {
				label = u.tr("Restore list", "恢复列表")
			}
			keys = append(keys, hint{"v", label})
		}
		if u.canMark() {
			label := u.tr("Mark", "标记")
			if u.tags[u.selected] {
				label = u.tr("Unmark", "取消标记")
			}
			keys = append(keys, hint{"Space", label})
		}
		keys = append(keys, find, pause, focus, hint{"o", u.tr("Sort", "排序")}, hint{"t", u.tr("Tree", "进程树")}, hint{"+/-", u.tr("Rate", "频率")})
	}
	x := 1
	for _, k := range keys {
		if x+width(k.k)+1+width(k.v) > c.w {
			break
		}
		c.put(x, y+1, bold(mint).Background(rail), k.k)
		x += width(k.k) + 1
		c.put(x, y+1, ink(white).Background(rail), k.v)
		x += width(k.v) + 2
	}
}

func (u *state) hostLine(c canvas, y int) {
	h := u.snap.Host
	ram := model.Percent(h.RAM, h.Total)
	label := "RAM " + gbRatio(h.RAM, h.Total) + " GiB"
	cpu := "CPU " + percent(h.CPU)
	if c.w < 70 {
		c.put(1, y, ink(white), cpu+"   "+label)
		if len(h.Load) > 0 && c.w >= 53 {
			c.right(0, y, c.w-1, ink(muted), fmt.Sprintf("Load %.2f", h.Load[0]))
		}
		return
	}
	bar := min(22, (c.w-49)/4)
	c.put(1, y, bold(blue), "CPU")
	c.segment(5, y, bar, blue, night, h.CPU)
	c.right(6+bar, y, 4, ink(white), percent(h.CPU))
	x := 13 + bar
	c.put(x, y, bold(lilac), "RAM")
	c.segment(x+4, y, bar, lilac, night, ram)
	x += 5 + bar
	str := gbRatio(h.RAM, h.Total) + " GiB"
	c.put(x, y, ink(white), str)
	x += width(str) + 3
	if c.w >= 110 {
		swap := "SWAP " + gbRatio(h.Swap, h.SwapTotal) + " GiB"
		c.put(x, y, ink(muted), swap)
		x += width(swap) + 2
	}
	if len(h.Load) >= 3 {
		load := fmt.Sprintf("Load %.2f %.2f %.2f", h.Load[0], h.Load[1], h.Load[2])
		if width(load) > c.w-x-1 {
			load = fmt.Sprintf("Load %.2f", h.Load[0])
		}
		if width(load) <= c.w-x-1 {
			c.right(x, y, c.w-x-1, ink(muted), load)
		}
	}
}
