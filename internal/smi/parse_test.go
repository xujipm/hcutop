package smi

import (
	"slices"
	"testing"

	"github.com/xujipm/hcutop/internal/model"
)

func TestDeviceReports(t *testing.T) {
	tests := []struct {
		label, data                    string
		id                             int
		util, used, total, temp, power float64
	}{
		{"older DTK JSON with warning", `Error: feature unavailable
{"card4":{"Card Series":"Z100L","Average Graphics Package Power (W)":"58.0","Temperature (Sensor edge) (C)":"39.0","Temperature (Sensor mem) (C)":"44.0","":"","":"", "DCU use (%)":"0","vram Total Memory (MiB)":"32752","vram Total Used Memory (MiB)":"2"}}
Warning: One or more commands failed`, 4, 0, 2, 32752, 39, 58},
		{"array", `[{"Host Name":"fixture"},{"Device Index":2,"HCU Utilization (%)":"7.5%","vram_total_bytes":1073741824,"Used VRAM (KiB)":2048,"Temperature (C)":"51C","Power (W)":"87W"}]`, 2, 7.5, 2, 1024, 51, 87},
		{"classic DCU", "DCU Temp AvgPwr Fan Perf PwrCap VRAM% DCU%\n2 45.5c 30.0W 0.0% auto 400.0W 0% 37%", 2, 37, -1, -1, 45.5, 30},
		{"HCU", "HCU Temp AvgPwr Perf PwrCap VRAM% HCU% Mode\n3 57.0C 114.0W auto 350.0W 90% 0.0% Normal", 3, 0, -1, -1, 57, 114},
		{"wide", "HCU Temp AvgPwr Perf PwrCap VRAM% HCU% Dec% Enc% Mode\n0 31.0C 122.0W auto 800.0W 1% 12.3% 8.0% 0.0% Normal", 0, 12.3, -1, -1, 31, 122},
		{"missing information", "DCU[3]: DCU use (%): N/A\nDCU[3]: vram Total Memory (B): 2147483648\nDCU[3]: vis_vram Total Used Memory (B): 1048576\nDCU[3]: Average Graphics Package Power (W): 21", 3, -1, -1, 2048, -1, 21},
	}
	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			cards := Devices([]byte(tt.data))
			if len(cards) != 1 {
				t.Fatalf("cards = %+v", cards)
			}
			d := cards[0]
			got := []float64{float64(d.ID), model.Get(d.Util), model.Get(d.Used), model.Get(d.Total), model.Get(d.Temp), model.Get(d.Power)}
			want := []float64{float64(tt.id), tt.util, tt.used, tt.total, tt.temp, tt.power}
			if !slices.Equal(got, want) {
				t.Fatalf("got %v, want %v", got, want)
			}
		})
	}
}

func TestOfficialFields(t *testing.T) {
	cards := Devices([]byte(`HCU[10] : Card Series: K100_AI
HCU[10] : PCI Bus: 0000:B5:00.0 --> OAM ID: 0
HCU[10] : HCU use (%): 7.4
HCU[10] : Temperature (Sensor junction) (C): 42.0
HCU[10] : Temperature (Sensor mem) (C): 29.0
HCU[10] : Temperature (Sensor core) (C): 33.0
HCU[10] : Temperature (Sensor edge) (C): 34.0
HCU[10] : mclk clock level: 0 (1000Mhz)
HCU[10] : sclk clock level: 5 (1400Mhz)
HCU[10] : vram Total Memory (MiB): 65520
HCU[10] : vram Total Used Memory (MiB): 32760
HCU[10] : gtt Total Used Memory (MiB): 33
HCU[1]  : Device ID: 0x6320`))
	if len(cards) != 2 || cards[0].ID != 1 {
		t.Fatal(cards)
	}
	d := cards[1]
	if d.Name != "K100_AI" || d.Bus != "0000:b5:00.0" || *d.Temp != 34 || *d.Core != 33 || *d.MemTemp != 29 || *d.Junction != 42 || *d.Memory != 50 || *d.SCLK != 1400 || *d.MCLK != 1000 {
		t.Fatalf("wrong fields: %+v", d)
	}
	for _, s := range []string{"", "error", "hy-smi: Permission denied", "[broken]", "HCU Temp AvgPwr Perf\n0 32C 40W", "some PID: 7"} {
		if len(Devices([]byte(s))) > 0 {
			t.Errorf("unexpected device from %q", s)
		}
	}
}

