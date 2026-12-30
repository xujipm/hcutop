package monitor

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/xujipm/hcutop/internal/model"
)

// Demo is explicitly selected. It has no live fallback, device or host reads.
type Demo struct{ Step int }

func wave(n, base, amplitude float64) float64 {
	v := base + amplitude*(.64*math.Sin(n*.32)+.26*math.Cos(n*.76)+.1*math.Sin(n*1.86))
	return math.Round(v*10) / 10
}

func (d *Demo) Read(ctx context.Context) (model.Snapshot, error) {
	if ctx.Err() != nil {
		return model.Snapshot{}, ctx.Err()
	}
	s := DemoFrame(d.Step)
	d.Step++
	return s, nil
}

func DemoFrame(step int) model.Snapshot {
	n := float64(step)
	f := model.Num
	s := model.Snapshot{Time: time.Now(), Source: "demo", IDSpace: "demo", ProcSource: "demo"}
	s.System = model.SystemInfo{OS: "Ubuntu 22.04.5 LTS", Kernel: "5.15.0-139-generic", Driver: "6.3.31-V1.5.3", DTK: "26.04.1", SMI: "1.19.0", HYHAL: "1.4.2"}
	s.Host = model.Host{Name: "node-08", CPU: f(wave(n, 46, 22)), RAM: f(wave(n*.35, 375822, 24813)), Total: f(1048576), Swap: f(0), SwapTotal: f(32768), Load: []float64{46.62, 40.15, 36.57}, Uptime: f(1946010 + n*2)}
	s.Parents = []model.Process{
		{PID: 1, Name: "systemd", User: "root", State: "S"},
		{PID: 3015, PPID: 1, Name: "slurmstepd", User: "root", State: "S"},
		{PID: 17768, PPID: 3015, Name: "torchrun", User: "lin", State: "S"},
		{PID: 31960, PPID: 1, Name: "inference", User: "serve", State: "S"},
		{PID: 40411, PPID: 1, Name: "jupyter-lab", User: "mei", State: "S"},
	}
	for id := 0; id < 8; id++ {
		t := float64(id)
		// Simulate checkpoints, distributed training and separate inference queues.
		phase := math.Mod(n+184000+0.6*t, 46)
		util := wave(n+t*2, 90-t*2.3, 10)
		if phase > 28 && phase < 36 {
			util = wave(n+t*3, 26+t*5, 14)
		}
		if phase > 41 {
			util *= .82
		}
		mem := wave(n*.22+t, 49440+t*736, 2138)
		if phase > 21 && phase < 38 {
			mem -= 9600
		}
		if id == 0 && phase < 6 {
			mem += 10240
		}
		cpu := wave(n+t, 378, 185)
		name, user, cmd := "python", "lin", fmt.Sprintf("python train.py --rank %d --bf16", id)
		pid, ppid, age := 17820+id, 17768, 11436.0
		switch id {
		case 4, 5:
			util = wave(n+t*2, 55, 43)
			mem = wave(n*.53+t, 34300, 15613)
			pid, ppid = 32000+id, 31960
			name, user = "worker", "serve"
			cmd = fmt.Sprintf("worker --shard %d --batch 32", id-4)
			cpu = wave(n-t, 89, 64)
			age = 77352
		case 6:
			util = wave(n*1.3, 22, 20)
			mem = wave(n*.41, 13200, 2531)
			pid, ppid = 41582, 40411
			name, user, cmd = "python", "mei", "python -m ipykernel_launcher"
			cpu = wave(n+10, 53, 37)
			age = 1938
		case 7:
			util = 0
			mem = 2
		}
		temp := wave(n*.62+t, 38+util*.35, 3)
		watts := wave(n+t, 45+util*2.9, 11)
		dev := model.Device{ID: id, Name: "K100_AI", Bus: fmt.Sprintf("0000:%02x:00.0", 0x18+id*16), DeviceID: "0x6320", Used: f(math.Round(mem)), Total: f(65520), Util: f(util),
			VBIOS: "6.312.002400Q.984889", Firmware: map[string]string{"SMC": "00.04.06.00", "MEC": "48", "MEC2": "48", "RLC": "2", "SDMA": "12", "SDMA2": "12"},
			Temp: f(temp), Junction: f(temp + 7), MemTemp: f(temp - 4), Power: f(watts), Cap: f(350), SCLK: f(600 + math.Round(util*10)), MCLK: f(1200), Mode: "Normal", Perf: "auto"}
		s.Devices = append(s.Devices, dev)
		if id == 7 {
			continue
		}
		allocation := math.Round(mem) - 220
		if id == 4 || id == 5 {
			allocation -= 512
		}
		s.Processes = append(s.Processes, model.Process{
			PID: pid, PPID: ppid, Start: uint64(5000 + id), Devices: []int{id}, Name: name, User: user, Command: cmd, State: "R",
			VRAM: f(allocation), Util: f(util), RSS: f(math.Round(mem * .39)), CPU: f(cpu), Age: f(age + 2*n),
			Alloc: []model.Allocation{{Device: id, VRAM: f(allocation), Queued: true}},
		})
	}
	s.Processes = append(s.Processes, model.Process{PID: 31988, PPID: 31960, Start: 4000, Devices: []int{4, 5}, Name: "scheduler", User: "serve", Command: "scheduler --workers 2", State: "S", VRAM: f(1024), RSS: f(1536), CPU: f(wave(n, 7, 4)), Age: f(77358 + 2*n),
		Alloc: []model.Allocation{{Device: 4, VRAM: f(512), Queued: true}, {Device: 5, VRAM: f(512), Queued: true}}})
	s.Normalize()
	return s
}
