package ui

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
	"github.com/xujipm/hcutop/internal/model"
)

type style = tcell.Style

func rgb(hex int32) tcell.Color { return tcell.NewHexColor(hex) }

var (
	night     = rgb(0x101721)
	rail      = rgb(0x1a2736)
	focus     = rgb(0x213e50)
	white     = rgb(0xe4eef7)
	muted     = rgb(0x94aabd)
	lineColor = rgb(0x35485b)
	mint      = rgb(0x69e4c2)
	blue      = rgb(0x91b3ff)
	lilac     = rgb(0xc2a1fa)
	gold      = rgb(0xffca76)
	coral     = rgb(0xff8d87)
)

func ink(fg tcell.Color) style  { return tcell.StyleDefault.Foreground(fg).Background(night) }
func bold(fg tcell.Color) style { return ink(fg).Bold(true) }
func chip(bg tcell.Color) style { return bold(night).Background(bg) }
func level(v model.Value, normal tcell.Color, warning, high float64) tcell.Color {
	if v == nil {
		return muted
	}
	if *v >= high {
		return coral
	}
	if *v >= warning {
		return gold
	}
	return normal
}

type canvas struct {
	s           tcell.Screen
	w, h        int
	ascii, mono bool
}

func (c canvas) mode(st style) style {
	if !c.mono {
		return st
	}
	_, bg, attrs := st.Decompose()
	return tcell.StyleDefault.Attributes(attrs).Reverse(bg != night && bg != tcell.ColorDefault)
}

func (c canvas) glyph(utf, ascii string) string {
	if c.ascii {
		return ascii
	}
	return utf
}

func width(s string) int { return uniseg.StringWidth(s) }
func clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if len(s) <= w {
		return s
	}
	var b strings.Builder
	gs := uniseg.NewGraphemes(s)
	for gs.Next() {
		if gs.Width() > w {
			break
		}
		w -= gs.Width()
		b.WriteString(gs.Str())
	}
	return b.String()
}

func skip(s string, n int) string {
	g := uniseg.NewGraphemes(s)
	for n > 0 && g.Next() {
		n -= g.Width()
		s = s[len(g.Str()):]
	}
	return s
}

func (c canvas) put(x, y int, st style, str string) {
	if y < 0 || y >= c.h || x >= c.w || str == "" {
		return
	}
	if x < 0 {
		str = skip(str, -x)
		x = 0
	}
	if strings.IndexFunc(str, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		str = strings.Map(func(r rune) rune {
			if !unicode.IsPrint(r) {
				return ' '
			}
			return r
		}, str)
	}
	str = clip(str, c.w-x)
	if str != "" {
		c.s.PutStrStyled(x, y, str, c.mode(st))
	}
}

func (c canvas) row(y int, bg tcell.Color) {
	if y >= 0 && y < c.h {
		c.put(0, y, ink(white).Background(bg), strings.Repeat(" ", c.w))
	}
}

func (c canvas) right(x, y, w int, st style, s string) {
	s = clip(s, w)
	c.put(x+w-width(s), y, st, s)
}

func (c canvas) segment(x, y, w int, color, bg tcell.Color, v model.Value) {
	if w < 1 {
		return
	}
	track := c.glyph("▮", "-")
	if c.mono {
		track = c.glyph("·", "-")
	}
	if v == nil {
		c.put(x, y, ink(lineColor).Background(bg), strings.Repeat(c.glyph("·", "."), w))
		return
	}
	n := int(math.Round(max(0, min(100, *v)) * float64(w) / 100))
	if n == 0 && *v >= 1 {
		n = 1
	}
	if n == w && *v <= 99 && w > 1 {
		n--
	}
	c.put(x, y, ink(color).Background(bg), strings.Repeat(c.glyph("▮", "#"), n))
	c.put(x+n, y, ink(lineColor).Background(bg), strings.Repeat(track, w-n))
}

func (c canvas) spark(x, y, w int, st style, vs []float64) {
	ladder := []rune(c.glyph("·▁▂▃▄▅▆▇", ".:-=+*#@"))
	var b strings.Builder
	for _, v := range vs {
		if v < 0 {
			b.WriteByte(' ')
		} else {
			b.WriteRune(ladder[int(math.Round(min(v, 100)*.07))])
		}
	}
	c.put(x+w-len(vs), y, st, b.String())
}

func (c canvas) chart(x, y, w, h int, values []float64, scale float64, color tcell.Color) {
	if w < 1 || h < 1 || scale <= 0 {
		return
	}
	// One sample per column. Draw vertical joins at the right-hand sample. A
	// missing reading breaks the line, rather than creating a false drop to zero.
	for r := 0; r < h; r++ {
		if r == h-1 || r == h/2 && h >= 4 {
			c.put(x, y+r, ink(lineColor), strings.Repeat(c.glyph("·", "."), w))
		}
	}
	if len(values) > w {
		values = values[len(values)-w:]
	}
	start := x + w - len(values)
	prev := -1
	for i, v := range values {
		if v < 0 {
			prev = -1
			continue
		}
		z := int(math.Round(min(1, v/scale) * float64(h*4-1)))
		if prev < 0 {
			prev = z
		}
		lo, hi := min(prev, z), max(prev, z)
		for r := lo / 4; r <= hi/4; r++ {
			glyph := '|'
			if r == z/4 {
				glyph = '*'
			}
			if !c.ascii {
				glyph = 0x2800
				bit := [4]rune{0x40, 0x04, 0x02, 0x01}
				for n := max(lo, r*4); n <= min(hi, r*4+3); n++ {
					glyph |= bit[n%4]
				}
				glyph |= [4]rune{0x80, 0x20, 0x10, 0x08}[min(3, max(0, z-r*4))]
			}
			c.put(start+i, y+h-1-r, ink(color), string(glyph))
		}
		prev = z
	}
}

func value(v model.Value, unit string) string {
	if v == nil {
		return "--"
	}
	return fmt.Sprintf("%.0f%s", *v, unit)
}

func percent(v model.Value) string  { return value(v, "%") }
func ratio(a, b model.Value) string { return value(a, "") + "/" + value(b, "") }
func gib(v model.Value) string {
	if v == nil {
		return "--"
	}
	return fmt.Sprintf("%.1f", *v/1024)
}

func gbRatio(a, b model.Value) string {
	if a == nil || b == nil {
		return "--"
	}
	return fmt.Sprintf("%.0f/%.0f", *a/1024, *b/1024)
}

func power(v model.Value) string {
	if v == nil {
		return "--"
	}
	if *v >= 1000 {
		return fmt.Sprintf("%.2f kW", *v/1000)
	}
	return value(v, " W")
}

func elapsed(v model.Value) string {
	if v == nil {
		return "--"
	}
	n := int(*v)
	if n >= 86400 {
		return fmt.Sprintf("%dd%02dh", n/86400, n/3600%24)
	}
	return fmt.Sprintf("%02d:%02d:%02d", n/3600, n/60%60, n%60)
}
