package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/xujipm/hcutop/internal/model"
	"github.com/xujipm/hcutop/internal/monitor"
)

const DefaultInterval = time.Second

type Config struct {
	Interval             time.Duration
	Sort                 model.Sort
	ASCII, Mono, NoMouse bool
	Layout               string
	Chinese              bool
	Window               int
}

const (
	overview = iota
	graphs
	tree
	users
	system
)

type procRow struct {
	p        model.Process
	prefix   string
	ancestor bool
}

type userRow struct {
	name          string
	count         int
	devices       map[int]bool
	mem, cpu, rss model.Value
}

type hit struct {
	x, y, w int
	action  string
	index   int
}

type state struct {
	Config
	snap                      model.Snapshot
	hist                      history
	now                       time.Time
	received                  time.Time
	failure                   string
	failures                  int
	paused, finished, loading bool
	tab                       int
	help                      bool
	helpOffset                int
	systemOffset              int
	detail                    string
	deviceFocus               bool
	card                      int
	isolated                  *model.Device
	pos                       int
	uid                       int
	skip                      int
	page                      int
	selected                  identity
	tags                      map[identity]bool
	taggedOnly                bool
	search, sortPending       bool
	query, previous, user     string
	rows                      []procRow
	accounts                  []userRow
	hits                      []hit
	clicks                    tcell.ButtonMask
}

func newState(cfg Config) *state {
	if cfg.Sort.Column == "" {
		cfg.Sort.Column = "vram"
	}
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultInterval
	}
	if cfg.Window <= 0 {
		cfg.Window = historyLen
	}
	return &state{Config: cfg, now: time.Now(), tags: map[identity]bool{}, page: 1}
}

func (u *state) push(s model.Snapshot) {
	if u.snap.Time.IsZero() && s.Source == "demo" {
		// Only synthetic data gets a pre-filled history.
		for i := -historyLen + 1; i < 0; i++ {
			d := monitor.DemoFrame(i)
			d.Time = s.Time.Add(time.Duration(i) * u.Interval)
			d.Devices = slices.DeleteFunc(d.Devices, func(dev model.Device) bool {
				return !slices.ContainsFunc(s.Devices, func(current model.Device) bool { return current.ID == dev.ID })
			})
			if !s.ProcKnown() {
				d.Processes = nil
			}
			u.hist.add(d)
		}
	}
	id := -1
	if u.card < len(u.snap.Devices) {
		id = u.snap.Devices[u.card].ID
	}
	if prev := u.isolated; prev != nil {
		if s.IDSpace != u.snap.IDSpace || !slices.ContainsFunc(s.Devices, func(d model.Device) bool {
			return d.ID == prev.ID && d.Bus == prev.Bus
		}) {
			u.isolated = nil
		}
	}
	u.snap = s
	u.received = time.Now()
	u.now = u.received
	u.failure = ""
	u.failures = 0
	u.hist.add(s)
	valid := map[identity]bool{}
	for _, p := range s.Processes {
		valid[who(p)] = true
	}
	for k := range u.tags {
		if !valid[k] {
			delete(u.tags, k)
		}
	}
	if len(u.tags) == 0 {
		u.taggedOnly = false
	}
	u.card = max(0, slices.IndexFunc(s.Devices, func(d model.Device) bool { return d.ID == id }))
	if u.detail == "device" && id >= 0 && !slices.ContainsFunc(s.Devices, func(d model.Device) bool { return d.ID == id }) {
		u.detail = ""
	}
	if u.detail == "process" && !valid[u.selected] && !slices.ContainsFunc(s.Parents, func(p model.Process) bool { return who(p) == u.selected }) {
		u.detail = ""
	}
	u.rebuild()
}

