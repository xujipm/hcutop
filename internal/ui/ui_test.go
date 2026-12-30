package ui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/xujipm/hcutop/internal/model"
	"github.com/xujipm/hcutop/internal/monitor"
)

func terminal(t testing.TB, w, h int) tcell.SimulationScreen {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(w, h)
	return screen
}

func render(u *state, screen tcell.Screen) string {
	u.paint(screen)
	w, h := screen.Size()
	var b strings.Builder
	for y := range h {
		for x := 0; x < w; {
			ch, _, cells := screen.Get(x, y)
			b.WriteString(ch)
			x += max(1, cells)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func keys(u *state, s string) {
	for _, ch := range s {
		u.key(tcell.NewEventKey(tcell.KeyRune, ch, tcell.ModNone))
	}
}

func press(u *state, k tcell.Key) { u.key(tcell.NewEventKey(k, 0, tcell.ModNone)) }
func TestLayout(t *testing.T) {
	u := newState(Config{})
	u.push(monitor.DemoFrame(0))
	for _, size := range [][2]int{{125, 36}, {80, 24}, {60, 16}, {44, 11}, {40, 9}} {
		w, h := size[0], size[1]
		screen := terminal(t, w, h)
		u.changeTab(overview)
		body := render(u, screen)
		if os.Getenv("HCUTOP_DUMP") != "" {
			fmt.Printf("=== %dx%d ===\n%s", w, h, body)
		}
		if w >= 44 {
			for _, want := range []string{"DEMO", "DEVICES", "PROCESSES", "PID", "q Quit"} {
				if !strings.Contains(body, want) {
					t.Errorf("%dx%d missing %q:\n%s", w, h, want, body)
				}
			}
			for _, line := range strings.Split(body, "\n") {
				if width(line) > w {
					t.Fatalf("overflow %d: %q", w, line)
				}
			}
			if w >= 80 && !strings.Contains(body, "41582") && h >= 30 {
				t.Fatal(body)
			}
		}
		for tab := overview; tab <= system; tab++ {
			u.changeTab(tab)
			render(u, screen)
			u.enter()
			render(u, screen)
			u.detail = ""
			u.help = true
			render(u, screen)
			u.help = false
		}
		u.user = ""
		u.rebuild()
	}
}

func TestMarksAreSessionLocal(t *testing.T) {
	sc := terminal(t, 100, 28)
	u := newState(Config{Chinese: true})
	u.push(monitor.DemoFrame(0))
	if u.Interval != time.Second {
		t.Fatal(u.Interval)
	}
	first := u.selected
	keys(u, " j ")
	second := u.selected
	if first == second || len(u.tags) != 2 || len(u.rows) != 8 {
		t.Fatal(u.tags)
	}
	b := render(u, sc)
	if !strings.Contains(b, "* 已标记 2") || !strings.Contains(b, "v 只看标记") || !strings.Contains(b, "Space 取消标记") {
		t.Fatal(b)
	}
	keys(u, "v")
	u.push(monitor.DemoFrame(1))
	keys(u, "op")
	b = render(u, sc)
	if !strings.Contains(b, "v 恢复列表") || len(u.rows) != 2 || len(u.snap.Processes) != 8 || len(u.snap.Devices) != 8 {
		t.Fatal(b)
	}
	for _, r := range u.rows {
		if id := who(r.p); id != first && id != second {
			t.Fatal("unmarked row in filter", r)
		}
	}
	keys(u, "v")
	if len(u.rows) != 8 || len(u.tags) != 2 {
		t.Fatal("marks lost")
	}
	keys(u, "v ")
	if len(u.rows) != 1 || len(u.tags) != 1 {
		t.Fatal("unmark in filtered view")
	}
	press(u, tcell.KeyEscape)
	if u.taggedOnly || len(u.rows) != 8 || len(u.tags) != 1 {
		t.Fatal("Esc should clear filters first")
	}
	press(u, tcell.KeyEscape)
	if len(u.tags) != 0 {
		t.Fatal("Esc should clear marks")
	}
	keys(u, "d ")
	if len(u.tags) != 0 || strings.Contains(render(u, sc), "Space 标记") {
		t.Fatal("device focus should not mark a process")
	}
	keys(u, "d v")
	if !u.taggedOnly {
		t.Fatal("expected filtered view")
	}
	fresh := newState(Config{})
	fresh.push(u.snap)
	if len(fresh.tags) != 0 || len(fresh.rows) != 8 {
		t.Fatal("marks leaked into a new session")
	}
	missing := monitor.DemoFrame(2)
	missing.Processes = nil
	u.push(missing)
	if u.taggedOnly || len(u.tags) != 0 {
		t.Fatal("marks retained after processes disappeared")
	}
}

func TestMarkHintsAndDetailsFollowTheSelectedView(t *testing.T) {
	sc := terminal(t, 100, 28)
	u := newState(Config{})
	u.push(monitor.DemoFrame(0))
	footer := func() string {
		return strings.Split(render(u, sc), "\n")[27]
	}
	keys(u, " j v5")
	if s := footer(); !strings.Contains(s, "p Pause") || strings.Contains(s, "Enter") || strings.Contains(s, "Space") {
		t.Fatal(s)
	}
	keys(u, "p")
	if s := footer(); !strings.Contains(s, "p Resume") {
		t.Fatal(s)
	}
	keys(u, "p1")
	press(u, tcell.KeyEnter)
	if s := footer(); !strings.Contains(s, "Esc Back") || !strings.Contains(s, "Space Unmark") || strings.Contains(s, "Enter") {
		t.Fatal(s)
	}
	selected := u.selected
	keys(u, " ")
	if u.detail != "" || len(u.rows) != 1 || u.selected == selected {
		t.Fatal("switched to an unrelated worker in the detail view")
	}
	keys(u, "t")
	press(u, tcell.KeyHome)
	if s := footer(); !u.rows[u.pos].ancestor || strings.Contains(s, "Space") || !strings.Contains(s, "v Restore list") {
		t.Fatal(s)
	}
}

func TestInteraction(t *testing.T) {
	u := newState(Config{})
	u.push(monitor.DemoFrame(1))
	screen := terminal(t, 120, 36)
	keys(u, "t")
	if !strings.Contains(render(u, screen), "torchrun") {
		t.Fatal("missing ancestor")
	}
	keys(u, "1sserve")
	press(u, tcell.KeyEnter)
	if len(u.rows) != 3 || u.rows[0].p.User != "serve" {
		t.Fatal(u.rows)
	}
	keys(u, " v")
	if len(u.rows) != 1 {
		t.Fatal("tag filter")
	}
	who := u.selected
	u.push(monitor.DemoFrame(2))
	if u.selected != who {
		t.Fatal("lost tagged PID")
	}
	press(u, tcell.KeyEnter)
	if !strings.Contains(render(u, screen), "ANCESTORS") {
		t.Fatal("details")
	}
	press(u, tcell.KeyEscape)
	press(u, tcell.KeyEscape)
	keys(u, "oc")
	if u.Sort.Column != "cpu" || u.Sort.Reverse {
		t.Fatal(u.Sort)
	}
	keys(u, "/")
	if !u.Sort.Reverse {
		t.Fatal("sort order")
	}
	keys(u, "d")
	press(u, tcell.KeyEnter)
	if !strings.Contains(render(u, screen), "Hotspot") {
		t.Fatal("device details")
	}
	keys(u, "2")
	if !strings.Contains(render(u, screen), "Compute") {
		t.Fatal("plot")
	}
	keys(u, "4")
	press(u, tcell.KeyEnter)
	if u.tab != overview || u.user == "" {
		t.Fatal("user drilldown")
	}
	keys(u, "?")
	if !strings.Contains(render(u, screen), "KEYBOARD") {
		t.Fatal("help")
	}
	keys(u, "?p")
	if !u.paused {
		t.Fatal("pause")
	}
	u.failure = "timeout"
	if !strings.Contains(render(u, screen), "STALE") {
		t.Fatal("stale marker")
	}
}

func TestEmptyAndChinese(t *testing.T) {
	sc := terminal(t, 80, 24)
	u := newState(Config{Chinese: true})
	var s model.Snapshot
	s.Time = time.Now()
	s.Source = "sysfs"
	s.ProcSource = "unavailable"
	s.Devices = []model.Device{{ID: 5, Name: "海光 K100"}}
	u.push(s)
	if !strings.Contains(render(u, sc), "无法读取进程数据") {
		t.Fatal(render(u, sc))
	}
	u.ASCII = true
	if !strings.Contains(render(u, sc), "Process data unavailable") {
		t.Fatal("ASCII fallback")
	}
	s.ProcSource = "kfd"
	u.push(s)
	if !strings.Contains(render(u, sc), "No visible HCU processes") {
		t.Fatal("idle")
	}
}

type stuck struct {
	calls   atomic.Int32
	entered chan struct{}
}

func (s *stuck) Read(ctx context.Context) (model.Snapshot, error) {
	if s.calls.Add(1) == 1 {
		close(s.entered)
	}
	<-ctx.Done()
	return model.Snapshot{}, ctx.Err()
}

func TestQuitWhileBlocked(t *testing.T) {
	sc := terminal(t, 80, 24)
	slow := &stuck{entered: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- runScreen(t.Context(), sc, slow, Config{Interval: time.Millisecond}) }()
	select {
	case <-slow.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("no reader")
	}
	for _, ch := range "rrpp+++rq" {
		sc.InjectKey(tcell.KeyRune, ch, 0)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("UI blocked")
	}
	if slow.calls.Load() != 1 {
		t.Fatal("overlapping reads")
	}
}
