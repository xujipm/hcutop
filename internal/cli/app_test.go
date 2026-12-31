package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xujipm/hcutop/internal/model"
)

func execute(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, err bytes.Buffer
	rc := Run(t.Context(), args, &out, &err, false)
	if rc != want {
		t.Fatalf("%q: rc=%d, %s", args, rc, err.String())
	}
	if rc != 0 && err.Len() == 0 {
		t.Fatal("missing error")
	}
	if rc == 0 && err.Len() > 0 {
		t.Fatal(err.String())
	}
	return out.String()
}

func TestLicenses(t *testing.T) {
	body := execute(t, 0, "--licenses")
	for _, want := range []string{"MIT License", "xujipm and hcutop contributors", "Third-party notices", "github.com/gdamore/tcell"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing license text %q", want)
		}
	}
}

func TestDefaultRefresh(t *testing.T) {
	for _, args := range [][]string{nil, {"--demo"}, {"--watch"}, {"--json", "--count", "2"}, {"--replay", "report.json"}} {
		opts, err := parse(args)
		if err != nil || opts.ui.Interval != time.Second {
			t.Fatalf("default interval %v, got %v (%v)", args, opts.ui.Interval, err)
		}
	}
	opts, err := parse([]string{"-i", "5s"})
	if err != nil || opts.ui.Interval != 5*time.Second {
		t.Fatal(opts, err)
	}
	if !strings.Contains(usage, "(default 1s)") || !strings.Contains(usage, "mark/unmark") {
		t.Fatal(usage)
	}
}

func TestBadArguments(t *testing.T) {
	for _, s := range []string{"--readonly=false", "--demo --replay bad", "--args extra", "--backend nope", "--count 0", "--count -2", "--json --prometheus", "--once --watch", "--pid -1", "--devices 9-2", "--layout invalid", "--sort invalid", "--lang xx", "--interval 10ms", "--timeout 0", "--timeout 121", "--demo --doctor", "--backend sysfs --smi-path /bad", "--setpower 7"} {
		execute(t, 2, strings.Fields(s)...)
	}
	execute(t, 1, "--demo", "-d", "77", "-1")
	execute(t, 1, "--replay", filepath.Join(t.TempDir(), "missing"))
}

func TestOutput(t *testing.T) {
	if !strings.Contains(execute(t, 0, "-h"), "--watch") || !strings.Contains(execute(t, 0, "-V"), Version) {
		t.Fatal("help or version")
	}
	body := execute(t, 0, "--demo", "--json", "-d", "0,5", "--filter", "serve", "--sort", "pid", "--reverse", "--interval", "1")
	var snap model.Snapshot
	if err := json.Unmarshal([]byte(body), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Schema != model.Schema || snap.Source != "demo" || len(snap.Devices) != 2 || len(snap.Processes) != 2 || snap.Processes[0].PID != 31988 {
		t.Fatal(body)
	}
	plain := execute(t, 0, "--demo", "--once", "-u", "mei")
	if !strings.Contains(plain, "41582") || strings.Contains(plain, "train.py") || strings.Contains(plain, "\x1b") {
		t.Fatal(plain)
	}
	if !strings.Contains(execute(t, 0, "--demo", "--no-processes"), "collection disabled") {
		t.Fatal("disabled")
	}
	if !strings.Contains(execute(t, 0, "--demo", "--pid", "1212"), "No matching") {
		t.Fatal("filter")
	}
	stats := execute(t, 0, "--demo", "--prometheus")
	if strings.Contains(stats, "worker") || !strings.Contains(stats, `hcutop_vram_total_bytes{device="0",source="demo",id_space="demo"} 68702699520`) {
		t.Fatal(stats)
	}
	file := filepath.Join(t.TempDir(), "trace.ndjson")
	if err := os.WriteFile(file, []byte(body+body), 0600); err != nil {
		t.Fatal(err)
	}
	if replay := execute(t, 0, "--replay", file, "--json"); !strings.Contains(replay, `"source":"replay"`) || strings.Contains(replay, "--workers") {
		t.Fatal(replay)
	}
	if replay := execute(t, 0, "--replay", file, "--json", "--args"); !strings.Contains(replay, "--workers") {
		t.Fatal("opt-in")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if code := Run(ctx, []string{"--watch", "--demo"}, &bytes.Buffer{}, &bytes.Buffer{}, false); code != 0 {
		t.Fatal(code)
	}
}

func TestSMIEndToEnd(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "hy-smi")
	if err := os.WriteFile(bin, []byte(`#!/bin/sh
case "$*" in
  --showpids) echo "PID: 986523
 HCU Index: ['0', '1']
 VRAM USED(MiB): 1024";;
  "--showuse --showmeminfo vram --showtemp --showpower --showmaxpower --showclocks --showbus --showproductname --json")
   echo 'Warning: informational'
   echo '{"card0":{"HCU use (%)":"0","vram Total Memory (MiB)":65520,"vram Total Used Memory (MiB)":512},"card1":{"HCU use (%)":"12"}}';;
  *) exit 7;;
esac
`), 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"--backend", "hy-smi", "--smi-path", bin}
	if doc := execute(t, 0, append(args, "--doctor")...); !strings.Contains(doc, "Visible devices: 2   Visible processes: 1") || strings.Contains(doc, "986523") {
		t.Fatal(doc)
	}
	var s model.Snapshot
	if err := json.Unmarshal([]byte(execute(t, 0, append(args, "--json")...)), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Processes) != 1 || len(s.Processes[0].Devices) != 2 || s.Devices[1].Used != nil || s.Devices[0].Util == nil {
		t.Fatal(s)
	}
}
