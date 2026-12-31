// Package cli implements the command-line interface and non-interactive formats.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/xujipm/hcutop/internal/model"
	"github.com/xujipm/hcutop/internal/monitor"
	"github.com/xujipm/hcutop/internal/ui"
)

const Version = model.Version
const usage = `hcutop — read-only Hygon HCU / DCU monitor

Usage: hcutop [options]
       hcutop -1 -d 0,2-4
       hcutop --json --count 30 > run.ndjson
       hcutop --replay run.ndjson

Live inputs
  --backend auto|sysfs|hy-smi   Prefer kernel metrics (default auto)
  --smi-path PATH              Absolute path to a trusted hy-smi executable
  --timeout DURATION           Shared query deadline, e.g. 5s (default 5s)
  --no-processes               Read device and host counters only
  --args                       Include command arguments; may expose secrets
  --doctor                     Inspect version sources and metric coverage
  --readonly                   Always enabled, accepted for nvitop users

Selection
  -d, -o, --devices IDS        Device IDs, e.g. 0,3-5
  -u, --user NAME              Match an exact user or UID as displayed
  --pid PID                    Keep a single process
  --filter TEXT                Search process name, PID, device or user
  --sort FIELD                 vram, util, cpu, rss, time, device, user, pid
  --reverse                    Reverse the initial ordering

Output
  -1, --once                   Print one snapshot (automatic on a pipe)
  --json                       Emit machine-readable JSON (one line per sample)
  --prometheus                 Emit a single Prometheus text snapshot
  --count N                    Emit N samples, then stop
  --watch                      Repeat plain text or JSON until interrupted
  -i, --interval DURATION      Delay between samples, 1s to 60s (default 1s)
  --layout auto|full|compact   Terminal density
  --lang auto|en|zh            Interface language (auto uses the locale)
  --no-color, --ascii          Plain colors or ASCII charts for SSH
  --no-mouse                   Allow the terminal to handle mouse selection

Offline
  --demo                       Eight simulated cards, no hardware access
  --replay FILE                Raw hy-smi text/JSON or hcutop JSON/NDJSON
  --licenses                   Print the MIT license and third-party notices
  -V, --version                Print version
  -h, --help                   Show this help

Interactive: 1 overview  2 history  3 tree  4 users  5 system and firmware
             d devices  i isolate  s search  Enter details  p pause  ? help  q quit
             Space mark/unmark process  v toggle marked only  Esc clear filters/marks
`

type options struct {
	licenses                                             bool
	live                                                 monitor.Options
	ui                                                   ui.Config
	filter                                               model.Filter
	demo, once, json, prometheus, watch, doctor, version bool
	replay                                               string
	count                                                int
}

func duration(s string) (time.Duration, error) {
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 0 && n <= 60 {
		return time.Duration(n * float64(time.Second)), nil
	}
	return time.ParseDuration(s)
}

