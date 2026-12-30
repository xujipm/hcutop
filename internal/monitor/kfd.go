package monitor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"

	"github.com/xujipm/hcutop/internal/model"
)

const maxProcesses = 4096

var errKFD = errors.New("no reliable KFD-to-DRM mapping or process access")

func (fs roots) kfdProcesses(ctx context.Context, cards []drmDevice) ([]model.Process, error) {
	byGPU := map[int]int{}
	for _, card := range cards {
		if card.gpuID <= 0 {
			return nil, errKFD
		}
		byGPU[card.gpuID] = card.id
	}
	if len(cards) == 0 || len(byGPU) != len(cards) {
		return nil, errKFD
	}
	dir := fs.kfd() + "/proc"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errKFD
	}
	var rows []model.Process
	var partial error
	for i, ent := range entries {
		if err := ctx.Err(); err != nil {
			return rows, err
		}
		if i >= maxProcesses {
			partial = errors.New("KFD process limit reached")
			break
		}
		pid, ok := integer(ent.Name())
		if !ok || pid == 0 {
			continue
		}
		root := dir + "/" + ent.Name()
		queued := map[int]bool{}
		qs, qerr := os.ReadDir(root + "/queues")
		for j, q := range qs {
			if j >= 512 {
				partial = errors.New("KFD queue limit reached")
				break
			}
			gpu, parsed := integer(text(root + "/queues/" + q.Name() + "/gpuid"))
			if parsed {
				queued[gpu] = true
			}
		}
		p := model.Process{PID: pid}
		missing, totalKnown := 0, true
		for gpu, id := range byGPU {
			v := scaled(root+"/vram_"+strconv.Itoa(gpu), model.MiB)
			if v == nil {
				missing++
			}
			// A queue can be active without local memory. Conversely a workload
			// may retain allocations between kernels. Keep both, mark the distinction.
			if !queued[gpu] && model.Get(v) <= 0 {
				continue
			}
			p.Devices = append(p.Devices, id)
			p.Alloc = append(p.Alloc, model.Allocation{Device: id, VRAM: v, Queued: queued[gpu]})
			if v == nil {
				totalKnown = false
			}
			p.VRAM = model.Add(p.VRAM, v)
		}
		if !totalKnown {
			p.VRAM = nil
		}
		if os.IsPermission(qerr) || (missing == len(cards) && len(queued) == 0) {
			// A PID can exit between directory enumeration and a file read.
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				partial = fmt.Errorf("some KFD accounting files are inaccessible")
			}
		}
		if len(p.Devices) > 0 {
			slices.Sort(p.Devices)
			slices.SortFunc(p.Alloc, func(a, b model.Allocation) int { return a.Device - b.Device })
			rows = append(rows, p)
		}
	}
	slices.SortFunc(rows, func(a, b model.Process) int { return a.PID - b.PID })
	return rows, partial
}
