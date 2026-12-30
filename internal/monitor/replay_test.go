package monitor

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xujipm/hcutop/internal/model"
)

func TestReplay(t *testing.T) {
	for _, raw := range []string{
		"HCU[1] : HCU use (%): 60.0\nHCU[1] : vram Total Memory (MiB): 1024\nNo KFD PIDs currently running!",
		`{"card1":{"HCU use (%)":"60.0"}}`,
	} {
		replay, err := ParseReplay(strings.NewReader(raw), false)
		if err != nil || replay.Len() != 1 {
			t.Fatal(replay, err)
		}
		sample, err := replay.Read(t.Context())
		if err != nil || sample.Source != "replay" || *sample.Devices[0].Util != 60 || sample.ProcKnown() != strings.Contains(raw, "KFD") {
			t.Fatal(sample, err)
		}
		_, err = replay.Read(t.Context())
		if !errors.Is(err, io.EOF) {
			t.Fatal("missing EOF")
		}
	}
	var input bytes.Buffer
	for i := range 3 {
		s := DemoFrame(i)
		s.Time = time.Unix(int64(100+i), 0)
		if err := json.NewEncoder(&input).Encode(s); err != nil {
			t.Fatal(err)
		}
	}
	r, err := ParseReplay(&input, false)
	if err != nil || r.Len() != 3 {
		t.Fatal(err)
	}
	for i := range 3 {
		s, err := r.Read(t.Context())
		if err != nil || s.Time.Unix() != int64(100+i) || s.Processes[0].Command != "" {
			t.Fatal(s, err)
		}
	}
}

func TestBadReplay(t *testing.T) {
	for _, raw := range []string{"", "unknown", `{"schema":"hcutop/v3","devices":[{}]}`, `{"schema":"hcutop/v1","devices":[]}`, `{"schema":"hcutop/v1","devices":[{}]} interrupted`} {
		if _, err := ParseReplay(strings.NewReader(raw), false); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestSavedVirtualReport(t *testing.T) {
	const raw = `Device 3:
  Physical Device: 0
  Compute units: 64
  Global memory: 2147483648 bytes
  Usage memory: 524288 bytes (0.02%)
PID: 7
HCU Index: [3]`
	r, err := ParseReplay(strings.NewReader(raw), false)
	if err != nil {
		t.Fatal(err)
	}
	s, err := r.Read(t.Context())
	if err != nil || s.IDSpace != "virtual" || len(s.Processes) != 0 || len(s.Devices) != 1 {
		t.Fatal(s, err)
	}
	d := s.Devices[0]
	if d.ID != 3 || *d.PhysicalID != 0 || *d.ComputeUnits != 64 || *d.Used != 0.5 || *d.Total != 2048 {
		t.Fatal(d)
	}
	if _, err := ParseReplay(strings.NewReader(strings.ReplaceAll(raw, " bytes", "")), false); err == nil {
		t.Fatal("guessed unit")
	}
}

func TestAutomaticFallback(t *testing.T) {
	fs := tempRoots(t)
	d := fakeDRM(t, fs, 1, 0x20, 222)
	put(t, d+"/gpu_busy_percent", "not supported")
	bin := fs.etc + "/hy-smi"
	put(t, bin, "#!/bin/sh\necho permission denied >&2\nexit 1\n")
	if err := os.Chmod(bin, 0700); err != nil {
		t.Fatal(err)
	}
	l, err := newLive(Options{Backend: "auto", Path: bin, Timeout: 2 * time.Second}, fs)
	if err != nil {
		t.Fatal(err)
	}
	s, err := l.Read(t.Context())
	if err != nil || s.Source != "sysfs" || s.IDSpace != "drm" || len(s.Warnings) == 0 || model.Get(s.Devices[0].Util) != -1 {
		t.Fatal(s, err)
	}
}
