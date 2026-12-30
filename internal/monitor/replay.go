package monitor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/xujipm/hcutop/internal/model"
	"github.com/xujipm/hcutop/internal/smi"
)

type Replay struct {
	frames []model.Snapshot
	pos    int
}

func (r *Replay) Len() int { return len(r.frames) }
func (r *Replay) Read(ctx context.Context) (model.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return model.Snapshot{}, err
	}
	if r.pos == len(r.frames) {
		return model.Snapshot{}, io.EOF
	}
	s := r.frames[r.pos]
	r.pos++
	return s, nil
}

func Load(file string, showArgs bool) (*Replay, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseReplay(f, showArgs)
}

// Filtered recordings may retain per-process identifiers for cards outside
// the current view. Unique *row* IDs still matter for history and selection.
func validFrame(s model.Snapshot) bool {
	if s.Time.IsZero() || len(s.Devices) == 0 {
		return false
	}
	switch s.IDSpace {
	case "drm", "hy-smi", "demo", "virtual":
	default:
		return false
	}
	cards := make(map[int]bool)
	for _, d := range s.Devices {
		if d.ID < 0 || d.ID > 65535 || cards[d.ID] || (d.Util != nil && (*d.Util < 0 || *d.Util > 100)) {
			return false
		}
		cards[d.ID] = true
	}
	ids := make(map[int]bool)
	for _, list := range [][]model.Process{s.Processes, s.Parents} {
		for _, p := range list {
			if p.PID < 1 || p.PID > 4194304 || ids[p.PID] || len(p.Devices) > 1024 || len(p.Alloc) > 1024 {
				return false
			}
			ids[p.PID] = true
		}
	}
	return true
}

func ParseReplay(input io.Reader, showArgs bool) (*Replay, error) {
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("replay exceeds 32 MiB")
	}
	var r Replay
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		var s model.Snapshot
		err := dec.Decode(&s)
		if errors.Is(err, io.EOF) {
			break
		}
		if len(r.frames) == 0 && s.Schema == "" {
			break
		}
		if err != nil || s.Schema != model.Schema || !validFrame(s) {
			return nil, fmt.Errorf("invalid hcutop frame %d", len(r.frames)+1)
		}
		if len(r.frames) >= 10000 || len(s.Devices) > 1024 || len(s.Processes) > maxProcesses || len(s.Parents) > 512 {
			return nil, errors.New("replay exceeds supported frame or row count")
		}
		if !showArgs {
			for i := range s.Processes {
				s.Processes[i].Command = ""
			}
			for i := range s.Parents {
				s.Parents[i].Command = ""
			}
		}
		s.Source = "replay"
		s.Normalize()
		r.frames = append(r.frames, s)
	}
	if len(r.frames) > 0 {
		return &r, nil
	}
	if len(data) > smi.MaxOutput {
		return nil, errors.New("raw hy-smi report exceeds 2 MiB")
	}
	s := model.Snapshot{Time: time.Now(), Source: "replay", IDSpace: "hy-smi", ProcSource: "unavailable", Host: model.Host{Name: "offline"}}
	s.Devices, s.System = smi.Report(data)
	if len(s.Devices) == 0 {
		s.Devices = smi.VirtualReport(data)
		if len(s.Devices) > 0 {
			s.IDSpace = "virtual"
			s.Warn("saved virtual report, IDs local to this report")
		}
	}
	if len(s.Devices) == 0 {
		return nil, errors.New("no cards in input; use a hy-smi report or hcutop --json")
	}
	if ps, ok := smi.Processes(data); ok && s.IDSpace != "virtual" {
		s.Processes = ps
		s.ProcSource = "report"
	}
	if len(s.Devices) > 1024 || len(s.Processes) > maxProcesses {
		return nil, errors.New("report exceeds supported row count")
	}
	s.Normalize()
	r.frames = append(r.frames, s)
	return &r, nil
}
