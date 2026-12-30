package ui

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/xujipm/hcutop/internal/model"
)

func (u *state) mouse(e *tcell.EventMouse) {
	old := u.clicks
	u.clicks = e.Buttons()
	x, y := e.Position()
	switch {
	case u.clicks&tcell.WheelUp != 0:
		u.move(-1)
		return
	case u.clicks&tcell.WheelDown != 0:
		u.move(1)
		return
	case u.clicks&tcell.Button1 == 0 || old&tcell.Button1 != 0:
		return
	}
	if u.help || u.search {
		return
	}
	for _, h := range slices.Backward(u.hits) {
		if y != h.y || x < h.x || x >= h.x+h.w {
			continue
		}
		switch h.action {
		case "tab":
			u.changeTab(h.index)
		case "device":
			u.card = h.index
			u.deviceFocus = true
			u.detail = "device"
		case "process":
			u.pos = h.index
			u.deviceFocus = false
			u.remember()
		case "user":
			u.uid = h.index
			u.enter()
		case "sort":
			if u.Sort.Column == model.Columns[h.index] {
				u.Sort.Reverse = !u.Sort.Reverse
			} else {
				u.Sort = model.Sort{Column: model.Columns[h.index]}
			}
			u.rebuild()
		}
		return
	}
}

// key returns true only when the viewer should close. It deliberately offers
// no way to send a signal or make any change to a workload.
func (u *state) key(e *tcell.EventKey) bool {
	if e.Key() == tcell.KeyCtrlC {
		return true
	}
	if u.search {
		switch e.Key() {
		case tcell.KeyEscape:
			u.query = u.previous
			u.search = false
		case tcell.KeyEnter:
			u.search = false
		case tcell.KeyCtrlU:
			u.query = ""
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if q := []rune(u.query); len(q) > 0 {
				u.query = string(q[:len(q)-1])
			}
		case tcell.KeyRune:
			if unicode.IsPrint(e.Rune()) && len(u.query) < 128 {
				u.query += string(e.Rune())
			}
		}
		u.pos = 0
		u.selected = identity{}
		u.rebuild()
		return false
	}
	if u.sortPending {
		u.sortPending = false
		if e.Key() == tcell.KeyRune {
			if i := strings.IndexRune("nupgscmt", unicode.ToLower(e.Rune())); i >= 0 {
				u.Sort = model.Sort{Column: model.Columns[i], Reverse: unicode.IsUpper(e.Rune())}
				u.rebuild()
				return false
			}
		}
	}
	switch e.Key() {
	case tcell.KeyEscape:
		switch {
		case u.help:
			u.help = false
		case u.detail != "":
			u.detail = ""
		case u.tab == system:
			u.changeTab(overview)
		case u.query != "" || u.user != "" || u.taggedOnly || u.isolated != nil:
			u.user = ""
			u.query = ""
			u.taggedOnly = false
			u.isolated = nil
			u.rebuild()
		case len(u.tags) > 0:
			u.tags = map[identity]bool{}
		case u.tab != overview:
			u.changeTab(overview)
		default:
			u.deviceFocus = false
			u.skip = 0
		}
	case tcell.KeyF1:
		u.help = !u.help
		u.helpOffset = 0
	case tcell.KeyF3:
		u.startSearch()
	case tcell.KeyUp, tcell.KeyBacktab:
		u.move(-1)
	case tcell.KeyDown, tcell.KeyTab:
		u.move(1)
	case tcell.KeyPgUp:
		u.move(-u.page)
	case tcell.KeyPgDn:
		u.move(u.page)
	case tcell.KeyHome:
		u.move(-100000)
	case tcell.KeyEnd:
		u.move(100000)
	case tcell.KeyLeft:
		u.skip = max(0, u.skip-6)
	case tcell.KeyRight:
		u.skip = min(4096, u.skip+6)
	case tcell.KeyEnter:
		u.enter()
	case tcell.KeyRune:
		ch := e.Rune()
		if ch == 'q' || ch == 'Q' {
			return true
		}
		if ch == '?' || ch == 'h' {
			u.help = !u.help
			u.helpOffset = 0
			return false
		}
		if u.help {
			if ch == 'j' {
				u.move(1)
			} else if ch == 'k' {
				u.move(-1)
			}
			return false
		}
		switch ch {
		case '1', '2', '3', '4', '5':
			u.changeTab(int(ch - '1'))
		case 'g':
			if u.tab == graphs {
				u.changeTab(overview)
			} else {
				u.changeTab(graphs)
			}
		case 't':
			if u.tab == tree {
				u.changeTab(overview)
			} else {
				u.changeTab(tree)
			}
		case 'u':
			if u.tab == users {
				u.changeTab(overview)
			} else {
				u.changeTab(users)
			}
		case 'd':
			if u.tab != overview || u.detail != "" {
				u.changeTab(overview)
				u.deviceFocus = true
			} else {
				u.deviceFocus = !u.deviceFocus
			}
		case 'j':
			u.move(1)
		case 'i':
			u.isolate()
		case 'k':
			u.move(-1)
		case '[':
			u.move(-u.page)
		case ']':
			u.move(u.page)
		case ' ':
			u.toggleTag()
		case 'v':
			if len(u.tags) > 0 {
				u.taggedOnly = !u.taggedOnly
				u.rebuild()
			}
		case 's':
			u.startSearch()
		case 'p':
			u.paused = !u.paused
		case 'o':
			u.sortPending = true
		case ',':
			u.cycleSort(-1)
		case '.':
			u.cycleSort(1)
		case '/':
			u.Sort.Reverse = !u.Sort.Reverse
			u.rebuild()
		case 'a':
			u.Layout = "auto"
		case 'c':
			u.Layout = "compact"
		case 'f':
			u.Layout = "full"
		case '-', '_':
			u.Interval = min(time.Minute, u.Interval+time.Second)
		case '+', '=':
			u.Interval = max(time.Second, u.Interval-time.Second)
		case 'z':
			u.Window = map[int]int{30: 60, 60: 120, 120: 180, 180: 30}[u.Window]
			if u.Window == 0 {
				u.Window = 60
			}
		case '^':
			u.skip = 0
		}
	}
	return false
}

func (u *state) startSearch() {
	u.help = false
	u.detail = ""
	u.deviceFocus = false
	if u.tab == graphs || u.tab == system {
		u.changeTab(overview)
	}
	u.previous = u.query
	u.search = true
}
