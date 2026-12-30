package cli

import (
	"context"
	"testing"

	"github.com/xujipm/hcutop/internal/model"
)

type fakeIDs struct{ space string }

func (f *fakeIDs) Read(context.Context) (model.Snapshot, error) {
	return model.Snapshot{IDSpace: f.space, Devices: []model.Device{{ID: 2}}}, nil
}

func TestFilterNeverSwitchesNumbering(t *testing.T) {
	src := &fakeIDs{space: "hy-smi"}
	o, err := parse([]string{"-d", "2"})
	if err != nil {
		t.Fatal(err)
	}
	f := &filtered{Source: src, opts: o}
	if _, err = f.Read(t.Context()); err != nil {
		t.Fatal(err)
	}
	src.space = "drm"
	if _, err = f.Read(t.Context()); err == nil {
		t.Fatal("filtered view silently switched cards")
	}
	src.space = "hy-smi"
	if _, err = f.Read(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestMinimizeProcessAccess(t *testing.T) {
	for _, args := range [][]string{{"--args", "--prometheus"}, {"--no-processes", "--args"}, {"--doctor", "--args"}} {
		o, err := parse(args)
		if err != nil || o.live.Args || !o.doctor && !o.live.NoProcesses {
			t.Fatal(o, err)
		}
	}
	execute(t, 2, "--demo", "-d", "")
}
