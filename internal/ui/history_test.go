package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/xujipm/hcutop/internal/model"
	"github.com/xujipm/hcutop/internal/monitor"
)

func TestWindowAndGaps(t *testing.T) {
	var line line
	for n := range 3*historyLen + 5 {
		line.add(point{busy: float64(n), heat: float64(n + 20)})
	}
	if len(line.points) != historyLen || !slices.Equal(line.values(0, 3), []float64{542, 543, 544}) || line.values(2, historyLen+1)[0] != 385 {
		t.Fatal("chronological history was lost after wrapping")
	}
	values := compress([]float64{0, 10, -1, 30, 40, 50, 60, 70, 80}, 3)
	if !slices.Equal(values, []float64{-1, 40, 70}) {
		t.Fatal(values)
	}
	var h history
	for i := range 220 {
		s := monitor.DemoFrame(i)
		s.Time = time.Unix(int64(2*i), 0)
		h.add(s)
	}
	if len(h.times) != historyLen || h.span(30) != "58s" || h.span(180) != "5m58s" {
		t.Fatal(h.span(30), h.span(180))
	}
	s := monitor.DemoFrame(220)
	s.Devices[0].Bus = "0000:aa:00.0"
	h.add(s)
	if len(h.times) != 1 || len(h.cards[0].points) != 1 {
		t.Fatal("reused card number has the previous card's history")
	}
}

func TestCardFocusAndPIDReuse(t *testing.T) {
	u := newState(Config{})
	keys(u, "i")
	s := monitor.DemoFrame(0)
	u.push(s)
	keys(u, "djjjji")
	if u.deviceFocus || u.isolated == nil || u.isolated.ID != 4 || len(u.rows) != 2 || len(u.snap.Devices) != 8 || !strings.Contains(u.filterLabel(), "HCU=4") {
		t.Fatal("single-card filter")
	}
	for _, r := range u.rows {
		if !r.p.Has(4) {
			t.Fatal(r)
		}
	}
	keys(u, "i")
	if u.isolated != nil || len(u.rows) != 8 {
		t.Fatal("reset filter")
	}
	keys(u, " i")
	old := u.selected
	press(u, tcell.KeyEnter)
	if u.detail != "process" || !u.tags[old] {
		t.Fatal("no marked PID")
	}
	s = monitor.DemoFrame(1)
	for j, p := range s.Processes {
		if p.PID == old.pid {
			s.Processes[j].Start++
		}
	}
	s.Devices[u.isolated.ID].Bus = "0000:88:03.3"
	u.push(s)
	if u.isolated != nil || u.detail != "" || len(u.tags) > 0 || u.hist.processes[old] != nil {
		t.Fatal("stale selection survived device or PID replacement")
	}
	keys(u, "iz")
	if u.isolated == nil || u.Window != 30 {
		t.Fatal("process to card")
	}
	press(u, tcell.KeyEscape)
	if u.isolated != nil {
		t.Fatal("Esc left a filter in place")
	}
}

func TestMouseAndUnknownCounts(t *testing.T) {
	sc := terminal(t, 122, 36)
	u := newState(Config{})
	s := model.Snapshot{Time: time.Now(), Source: "hy-smi", IDSpace: "hy-smi", ProcSource: "hy-smi",
		Devices: []model.Device{{ID: 1, Name: "K100_AI"}}, Processes: []model.Process{{PID: 4010203, Name: "worker"}}}
	s.Normalize()
	u.push(s)
	grid := render(u, sc)
	lines := strings.Split(grid, "\n")
	deviceLine := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, "K100_AI") })
	if !strings.Contains(grid, "4010203") || !s.PartialProcesses || deviceLine < 0 || !strings.HasSuffix(strings.TrimSpace(lines[deviceLine]), "--") {
		t.Fatal(grid)
	}
	click := func(action string, index int) {
		t.Helper()
		for _, h := range u.hits {
			if h.action == action && h.index == index {
				u.mouse(tcell.NewEventMouse(h.x, h.y, tcell.Button1, 0))
				u.mouse(tcell.NewEventMouse(h.x, h.y, tcell.ButtonNone, 0))
				render(u, sc)
				return
			}
		}
		t.Fatalf("missing click target %s", action)
	}
	click("sort", slices.Index(model.Columns, "pid"))
	if u.Sort.Column != "pid" {
		t.Fatal(u.Sort)
	}
	click("tab", graphs)
	click("device", 0)
	if u.tab != graphs || u.detail != "device" {
		t.Fatal(u.detail)
	}
}
