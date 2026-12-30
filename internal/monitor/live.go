package monitor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/xujipm/hcutop/internal/model"
	"github.com/xujipm/hcutop/internal/smi"
)

type Source interface {
	Read(context.Context) (model.Snapshot, error)
}

type Options struct {
	Backend      string
	Path         string
	Timeout      time.Duration
	NoProcesses  bool
	SkipVersions bool
	Args         bool
}

type Live struct {
	opts          Options
	fs            roots
	cli           *smi.Client
	host          *hostReader
	cards         []drmDevice
	mode, space   string
	prevDiscovery time.Time
	suppressPIDs  time.Time
	pidFailure    string
	retryProbe    time.Time
	platform      model.SystemInfo
	inventory     []model.Device
	inspected     bool
	checkedSMI    bool
}

func NewLive(o Options) (*Live, error) {
	return newLive(o, roots{"/sys", "/proc", "/etc"})
}

func newLive(o Options, fs roots) (*Live, error) {
	l := &Live{opts: o, fs: fs}
	if o.NoProcesses {
		l.host = &hostReader{roots: fs}
	} else {
		l.host = fs.newHost(o.Args)
	}
	if o.Backend != "sysfs" {
		bin, err := smi.Find(o.Path)
		if err != nil && (o.Backend == "hy-smi" || o.Path != "") {
			return nil, err
		}
		if err == nil {
			l.cli = &smi.Client{Path: bin, Timeout: o.Timeout}
		}
	}
	if !o.SkipVersions {
		l.platform = fs.systemInfo(l.Path())
	}
	l.host.prime()
	return l, nil
}

func (l *Live) Path() string {
	if l.cli != nil {
		return l.cli.Path
	}
	return ""
}

func (l *Live) discover() {
	l.prevDiscovery = time.Now()
	cards := l.fs.discover(l.opts.Backend == "hy-smi")
	if l.opts.Backend != "hy-smi" && !l.opts.NoProcesses && len(cards) != 0 {
		l.fs.mapKFD(cards)
	}
	if l.mode != "" && slices.EqualFunc(l.cards, cards, func(a, b drmDevice) bool {
		return a.base == b.base && a.bus == b.bus && a.driver == b.driver && a.gpuID == b.gpuID && a.hw == b.hw && a.tempFiles == b.tempFiles && a.deviceID == b.deviceID
	}) && (l.retryProbe.IsZero() || time.Now().Before(l.retryProbe)) {
		return
	}
	l.retryProbe = time.Time{}
	l.inventory = nil
	l.inspected = false
	l.cards = cards
	if l.opts.Backend == "hy-smi" {
		l.mode = "hy-smi"
		return
	}
	l.mode = "sysfs"
	l.space = "drm"
	if l.opts.Backend == "auto" && l.cli != nil {
		l.mode = "probe"
		if len(cards) == 0 {
			l.mode = "hy-smi"
		}
	}
}