func TestPIDList(t *testing.T) {
	data := []byte(`PIDs for KFD processes:
PID: 812
 PASID: 1
 HCU Index: ['2', '1']
 VRAM USED(MiB): 1234
PID: 900
 DCU Index: [0]
 VRAM USED(B): 3145728
 DCU(%): 45.5`)
	ps, ok := Processes(data)
	if !ok || len(ps) != 2 || !slices.Equal(ps[0].Devices, []int{1, 2}) || *ps[0].VRAM != 1234 || ps[0].LocalVRAM(2) != nil || *ps[1].LocalVRAM(0) != 3 || *ps[1].Util != 45.5 {
		t.Fatal(ps)
	}
	if ps, ok := Processes([]byte("No KFD PIDs currently running!")); !ok || len(ps) > 0 {
		t.Fatal("idle is known")
	}
	if _, ok := Processes([]byte("permission denied")); ok {
		t.Fatal("failure is not idle")
	}
}

func FuzzReport(f *testing.F) {
	f.Add([]byte("HCU[1] : HCU use (%): 78.5"))
	f.Add([]byte("Driver Version: 6.3.1\nHCU[2] : SMC Firmware Version: 00.04.01.00"))
	f.Add([]byte(`{"system":{"Driver Version":"6.3.31"},"card1":{"firmware":{"MEC2":49}}}`))
	f.Add([]byte("Version 1.19.0 (time and date)"))
	f.Add([]byte(`{"card0":{"Device ID":"0x6320"}}`))
	f.Add([]byte("PID: 2\nVRAM USED(MiB): 2\n"))
	f.Add([]byte("Device 0:\nPhysical Device: 0\nGlobal memory: 100 bytes\nUsage memory: 0 bytes"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		parseToolVersion(raw)
		Devices(raw)
		Processes(raw)
		VirtualReport(raw)
	})
}

func TestVirtualReportKeepsPhysicalIndexSeparate(t *testing.T) {
	raw := `Device 2:
Physical Device: 4
Compute units: 96
Global memory: 2147483648 bytes
Usage memory: 1048576 bytes (0.05%)
Device 0:
Physical Device: 4
Global memory: 1073741824 bytes
Usage memory: 0 bytes
Device 1:
Compute units: 12
Usage memory: 1000 bytes`
	ds := VirtualReport([]byte(raw))
	if len(ds) != 2 || ds[0].ID != 0 || ds[1].ID != 2 || *ds[0].PhysicalID != 4 || *ds[1].PhysicalID != 4 || *ds[1].ComputeUnits != 96 || *ds[1].Used != 1 || *ds[0].Used != 0 {
		t.Fatal(ds)
	}
	if len(Devices([]byte(raw))) > 0 {
		t.Fatal("virtual records entered the live device path")
	}
}

func TestPIDTableWithCountOnly(t *testing.T) {
	ps, ok := Processes([]byte("PID PROCESS NAME GPU(s) VRAM USED(B) SDMA USED(B) CU OCCUPANCY\n9831 a job 2 16777216 0 90"))
	if !ok || len(ps) != 1 || len(ps[0].Devices) != 0 || model.Get(ps[0].VRAM) != 16 || ps[0].LocalVRAM(2) != nil {
		t.Fatal(ps)
	}
	s := model.Snapshot{Processes: ps, ProcSource: "hy-smi"}
	s.Normalize()
	if !s.PartialProcesses || len(s.Warnings) == 0 {
		t.Fatal("unmapped PID has no warning")
	}
}
