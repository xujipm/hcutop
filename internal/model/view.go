package model

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type Filter struct {
	Devices map[int]bool
	User    string
	PID     int
	Query   string
}

func DeviceList(value string) (map[int]bool, error) {
	if value == "" {
		return nil, nil
	}
	result := map[int]bool{}
	for item := range strings.SplitSeq(value, ",") {
		a, b, span := strings.Cut(strings.TrimSpace(item), "-")
		lo, err := strconv.ParseUint(a, 10, 16)
		hi := lo
		if err == nil && span {
			hi, err = strconv.ParseUint(b, 10, 16)
		}
		if err != nil || lo > hi || hi-lo > 4095 {
			return nil, fmt.Errorf("invalid device range %q (example 0,2-4)", item)
		}
		for i := lo; i <= hi; i++ {
			result[int(i)] = true
		}
	}
	return result, nil
}

func DeviceString(ids []int) string {
	if len(ids) == 0 {
		return "?"
	}
	values := make([]string, len(ids))
	for i, n := range ids {
		values[i] = strconv.Itoa(n)
	}
	return strings.Join(values, ",")
}

func (f Filter) Match(p Process) bool {
	if f.PID != 0 && p.PID != f.PID {
		return false
	}
	if f.User != "" && f.User != p.User {
		return false
	}
	if len(f.Devices) > 0 && !slices.ContainsFunc(p.Devices, func(id int) bool { return f.Devices[id] }) {
		return false
	}
	if f.Query != "" {
		text := fmt.Sprintf("%d %s %s %s %s", p.PID, p.User, p.Name, p.Command, DeviceString(p.Devices))
		if !strings.Contains(strings.ToLower(text), strings.ToLower(f.Query)) {
			return false
		}
	}
	return true
}

// Apply also prunes ancestors outside the selected process tree. Do not
// accidentally export unrelated process details in a filtered snapshot.
func (f Filter) Apply(s Snapshot) Snapshot {
	if len(f.Devices) > 0 {
		var cards []Device
		for _, d := range s.Devices {
			if f.Devices[d.ID] {
				cards = append(cards, d)
			}
		}
		s.Devices = cards
	}
	if len(f.Devices) == 0 && f.PID == 0 && f.User == "" && f.Query == "" {
		return s
	}
	ps := make([]Process, 0, len(s.Processes))
	lookup := map[int]Process{}
	for _, p := range s.Parents {
		lookup[p.PID] = p
	}
	used := map[int]bool{}
	s.Parents = nil
	for _, p := range s.Processes {
		if !f.Match(p) {
			continue
		}
		ps = append(ps, p)
		for parent := p.PPID; parent > 0 && !used[parent]; {
			a, ok := lookup[parent]
			if !ok {
				break
			}
			used[parent] = true
			s.Parents = append(s.Parents, a)
			parent = a.PPID
		}
	}
	s.Processes = ps
	return s
}

var Columns = []string{"device", "user", "pid", "vram", "util", "cpu", "rss", "time"}

type Sort struct {
	Column  string
	Reverse bool
}

func (s Sort) Descending() bool {
	return (s.Column != "device" && s.Column != "user") != s.Reverse
}

func columnNumber(p Process, col string) Value {
	switch col {
	case "vram":
		return p.VRAM
	case "cpu":
		return p.CPU
	case "util":
		return p.Util
	case "rss":
		return p.RSS
	case "time":
		return p.Age
	}
	return nil
}

func (s Sort) Order(ps []Process) {
	slices.SortFunc(ps, func(a, b Process) int {
		var d int
		switch s.Column {
		case "device":
			if len(a.Devices) == 0 || len(b.Devices) == 0 {
				if len(a.Devices) != len(b.Devices) {
					return cmp.Compare(len(b.Devices), len(a.Devices))
				}
			} else {
				d = cmp.Compare(a.Devices[0], b.Devices[0])
			}
		case "user":
			d = cmp.Compare(a.User, b.User)
		case "pid":
			d = cmp.Compare(a.PID, b.PID)
		default:
			x, y := columnNumber(a, s.Column), columnNumber(b, s.Column)
			if (x == nil) != (y == nil) {
				if x == nil {
					return 1
				}
				return -1
			}
			d = cmp.Compare(Get(x), Get(y))
		}
		if d == 0 {
			return cmp.Compare(a.PID, b.PID)
		}
		if s.Descending() {
			return -d
		}
		return d
	})
}

type Summary struct {
	Used, Total, Power, Util, Peak Value
}

func Summarize(ds []Device) Summary {
	var r Summary
	allPower, allMem, allUtil := true, true, true
	for _, d := range ds {
		if d.Power == nil {
			allPower = false
		}
		if d.Used == nil || d.Total == nil {
			allMem = false
		}
		if d.Util == nil {
			allUtil = false
		}
		r.Used = Add(r.Used, d.Used)
		r.Total = Add(r.Total, d.Total)
		r.Power = Add(r.Power, d.Power)
		r.Util = Add(r.Util, d.Util)
		if Get(d.Temp) > Get(r.Peak) {
			r.Peak = d.Temp
		}
	}
	if allUtil && r.Util != nil && len(ds) > 0 {
		r.Util = Num(*r.Util / float64(len(ds)))
	} else {
		r.Util = nil
	}
	if !allPower {
		r.Power = nil
	}
	if !allMem {
		r.Used = nil
		r.Total = nil
	}
	return r
}