func (l *Live) devices(ctx context.Context, s *model.Snapshot) error {
	if l.mode == "" || time.Since(l.prevDiscovery) >= time.Minute {
		l.discover()
	}
	// An SMI call could touch all cards, including a suspended one.
	// Kernel counters let us skip just that device, leaving its readings unknown.
	skip := make([]string, len(l.cards))
	sleeping := false
	for i, d := range l.cards {
		skip[i] = d.skipReason()
		if skip[i] != "" {
			sleeping = true
		} else if !d.ready && l.opts.Backend != "hy-smi" {
			l.cards[i].prepareSensors()
		}
	}
	if sleeping && l.opts.Backend == "hy-smi" {
		return errors.New("skipped hy-smi while a Hygon card is suspended or transitioning; use --backend sysfs for active cards")
	}
	var cached []model.Device
	if l.mode == "probe" && !sleeping {
		complete := true
		for _, d := range l.cards {
			dev := d.sample("")
			cached = append(cached, dev)
			if !dev.Complete() {
				complete = false
			}
		}
		if complete {
			l.mode = "sysfs"
			err := l.identify(ctx)
			if align(l.cards, l.inventory) {
				l.space = "hy-smi"
				for i, d := range l.cards {
					cached[i].ID = d.id
					if d.name != "" {
						cached[i].Name = d.name
					}
				}
			} else if err != nil {
				s.Warn("PCI lookup failed; using kernel metrics")
			}
		} else {
			l.mode = "hy-smi"
		}
	}
	if l.mode == "hy-smi" && !sleeping {
		cards, warn, err := l.cli.Sample(ctx)
		if err == nil {
			s.Devices = cards
			s.Warn(warn)
			s.Source = "hy-smi"
			s.IDSpace = "hy-smi"
			return nil
		}
		if l.opts.Backend != "auto" || len(l.cards) == 0 {
			return err
		}
		s.Warn(err.Error() + "; switched to kernel readings")
		l.mode = "sysfs"
		l.space = "drm"
		l.retryProbe = time.Now().Add(time.Minute)
	}
	if len(l.cards) == 0 {
		l.mode = ""
		return errors.New("no Hygon DRM devices found; check the driver, /sys mount and hy-smi path")
	}
	s.Source = "sysfs"
	s.IDSpace = l.space
	for i, d := range l.cards {
		var dev model.Device
		if cached != nil {
			dev = cached[i]
		} else {
			dev = d.sample(skip[i])
		}
		if skip[i] != "" {
			s.Warn(fmt.Sprintf("device %d: %s; skipped sensors", dev.ID, skip[i]))
		} else if !dev.Measured() {
			l.prevDiscovery = time.Time{}
			s.Warn(fmt.Sprintf("device %d is unreadable", dev.ID))
		}
		s.Devices = append(s.Devices, dev)
	}
	if !sleeping && !slices.ContainsFunc(s.Devices, func(d model.Device) bool { return d.Measured() }) {
		return errors.New("Hygon devices exist but no metrics are readable")
	}
	if l.space == "drm" && l.opts.Backend == "auto" {
		s.Warn("using DRM card numbers; hy-smi index mapping unavailable")
	}
	return nil
}

func (l *Live) processes(ctx context.Context, s *model.Snapshot) {
	s.ProcSource = "disabled"
	if l.opts.NoProcesses {
		return
	}
	s.ProcSource = "unavailable"
	if s.Source == "sysfs" {
		rows, err := l.fs.kfdProcesses(ctx, l.cards)
		if err == nil || len(rows) > 0 {
			s.Processes = rows
			s.ProcSource = "kfd"
			if err != nil {
				s.Warn(err.Error())
				s.PartialProcesses = true
			}
			return
		}
		if l.cli == nil || l.space != "hy-smi" || slices.ContainsFunc(s.Devices, func(d model.Device) bool { return d.Runtime != "" }) {
			s.Warn("KFD process data unavailable; check /sys/class/kfd/kfd or try --backend hy-smi")
			return
		}
	}
	if time.Now().Before(l.suppressPIDs) {
		s.Warn(l.pidFailure)
		return
	}
	ps, err := l.cli.Processes(ctx)
	if err != nil {
		l.pidFailure = "process query: " + err.Error()
		s.Warn(l.pidFailure)
		l.suppressPIDs = time.Now().Add(30 * time.Second)
		if len(ps) == 0 {
			return
		}
		s.PartialProcesses = true
	}
	s.ProcSource = "hy-smi"
	if len(ps) > maxProcesses {
		ps = ps[:maxProcesses]
		s.PartialProcesses = true
		s.Warn("process limit reached")
	}
	s.Processes = ps
}

func (l *Live) Read(ctx context.Context) (model.Snapshot, error) {
	start := time.Now()
	s := model.Snapshot{Time: start}
	// A single deadline for *all* CLI probes; no multiplication by card count.
	sample, cancel := context.WithTimeout(ctx, l.opts.Timeout)
	defer cancel()
	if err := l.devices(sample, &s); err != nil {
		return model.Snapshot{}, err
	}
	l.processes(sample, &s)
	l.versions(sample, &s)
	if err := ctx.Err(); err != nil {
		return model.Snapshot{}, err
	}
	s.Host = l.host.host()
	if len(s.Processes) > 0 {
		l.host.enrich(ctx, &s)
	} else {
		l.host.ticks = nil
	}
	s.Normalize()
	s.SampleMS = time.Since(start).Milliseconds()
	return s, nil
}
