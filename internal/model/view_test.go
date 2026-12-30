package model

import (
	"math"
	"slices"
	"testing"
)

func TestMeasurements(t *testing.T) {
	for _, v := range []float64{-1, math.NaN(), math.Inf(1)} {
		if Num(v) != nil {
			t.Fatal(v)
		}
	}
	if Percent(Num(1), Num(0)) != nil || Get(Percent(Num(0), Num(1))) != 0 {
		t.Fatal("zero math")
	}
	if Clean("\x1b[31mhi\x00\r\n\u202e", 99) != "[31mhi" || Clean("海光", 5) != "海" {
		t.Fatal("text cleaning")
	}
	ds := []Device{{ID: 1, Util: Num(42), Used: Num(1), Power: Num(100), Total: Num(4), Temp: Num(63)}, {ID: 2, Util: Num(22), Power: Num(12), Used: Num(3), Total: Num(8), Temp: Num(52)}}
	s := Summarize(ds)
	if Get(s.Total) != 12 || Get(s.Used) != 4 || Get(s.Util) != 32 || Get(s.Power) != 112 || Get(s.Peak) != 63 {
		t.Fatal(s)
	}
	ds = append(ds, Device{ID: 3})
	partial := Summarize(ds)
	if partial.Total != nil || partial.Util != nil || partial.Power != nil {
		t.Fatal("partial totals presented as complete")
	}
}

func TestFilterAndSort(t *testing.T) {
	for _, bad := range []string{"-1", "2-1", "1,", "1--1", "65536", "1-9999", "x"} {
		if _, err := DeviceList(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	ids, err := DeviceList("2,0-1,5")
	if err != nil || len(ids) != 4 || !ids[2] || ids[4] {
		t.Fatal(ids, err)
	}
	s := Snapshot{Devices: []Device{{ID: 0}, {ID: 4}}, Processes: []Process{
		{PID: 11, Devices: []int{0, 4}, User: "lee", Command: "Python run.py", VRAM: Num(25), PPID: 1},
		{PID: 4, Devices: []int{4}, User: "ali", Name: "worker", VRAM: Num(0), PPID: 2},
		{PID: 12, Name: "?", User: "?", PPID: 2},
	}, Parents: []Process{{PID: 1}, {PID: 2}}}
	f := Filter{Devices: ids, Query: "PYTHON", User: "lee", PID: 11}
	filtered := f.Apply(s)
	if len(filtered.Devices) != 1 || len(filtered.Processes) != 1 || len(filtered.Parents) != 1 || len(s.Processes) != 3 || filtered.Parents[0].PID != 1 {
		t.Fatal(filtered)
	}
	if DeviceString(filtered.Processes[0].Devices) != "0,4" || DeviceString(nil) != "?" {
		t.Fatal("IDs")
	}
	for _, column := range Columns {
		for _, rev := range []bool{false, true} {
			ps := slices.Clone(s.Processes)
			Sort{column, rev}.Order(ps)
			if column == "vram" && (ps[2].PID != 12 || (ps[0].PID == 11) == rev) {
				t.Fatal(ps)
			}
		}
	}
}
