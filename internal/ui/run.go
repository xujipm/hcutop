package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/xujipm/hcutop/internal/model"
	"github.com/xujipm/hcutop/internal/monitor"
)

func Run(ctx context.Context, source monitor.Source, cfg Config) error {
	screen, err := tcell.NewScreen()
	if err != nil {
		return fmt.Errorf("terminal: %w (try -1)", err)
	}
	if err := screen.Init(); err != nil {
		return fmt.Errorf("terminal: %w (try -1)", err)
	}
	defer screen.Fini()
	if !cfg.NoMouse {
		screen.EnableMouse(tcell.MouseButtonEvents)
	}
	return runScreen(ctx, screen, source, cfg)
}

type result struct {
	s   model.Snapshot
	err error
}

// The event loop owns all state and draws the last complete snapshot. A slow
// query cannot stall input, produce overlapping reads or queue missed ticks.
func runScreen(parent context.Context, screen tcell.Screen, source monitor.Source, cfg Config) error {
	ctx, cancel := context.WithCancel(parent)
	events := make(chan tcell.Event, 24)
	stop := make(chan struct{})
	go screen.ChannelEvents(events, stop)
	defer close(stop)
	results := make(chan result, 1)
	u := newState(cfg)
	defer func() {
		cancel()
		if u.loading {
			select {
			case <-results:
			case <-time.After(500 * time.Millisecond):
			}
		}
	}()
	timer := time.NewTimer(0)
	defer timer.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var last time.Time
	reschedule := func() {
		timer.Stop()
		if u.paused || u.loading || u.finished {
			return
		}
		delay := u.Interval
		if u.failures > 0 {
			delay = min(time.Minute, u.Interval<<min(5, u.failures))
		}
		timer.Reset(max(time.Duration(0), time.Until(last.Add(delay))))
	}
	u.paint(screen)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			if u.loading || u.paused || u.finished {
				continue
			}
			u.loading = true
			go func() { s, err := source.Read(ctx); results <- result{s, err} }()
			continue
		case <-tick.C:
			u.now = time.Now()
			if !u.stale() {
				continue
			}
		case r := <-results:
			u.loading = false
			last = time.Now()
			switch {
			case errors.Is(r.err, io.EOF):
				u.finished = true
			case r.err != nil:
				u.failures++
				u.failure = r.err.Error()
			default:
				u.push(r.s)
			}
			reschedule()
		case ev, open := <-events:
			if !open {
				return nil
			}
			switch e := ev.(type) {
			case *tcell.EventResize:
				screen.Sync()
			case *tcell.EventKey:
				old, interval := u.paused, u.Interval
				if u.key(e) {
					return nil
				}
				if old != u.paused || interval != u.Interval {
					u.now = time.Now()
					reschedule()
				}
				if e.Key() == tcell.KeyF5 || e.Key() == tcell.KeyCtrlR || e.Key() == tcell.KeyCtrlL || e.Key() == tcell.KeyRune && e.Rune() == 'r' && !u.search {
					screen.Sync()
				}
			case *tcell.EventMouse:
				u.mouse(e)
			case *tcell.EventError:
				return e
			default:
				continue
			}
		}
		u.paint(screen)
	}
}