func (u *state) rebuild() {
	f := model.Filter{Query: u.query, User: u.user}
	if u.isolated != nil {
		f.Devices = map[int]bool{u.isolated.ID: true}
	}
	ps := make([]model.Process, 0, len(u.snap.Processes))
	for _, p := range u.snap.Processes {
		if f.Match(p) && (!u.taggedOnly || u.tags[who(p)]) {
			ps = append(ps, p)
		}
	}
	u.Sort.Order(ps)
	u.rows = nil
	if u.tab == tree {
		u.rows = buildTree(ps, u.snap.Parents, u.ASCII)
	} else {
		for _, p := range ps {
			u.rows = append(u.rows, procRow{p: p})
		}
	}
	u.accounts = groupUsers(ps)
	u.uid = clampIndex(u.uid, len(u.accounts))
	u.pos = clampIndex(u.pos, len(u.rows))
	for i, row := range u.rows {
		if who(row.p) == u.selected {
			u.pos = i
			break
		}
	}
	// Dropping the current worker from a filter must not silently switch the
	// details panel to a different PID.
	if u.detail == "process" && (u.pos >= len(u.rows) || who(u.rows[u.pos].p) != u.selected) {
		u.detail = ""
	}
	u.remember()
}

func (u *state) remember() {
	u.selected = identity{}
	if u.pos >= 0 && u.pos < len(u.rows) {
		u.selected = who(u.rows[u.pos].p)
	}
}

// Keep the rest of the node in view when inspecting a slow worker.
func (u *state) isolate() {
	if u.card >= len(u.snap.Devices) || u.tab == system {
		return
	}
	if u.isolated != nil && (!u.devicesActive() || u.snap.Devices[u.card].ID == u.isolated.ID) {
		u.isolated = nil
	} else {
		if !u.devicesActive() {
			if u.pos >= len(u.rows) || len(u.rows[u.pos].p.Devices) == 0 || u.tab == users {
				return
			}
			i := slices.IndexFunc(u.snap.Devices, func(d model.Device) bool { return u.rows[u.pos].p.Has(d.ID) })
			if i < 0 {
				return
			}
			u.card = i
		}
		d := u.snap.Devices[u.card]
		u.isolated = &d
	}
	u.changeTab(overview)
}

func groupUsers(ps []model.Process) []userRow {
	groups := map[string]*userRow{}
	for _, p := range ps {
		g := groups[p.User]
		if g == nil {
			g = &userRow{name: p.User, devices: map[int]bool{}, mem: model.Num(0), cpu: model.Num(0), rss: model.Num(0)}
			groups[p.User] = g
		}
		for _, d := range p.Devices {
			g.devices[d] = true
		}
		g.count++
		sum := func(a, b model.Value) model.Value {
			if a == nil || b == nil {
				return nil
			}
			return model.Add(a, b)
		}
		g.mem = sum(g.mem, p.VRAM)
		g.cpu = sum(g.cpu, p.CPU)
		g.rss = sum(g.rss, p.RSS)
	}
	var accounts []userRow
	for _, g := range groups {
		accounts = append(accounts, *g)
	}
	slices.SortFunc(accounts, func(a, b userRow) int {
		if d := cmp.Compare(model.Get(b.mem), model.Get(a.mem)); d != 0 {
			return d
		}
		return cmp.Compare(a.name, b.name)
	})
	return accounts
}

func buildTree(ps, ancestors []model.Process, ascii bool) []procRow {
	lookup := map[int]model.Process{}
	for _, a := range ancestors {
		lookup[a.PID] = a
	}
	compute := map[int]bool{}
	for _, p := range ps {
		lookup[p.PID] = p
		compute[p.PID] = true
	}
	children := map[int][]int{}
	added := map[int]bool{}
	for _, p := range ps {
		for depth := 0; depth < 32 && p.PID > 0 && !added[p.PID]; depth++ {
			added[p.PID] = true
			parent, ok := lookup[p.PPID]
			if !ok || parent.PID == p.PID {
				parent = model.Process{}
			}
			children[parent.PID] = append(children[parent.PID], p.PID)
			p = parent
		}
	}
	var out []procRow
	seen := map[int]bool{}
	var visit func(int, string, string)
	visit = func(id int, prefix, pad string) {
		if seen[id] {
			return
		}
		seen[id] = true
		out = append(out, procRow{lookup[id], prefix, !compute[id]})
		if len(pad) > 160 {
			return
		}
		for i, child := range children[id] {
			tee, bar := "├─ ", "│  "
			if ascii {
				tee, bar = "|- ", "|  "
			}
			if i == len(children[id])-1 {
				tee, bar = "└─ ", "   "
				if ascii {
					tee = "\\- "
				}
			}
			visit(child, pad+tee, pad+bar)
		}
	}
	for _, root := range children[0] {
		visit(root, "", "")
	}
	// Keep a detached task visible if an ancestor exited or PIDs raced.
	for _, p := range ps {
		if !seen[p.PID] {
			visit(p.PID, "", "")
		}
	}
	return out
}