func parse(args []string) (options, error) {
	o := options{}
	fs := flag.NewFlagSet("hcutop", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var devices, interval, timeout, lang string
	var readonly bool
	for _, name := range []string{"devices", "d", "o"} {
		fs.StringVar(&devices, name, "", "")
	}
	for _, name := range []string{"interval", "i"} {
		fs.StringVar(&interval, name, ui.DefaultInterval.String(), "")
	}
	for _, name := range []string{"user", "u"} {
		fs.StringVar(&o.filter.User, name, "", "")
	}
	for _, name := range []string{"once", "1"} {
		fs.BoolVar(&o.once, name, false, "")
	}
	for _, name := range []string{"version", "V"} {
		fs.BoolVar(&o.version, name, false, "")
	}
	fs.BoolVar(&o.licenses, "licenses", false, "")
	fs.StringVar(&o.live.Backend, "backend", "auto", "")
	fs.StringVar(&o.live.Path, "smi-path", "", "")
	fs.StringVar(&timeout, "timeout", "5s", "")
	fs.BoolVar(&o.live.NoProcesses, "no-processes", false, "")
	fs.BoolVar(&o.live.Args, "args", false, "")
	fs.BoolVar(&readonly, "readonly", true, "")
	fs.BoolVar(&o.doctor, "doctor", false, "")
	fs.IntVar(&o.filter.PID, "pid", 0, "")
	fs.StringVar(&o.filter.Query, "filter", "", "")
	fs.StringVar(&o.ui.Sort.Column, "sort", "vram", "")
	fs.BoolVar(&o.ui.Sort.Reverse, "reverse", false, "")
	fs.BoolVar(&o.json, "json", false, "")
	fs.BoolVar(&o.prometheus, "prometheus", false, "")
	fs.BoolVar(&o.watch, "watch", false, "")
	fs.IntVar(&o.count, "count", 0, "")
	fs.StringVar(&o.ui.Layout, "layout", "auto", "")
	fs.BoolVar(&o.ui.ASCII, "ascii", false, "")
	fs.BoolVar(&o.ui.Mono, "no-color", os.Getenv("NO_COLOR") != "", "")
	fs.BoolVar(&o.ui.NoMouse, "no-mouse", false, "")
	fs.StringVar(&lang, "lang", "auto", "")
	fs.BoolVar(&o.demo, "demo", false, "")
	fs.StringVar(&o.replay, "replay", "", "")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q; use -d 0,1 for multiple IDs", fs.Arg(0))
	}
	fail := func(msg string) (options, error) { return o, errors.New(msg) }
	if !readonly {
		return fail("hcutop is always read-only")
	}
	if !slices.Contains([]string{"auto", "sysfs", "hy-smi"}, o.live.Backend) {
		return fail("expected --backend auto, sysfs, or hy-smi")
	}
	if !slices.Contains([]string{"auto", "compact", "full"}, o.ui.Layout) {
		return fail("expected --layout auto, compact, or full")
	}
	if !slices.Contains([]string{"auto", "en", "zh"}, lang) {
		return fail("expected --lang auto, en, or zh")
	}
	o.ui.Chinese = lang == "zh" || lang == "auto" && strings.HasPrefix(locale(), "zh")
	if o.live.Path != "" && o.live.Backend == "sysfs" {
		return fail("--smi-path conflicts with --backend sysfs")
	}
	if !slices.Contains(model.Columns, o.ui.Sort.Column) {
		return fail("unknown --sort field")
	}
	if o.demo && o.replay != "" {
		return fail("choose either --demo or --replay")
	}
	if (o.demo || o.replay != "") && (o.live.Path != "" || o.live.Backend != "auto" || o.doctor) {
		return fail("offline modes cannot use live inputs or --doctor")
	}
	if (o.filter.PID <= 0 && set(fs, "pid")) || o.filter.PID > 4194304 {
		return fail("invalid PID")
	}
	if o.count < 0 || o.count == 0 && set(fs, "count") {
		return fail("--count must be positive")
	}
	if o.once && (o.watch || o.count > 1) {
		return fail("--once conflicts with multiple samples")
	}
	if o.prometheus && (o.json || o.watch || o.count > 1 || o.doctor) {
		return fail("--prometheus emits a single text sample")
	}
	if o.doctor && (o.json || o.watch || o.count > 1) {
		return fail("--doctor emits a single text report")
	}
	// Text exposition contains only device metrics. Do not pay for a PID
	// lookup or read private process details that we are going to discard.
	if o.prometheus {
		o.live.NoProcesses = true
		o.live.SkipVersions = true
	}
	if o.doctor || o.live.NoProcesses {
		o.live.Args = false
	}
	if devices == "" && (set(fs, "devices") || set(fs, "d") || set(fs, "o")) {
		return fail("device list must not be empty")
	}
	d, err := model.DeviceList(devices)
	if err != nil {
		return o, err
	}
	o.filter.Devices = d
	o.ui.Interval, err = duration(interval)
	if err != nil || o.ui.Interval < time.Second || o.ui.Interval > time.Minute {
		return fail("--interval must be between 1s and 60s")
	}
	o.live.Timeout, err = duration(timeout)
	if err != nil || o.live.Timeout < time.Second || o.live.Timeout > time.Minute {
		return fail("--timeout must be between 1s and 60s")
	}
	return o, nil
}

func set(fs *flag.FlagSet, flagName string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == flagName {
			found = true
		}
	})
	return found
}

func locale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}
