package cli

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/xujipm/hcutop/internal/model"
)

func fmtNum(v model.Value) string {
	if v == nil {
		return "--"
	}
	return strconv.FormatFloat(math.Round(*v*10)/10, 'f', -1, 64)
}

func versionLines(b *strings.Builder, sys model.SystemInfo, sources bool) {
	show := func(value, source string) string {
		if sources && source != "" && value != "" {
			return value + " (" + source + ")"
		}
		return cmp.Or(value, "--")
	}
	fmt.Fprintf(b, "Driver %s   DTK %s   hy-smi %s   HYHAL %s\n",
		show(sys.Driver, sys.DriverSource), show(sys.DTK, sys.DTKSource), show(sys.SMI, sys.SMISource), show(sys.HYHAL, sys.HYHALSource))
	fmt.Fprintf(b, "Kernel %s   OS %s\n", cmp.Or(sys.Kernel, "--"), cmp.Or(sys.OS, "--"))
}

func cardVersions(d model.Device) string {
	info := "VBIOS " + cmp.Or(d.VBIOS, "--") + "   Firmware " + cmp.Or(d.FirmwareText(), "--")
	if d.Driver != "" {
		info = "Driver " + d.Driver + "   " + info
	}
	return info
}

func plain(w io.Writer, s model.Snapshot) error {
	var b strings.Builder
	clean := func(v string) string { return model.Clean(v, 4096) }
	fmt.Fprintf(&b, "hcutop %s  %s  %s  [%s / %s]  IDs=%s  read-only\n", Version, s.Time.Local().Format("2006-01-02 15:04:05 MST"), clean(s.Host.Name), s.Source, clean(s.ProcSource), clean(s.IDSpace))
	versionLines(&b, s.System, false)
	fmt.Fprintf(&b, "CPU %s%%  RAM %s/%s MiB  SWAP %s/%s MiB", fmtNum(s.Host.CPU), fmtNum(s.Host.RAM), fmtNum(s.Host.Total), fmtNum(s.Host.Swap), fmtNum(s.Host.SwapTotal))
	if a := s.Host.Load; len(a) >= 3 {
		fmt.Fprintf(&b, "  Load %.2f %.2f %.2f", a[0], a[1], a[2])
	}
	fmt.Fprintf(&b, "\n\n%d %s\n", len(s.Devices), plural(len(s.Devices), "device", "devices"))
	table := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, "ID\tMODEL\tPCI BUS\tHCU%\tVRAM MiB\tVRAM%\tTEMP C\tPOWER W\tSCLK MHz")
	for _, d := range s.Devices {
		bus := d.Bus
		if bus == "" {
			bus = "--"
		}
		fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s/%s\t%s\t%s\t%s/%s\t%s\n", d.ID, clean(d.Name), clean(bus), fmtNum(d.Util), fmtNum(d.Used), fmtNum(d.Total), fmtNum(d.Memory), fmtNum(d.Temp), fmtNum(d.Power), fmtNum(d.Cap), fmtNum(d.SCLK))
	}
	table.Flush()
	for _, d := range s.Devices {
		if d.VBIOS != "" || len(d.Firmware) > 0 || d.Driver != "" {
			fmt.Fprintf(&b, "HCU[%d]   %s\n", d.ID, cardVersions(d))
		}
	}
	switch {
	case s.ProcSource == "disabled":
		fmt.Fprintln(&b, "\nProcess collection disabled")
	case !s.ProcKnown():
		fmt.Fprintln(&b, "\nProcess data unavailable")
	case len(s.Processes) == 0:
		fmt.Fprintln(&b, "\nNo matching HCU processes")
	default:
		fmt.Fprintf(&b, "\n%d %s (VRAM totals across devices)\n", len(s.Processes), plural(len(s.Processes), "process", "processes"))
		fmt.Fprintln(table, "HCU\tPID\tUSER\tVRAM MiB\tHCU%\tCPU%\tRSS MiB\tAGE s\tCOMMAND")
		for _, p := range s.Processes {
			fmt.Fprintf(table, "%s\t%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", model.DeviceString(p.Devices), p.PID, clean(p.User), fmtNum(p.VRAM), fmtNum(p.Util), fmtNum(p.CPU), fmtNum(p.RSS), fmtNum(p.Age), clean(p.Label()))
		}
		table.Flush()
	}
	for _, warning := range s.Warnings {
		fmt.Fprintln(&b, "Warning:", clean(warning))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func plural(n int, singular, multiple string) string {
	if n == 1 {
		return singular
	}
	return multiple
}

// Text exposition only. No port is opened, and usernames/commands never
// appear as labels. Missing measurements are omitted, not silently zeroed.
func prometheus(w io.Writer, s model.Snapshot) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# TYPE hcutop_devices gauge\nhcutop_devices{source=%q,id_space=%q} %d\n", s.Source, s.IDSpace, len(s.Devices))
	metrics := []struct {
		name   string
		get    func(model.Device) model.Value
		factor float64
	}{
		{"utilization_ratio", func(d model.Device) model.Value { return d.Util }, 0.01},
		{"vram_used_bytes", func(d model.Device) model.Value { return d.Used }, model.MiB},
		{"vram_total_bytes", func(d model.Device) model.Value { return d.Total }, model.MiB},
		{"temperature_celsius", func(d model.Device) model.Value { return d.Temp }, 1},
		{"power_watts", func(d model.Device) model.Value { return d.Power }, 1},
		{"power_cap_watts", func(d model.Device) model.Value { return d.Cap }, 1},
		{"core_clock_hertz", func(d model.Device) model.Value { return d.SCLK }, 1e6},
	}
	for _, m := range metrics {
		fmt.Fprintf(&b, "# TYPE hcutop_%s gauge\n", m.name)
		for _, d := range s.Devices {
			if v := m.get(d); v != nil {
				fmt.Fprintf(&b, "hcutop_%s{device=\"%d\",source=%q,id_space=%q} %s\n", m.name, d.ID, s.Source, s.IDSpace, strconv.FormatFloat(*v*m.factor, 'f', -1, 64))
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