func clampIndex(i, n int) int { return max(0, min(i, n-1)) }
func scroll(pos, n, rows int) int {
	if n <= rows || rows <= 0 {
		return 0
	}
	return min(n-rows, max(0, pos-rows/2))
}

func (u *state) enter() {
	if u.help {
		u.help = false
		return
	}
	if u.detail != "" {
		u.detail = ""
		return
	}
	switch {
	case u.tab == system:
		return
	case u.tab == users:
		if u.uid < len(u.accounts) {
			u.user = u.accounts[u.uid].name
			u.changeTab(overview)
			u.deviceFocus = false
		}
	case u.devicesActive():
		if len(u.snap.Devices) > 0 {
			u.detail = "device"
		}
	case u.pos < len(u.rows):
		u.detail = "process"
	}
}

func (u *state) changeTab(n int) {
	u.tab = n
	u.detail = ""
	u.help = false
	u.skip = 0
	u.systemOffset = 0
	u.deviceFocus = n == graphs
	u.rebuild()
}

func (u *state) devicesActive() bool {
	return u.detail == "device" || u.tab == graphs || u.tab == overview && u.deviceFocus
}

func (u *state) move(n int) {
	switch {
	case u.help:
		u.helpOffset = max(0, u.helpOffset+n)
	case u.tab == system:
		u.systemOffset = max(0, u.systemOffset+n)
	case u.devicesActive():
		u.card = clampIndex(u.card+n, len(u.snap.Devices))
	case u.tab == users:
		u.uid = clampIndex(u.uid+n, len(u.accounts))
	default:
		u.pos = clampIndex(u.pos+n, len(u.rows))
		u.remember()
	}
}

func (u *state) canMark() bool {
	return (u.tab == overview || u.tab == tree) && !u.devicesActive() &&
		u.pos >= 0 && u.pos < len(u.rows) && !u.rows[u.pos].ancestor
}

func (u *state) toggleTag() {
	if !u.canMark() {
		return
	}
	if u.tags[u.selected] {
		delete(u.tags, u.selected)
	} else {
		u.tags[u.selected] = true
	}
	if len(u.tags) == 0 {
		u.taggedOnly = false
	}
	u.rebuild()
}

func (u *state) cycleSort(n int) {
	i := slices.Index(model.Columns, u.Sort.Column)
	u.Sort = model.Sort{Column: model.Columns[(i+len(model.Columns)+n)%len(model.Columns)]}
	u.rebuild()
}

func (u *state) filterLabel() string {
	var labels []string
	if len(u.tags) > 0 {
		format := u.tr("* %d marked", "* 已标记 %d")
		if u.taggedOnly {
			format = u.tr("* marked only (%d)", "* 只看标记 (%d)")
		}
		labels = append(labels, fmt.Sprintf(format, len(u.tags)))
	}
	if u.isolated != nil {
		labels = append(labels, fmt.Sprintf("HCU=%d", u.isolated.ID))
	}
	if u.user != "" {
		labels = append(labels, "user="+u.user)
	}
	if u.query != "" {
		labels = append(labels, "match="+u.query)
	}
	return strings.Join(labels, "  ")
}
