package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/xujipm/hcutop/internal/model"
	"github.com/xujipm/hcutop/internal/monitor"
)

func TestPlatformVisibleOnOverview(t *testing.T) {
	u := newState(Config{})
	s := monitor.DemoFrame(0)
	s.Devices[0].Name = "BW101"
	u.push(s)
	for _, size := range [][2]int{{44, 11}, {58, 16}, {80, 24}, {104, 30}, {124, 34}, {180, 48}} {
		w, h := size[0], size[1]
		sc := terminal(t, w, h)
		for _, cfg := range []Config{{}, {ASCII: true, Mono: true}, {Chinese: true}} {
			u.ASCII, u.Mono, u.Chinese = cfg.ASCII, cfg.Mono, cfg.Chinese
			body := render(u, sc)
			need := []string{"MODEL", "BW101", "Driver", s.System.Driver, "DTK", s.System.DTK, "hy-smi", s.System.SMI, "Kernel", s.System.Kernel}
			if w >= 80 {
				need = append(need, "OS", s.System.OS, "HYHAL", s.System.HYHAL, "VBIOS", s.Devices[0].VBIOS, "Firmware", "SMC 00.04.06.00 +5", model.Version)
				if strings.Count(body, "K100_AI") != 7 {
					t.Fatalf("missing cards at %dx%d\n%s", w, h, body)
				}
			}
			for _, text := range need {
				if !strings.Contains(body, text) {
					t.Fatalf("%dx%d missing %q\n%s", w, h, text, body)
				}
			}
		}
	}
}

func TestOverviewWithDistroKernel(t *testing.T) {
	s := monitor.DemoFrame(0)
	s.Devices[0].Name = "Hygon C-3000"
	s.System.OS = "openEuler 22.03 LTS-SP3"
	s.System.Kernel = "5.10.0-182.0.0.95.oe2203sp3.x86_64"
	s.System.Driver = "6.3.31-V1.5.3.beta"
	u := newState(Config{})
	u.push(s)
	for _, w := range []int{80, 104, 124} {
		b := render(u, terminal(t, w, 24))
		for _, part := range []string{s.Devices[0].Name, s.System.OS, s.System.Driver, s.System.Kernel, s.System.DTK, s.System.SMI} {
			if !strings.Contains(b, part) {
				t.Fatalf("missing %q at %d\n%s", part, w, b)
			}
		}
	}
}

func TestSystemAndCardDetails(t *testing.T) {
	sc := terminal(t, 124, 34)
	s := monitor.DemoFrame(0)
	s.Devices[1].Firmware["MEC2"] = "83"
	s.Devices[1].VBIOS = "2.7.0"
	s.Devices[1].Driver = "6.2.7"
	s.System.DTKSource = "dtk/.dtk_version"
	u := newState(Config{})
	u.push(s)
	if b := render(u, sc); strings.Count(b, "mixed") != 3 || strings.Contains(b, "SMC 00.04") {
		t.Fatal(b)
	}
	keys(u, "5")
	b := render(u, sc)
	for _, text := range []string{"SYSTEM", "DEVICE VERSIONS", "MEC2 83", "SDMA2 12", "Driver 6.2.7", "VBIOS 2.7.0", "dtk/.dtk_version", "HCU 7"} {
		if !strings.Contains(b, text) {
			t.Fatal(text, b)
		}
	}
	u.enter()
	if u.detail != "" {
		t.Fatal("opened a process from system page")
	}
	press(u, tcell.KeyEscape)
	if u.tab != overview {
		t.Fatal("cannot return to overview")
	}
	keys(u, "dj")
	u.enter()
	b = render(u, sc)
	for _, text := range []string{"VBIOS 2.7.0", "MEC2 83", "6.2.7"} {
		if !strings.Contains(b, text) {
			t.Fatal(b)
		}
	}
	u.detail = ""
	s.Devices[1].VBIOS = ""
	u.push(s)
	if b = render(u, sc); !strings.Contains(b, "partial") {
		t.Fatal(b)
	}
}

func TestSystemLongAndUnknownVersions(t *testing.T) {
	sc := terminal(t, 80, 24)
	u := newState(Config{})
	s := monitor.DemoFrame(0)
	s.Source = "replay"
	s.System = model.SystemInfo{Kernel: "5.10.0-" + strings.Repeat("00.25.", 9) + "tail_oe2203sp4.x86_64"}
	s.Devices[0].Name = "Long Hygon product model"
	s.Devices[0].VBIOS = ""
	s.Devices[0].Firmware = nil
	s.Normalize()
	u.push(s)
	b := render(u, sc)
	if !strings.Contains(b, "…") || !strings.Contains(b, "Driver --") || !strings.Contains(b, "DTK --") {
		t.Fatal(b)
	}
	keys(u, "5")
	b = render(u, sc)
	joined := strings.Join(strings.Fields(strings.ReplaceAll(b, "┃", "")), "")
	if !strings.Contains(joined, s.System.Kernel) || !strings.Contains(b, s.Devices[0].Name) {
		t.Fatal(b)
	}
	sc.SetSize(44, 11)
	render(u, sc)
	press(u, tcell.KeyEnd)
	if b = render(u, sc); !strings.Contains(b, "SDMA2 12") || u.systemOffset == 0 {
		t.Fatal(b)
	}
	press(u, tcell.KeyHome)
	if b = render(u, sc); !strings.Contains(b, "SYSTEM") || u.systemOffset != 0 {
		t.Fatal(b)
	}
}
