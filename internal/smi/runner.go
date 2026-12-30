package smi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/xujipm/hcutop/internal/model"
)

const MaxOutput = 2 << 20

// The only possible argument lists. No forwarding, shell interpolation,
// privilege escalation, one-second counter queries, or device control.
type query uint8

const (
	fullJSON query = iota
	fullText
	basicText
	overview
	identify
	inventory
	driverOnly
	toolVersion
	processes
)

func args(q query) []string {
	switch q {
	case fullJSON, fullText, basicText:
		a := []string{"--showuse", "--showmeminfo", "vram", "--showtemp", "--showpower"}
		if q != basicText {
			a = append(a, "--showmaxpower", "--showclocks", "--showbus", "--showproductname")
		}
		if q == fullJSON {
			a = append(a, "--json")
		}
		return a
	case overview:
		return nil
	case identify:
		return []string{"--showbus", "--showproductname"}
	case inventory:
		return []string{"--showbus", "--showproductname", "--showdriverversion", "--showvbios", "--showfwinfo"}
	case driverOnly:
		return []string{"--showdriverversion"}
	case toolVersion:
		return []string{"--version"}
	case processes:
		return []string{"--showpids"}
	}
	panic("invalid internal query")
}

// Find prefers HYHAL as recommended by the HY-SMI manual. Never resolve a
// command relative to the current directory or use a shell to search PATH.
func Find(explicit string) (string, error) {
	if explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", errors.New("--smi-path must be an absolute executable path")
		}
		if _, err := exec.LookPath(explicit); err != nil {
			return "", errors.New("--smi-path is not executable")
		}
		return explicit, nil
	}
	fixed := []string{"/opt/hyhal/bin/hy-smi", "/usr/bin/hy-smi", "/usr/local/bin/hy-smi", "/opt/dtk/bin/hy-smi", "/usr/local/dtk/bin/hy-smi"}
	for _, bin := range fixed {
		if p, err := exec.LookPath(bin); err == nil {
			return p, nil
		}
	}
	if p, err := exec.LookPath("hy-smi"); err == nil && filepath.IsAbs(p) {
		return p, nil
	}
	for _, pattern := range []string{"/opt/dtk-*/bin/hy-smi", "/usr/local/dtk-*/bin/hy-smi"} {
		paths, _ := filepath.Glob(pattern)
		for _, bin := range slices.Backward(paths) {
			if p, err := exec.LookPath(bin); err == nil {
				return p, nil
			}
		}
	}
	return "", errors.New("hy-smi not found; check /opt/hyhal/bin/hy-smi or use --smi-path /absolute/path")
}

type buffer struct {
	data     bytes.Buffer
	limit    int
	overflow bool
}

func (b *buffer) Write(data []byte) (int, error) {
	n := len(data)
	if n > b.limit-b.data.Len() {
		data = data[:b.limit-b.data.Len()]
		b.overflow = true
	}
	_, _ = b.data.Write(data)
	return n, nil
}

var errTooLarge = errors.New("hy-smi output exceeded 2 MiB")

type Client struct {
	Path      string
	Timeout   time.Duration
	System    model.SystemInfo
	preferred query
	learned   bool
	failures  int
}

func (c *Client) run(ctx context.Context, q query) ([]byte, error) {
	if c.Path == "" {
		return nil, errors.New("hy-smi is unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Path, args(q)...)
	cmd.WaitDelay = 300 * time.Millisecond
	cmd.Env = append(os.Environ(), "LC_ALL=C", "PYTHONDONTWRITEBYTECODE=1")
	out := &buffer{limit: MaxOutput}
	errOut := &buffer{limit: 8192}
	cmd.Stdout = out
	cmd.Stderr = errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("hy-smi: %w", ctx.Err())
	}
	if out.overflow {
		return nil, errTooLarge
	}
	// Never echo a driver's untrusted output, serial numbers or environment.
	diag := strings.ToLower(errOut.data.String())
	if strings.Contains(diag, "permission denied") || strings.Contains(diag, "operation not permitted") {
		return out.data.Bytes(), errors.New("hy-smi: permission denied")
	}
	if err != nil {
		if _, ok := err.(*exec.ExitError); !ok {
			return nil, errors.New("cannot execute hy-smi; check path and runtime")
		}
		return out.data.Bytes(), fmt.Errorf("hy-smi: %w", err)
	}
	if q == toolVersion && out.data.Len() == 0 && !errOut.overflow {
		// Older argument parsers print their version to stderr.
		return errOut.data.Bytes(), nil
	}
	return out.data.Bytes(), nil
}

// Identify is invoked once per inventory, never once per device. Preserve
// basic PCI matching on old releases that reject the longer flag list.
func (c *Client) Identify(ctx context.Context, versions bool) ([]model.Device, error) {
	if versions {
		data, err := c.run(ctx, inventory)
		cards, sys := Report(data)
		c.System.Fill(sys)
		if len(cards) > 0 || (err != nil && !strings.Contains(err.Error(), "exit status")) || ctx.Err() != nil {
			return cards, err
		}
	}
	data, err := c.run(ctx, identify)
	cards, sys := Report(data)
	c.System.Fill(sys)
	return cards, err
}

// Some versions ignore --showdriverversion in combined queries.
func (c *Client) Driver(ctx context.Context) {
	if c.System.Driver == "" && ctx.Err() == nil {
		if driver, err := c.run(ctx, driverOnly); err == nil {
			_, info := Report(driver)
			c.System.Fill(info)
		}
	}
}

func (c *Client) Version(ctx context.Context) {
	if c.System.SMI != "" {
		return
	}
	if data, err := c.run(ctx, toolVersion); err == nil {
		if version := parseToolVersion(data); version != "" {
			c.System.SMI, c.System.SMISource = version, "hy-smi --version"
		}
	}
}

func (c *Client) Processes(ctx context.Context) ([]model.Process, error) {
	raw, err := c.run(ctx, processes)
	rows, ok := Processes(raw)
	if err != nil {
		return rows, err
	}
	if !ok {
		return nil, errors.New("unrecognized --showpids output")
	}
	return rows, nil
}

// Probe grammar only until a working query is found. Failed/hung commands
// never accumulate. A timeout ends the entire sample, with no retry burst.
func (c *Client) Sample(ctx context.Context) ([]model.Device, string, error) {
	tests := []query{fullJSON, fullText, basicText, overview}
	if c.learned {
		tests = []query{c.preferred}
	}
	var last error
	for _, q := range tests {
		data, err := c.run(ctx, q)
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.Is(err, errTooLarge) {
			return nil, "", err
		}
		cards, sys := Report(data)
		if slices.ContainsFunc(cards, func(d model.Device) bool { return d.Measured() }) {
			c.System.Fill(sys)
			c.learned = true
			c.preferred = q
			c.failures = 0
			var warning string
			if err != nil {
				warning = err.Error() + "; partial readings"
			}
			if q == overview && warning == "" {
				warning = "summary only; exact VRAM may be unavailable"
			}
			return cards, warning, nil
		}
		if err != nil {
			last = err
			if !strings.Contains(err.Error(), "exit status") {
				break
			}
		}
	}
	c.failures++
	if c.failures >= 3 {
		c.learned = false
	}
	if last != nil {
		return nil, "", last
	}
	return nil, "", errors.New("no HCU measurements in hy-smi output; check the driver or --backend sysfs")
}
