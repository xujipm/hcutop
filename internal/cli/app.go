package cli

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/xujipm/hcutop"
	"github.com/xujipm/hcutop/internal/model"
	"github.com/xujipm/hcutop/internal/monitor"
	"github.com/xujipm/hcutop/internal/ui"
)

//go:embed notices.txt
var notices string

type filtered struct {
	monitor.Source
	opts    options
	idSpace string
}

func (f *filtered) Read(ctx context.Context) (model.Snapshot, error) {
	s, err := f.Source.Read(ctx)
	if err != nil {
		return s, err
	}
	if f.opts.live.NoProcesses {
		s.Processes = []model.Process{}
		s.Parents = nil
		s.ProcSource = "disabled"
		s.PartialProcesses = false
	}
	if len(f.opts.filter.Devices) > 0 {
		// A card selected by its hy-smi index must never silently turn
		// into a different device with the same DRM number, or vice versa.
		if f.idSpace != "" && s.IDSpace != f.idSpace {
			return s, fmt.Errorf("device numbering changed from %s to %s, check --doctor before reselecting", f.idSpace, s.IDSpace)
		}
		if len(s.Devices) != 0 {
			f.idSpace = s.IDSpace
		}
	}
	s = f.opts.filter.Apply(s)
	if len(s.Devices) == 0 {
		return s, fmt.Errorf("no matching device IDs in %s numbering", s.IDSpace)
	}
	return s, nil
}

func Run(ctx context.Context, args []string, out, stderr io.Writer, tty bool) int {
	o, err := parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(out, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, "hcutop:", model.Clean(err.Error(), 1024), "(see --help)")
		return 2
	}
	if o.licenses {
		fmt.Fprint(out, hcutop.License, "\n", notices)
		return 0
	}
	if o.version {
		fmt.Fprintln(out, "hcutop", Version)
		return 0
	}
	if err := run(ctx, o, out, tty); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(stderr, "hcutop:", model.Clean(err.Error(), 1024))
		if o.doctor {
			fmt.Fprintln(stderr, "Check driver access, /sys/class/drm and /opt/hyhal/bin/hy-smi. No changes were made.")
		}
		return 1
	}
	return 0
}

func run(ctx context.Context, o options, out io.Writer, tty bool) error {
	var src monitor.Source
	switch {
	case o.demo:
		src = &monitor.Demo{}
	case o.replay != "":
		r, err := monitor.Load(o.replay, o.live.Args)
		if err != nil {
			return err
		}
		src = r
	default:
		live, err := monitor.NewLive(o.live)
		if err != nil {
			return err
		}
		if o.doctor {
			path := live.Path()
			if path == "" {
				path = "not selected or unavailable"
			}
			fmt.Fprintf(out, "hcutop %s  |  read-only diagnostic\nRequested backend: %s\nhy-smi: %s\n", Version, o.live.Backend, model.Clean(path, 512))
		}
		src = live
	}
	src = &filtered{Source: src, opts: o}
	if tty && !o.once && !o.json && !o.watch && !o.prometheus && !o.doctor && o.count == 0 {
		return ui.Run(ctx, src, o.ui)
	}
	if o.count == 0 && !o.watch {
		o.count = 1
	}
	encoder := json.NewEncoder(out)
	for i := 1; ; i++ {
		s, err := src.Read(ctx)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if o.doctor {
			return doctor(out, s)
		}
		if o.prometheus {
			return prometheus(out, s)
		}
		o.ui.Sort.Order(s.Processes)
		if o.json {
			if err := encoder.Encode(s); err != nil {
				return err
			}
		} else {
			if i > 1 {
				if _, err := io.WriteString(out, "\n"); err != nil {
					return err
				}
			}
			if err := plain(out, s); err != nil {
				return err
			}
		}
		if o.count > 0 && i >= o.count {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(o.ui.Interval):
		}
	}
}

func doctor(w io.Writer, s model.Snapshot) error {
	var b strings.Builder
	versionLines(&b, s.System, true)
	fmt.Fprintf(&b, "Device source: %s   IDs: %s   Processes: %s   Sample: %d ms\n", s.Source, s.IDSpace, s.ProcSource, s.SampleMS)
	count := "--"
	if s.ProcKnown() {
		count = fmt.Sprint(len(s.Processes))
		if s.PartialProcesses {
			count += " (partial)"
		}
	}
	fmt.Fprintf(&b, "Visible devices: %d   Visible processes: %s\n", len(s.Devices), count)
	for _, d := range s.Devices {
		var missing []string
		for _, m := range []struct {
			key string
			v   model.Value
		}{
			{"util", d.Util}, {"vram-used", d.Used}, {"vram-total", d.Total}, {"temp", d.Temp}, {"power", d.Power}, {"clock", d.SCLK}} {
			if m.v == nil {
				missing = append(missing, m.key)
			}
		}
		info := "core metrics available"
		if len(missing) > 0 {
			info = "missing: " + strings.Join(missing, ", ")
		}
		fmt.Fprintf(&b, "  %2d  %-12s  %-14s  %s\n", d.ID, d.Name, d.Bus, info)
		fmt.Fprintf(&b, "      %s\n", cardVersions(d))
	}
	for _, warning := range s.Warnings {
		fmt.Fprintln(&b, "Warning:", warning)
	}
	fmt.Fprintln(&b, "No device controls, job signals, network listener or background service.")
	_, err := io.WriteString(w, b.String())
	return err
}
