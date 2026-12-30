package smi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadOnlyQuerySet(t *testing.T) {
	allow := " --showuse --showmeminfo vram --showtemp --showpower --showmaxpower --showclocks --showbus --showproductname --json --showpids --showdriverversion --showvbios --showfwinfo --version "
	for q := fullJSON; q <= processes; q++ {
		for _, arg := range args(q) {
			if !strings.Contains(allow, " "+arg+" ") {
				t.Fatalf("unexpected arg %q", arg)
			}
		}
	}
	if _, err := Find("./hy-smi"); err == nil {
		t.Fatal("relative binary accepted")
	}
}

func fake(t *testing.T, script string) *Client {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fake hy-smi")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return &Client{Path: bin, Timeout: 2 * time.Second}
}

func TestLearnQuery(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls")
	t.Setenv("TEST_LOG", log)
	c := fake(t, `echo "$*" >> "$TEST_LOG"
case "$*" in
 *--showclocks*) exit 2;;
 *--showpids*) echo "No KFD PIDs currently running!";;
 *) echo 'HCU[0] : HCU use (%): 11';;
esac`)
	for range 2 {
		ds, _, err := c.Sample(t.Context())
		if err != nil || len(ds) != 1 || *ds[0].Util != 11 {
			t.Fatal(ds, err)
		}
	}
	if ps, err := c.Processes(t.Context()); err != nil || len(ps) != 0 {
		t.Fatal(ps, err)
	}
	data, _ := os.ReadFile(log)
	if strings.Count(string(data), "--json") != 1 || strings.Count(string(data), "\n") != 5 {
		t.Fatalf("not cached: %s", data)
	}
}

func TestCommandFailures(t *testing.T) {
	c := fake(t, `exec sleep 10`)
	c.Timeout = 80 * time.Millisecond
	start := time.Now()
	if _, _, err := c.Sample(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("unbounded command")
	}
	c = fake(t, `printf 'DCU[0] : DCU use (%%): 25\n'
exit 1`)
	if ds, w, err := c.Sample(t.Context()); err != nil || len(ds) != 1 || w == "" {
		t.Fatal(ds, w, err)
	}
	c = fake(t, `head -c 2200000 /dev/zero`)
	if _, _, err := c.Sample(t.Context()); !errors.Is(err, errTooLarge) {
		t.Fatal(err)
	}
}
