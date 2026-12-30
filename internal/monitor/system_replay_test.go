package monitor

import (
	"strings"
	"testing"
)

func TestReplayPlatformIsolation(t *testing.T) {
	t.Setenv("DTK_VERSION", "99.8.7")
	for _, raw := range []string{
		`{"schema":"hcutop/v1","time":"2026-01-01T12:00:00Z","id_space":"hy-smi","devices":[{"id":0,"name":"K100_AI"}]}`,
		`HCU[0] : Card Series: K100_AI`,
	} {
		r, err := ParseReplay(strings.NewReader(raw), false)
		if err != nil {
			t.Fatal(err)
		}
		s, err := r.Read(t.Context())
		if err != nil || s.System.DTK != "" || s.System.Kernel != "" || s.System.OS != "" || s.System.SMI != "" {
			t.Fatal(s, err)
		}
	}
	raw := `{"schema":"hcutop/v1","time":"2026-01-01T12:00:00Z","id_space":"hy-smi","system":{"kernel":"5.10\u001b\n","os":"Example\u202eLinux","dtk_version":"25.04.2"},"devices":[{"id":0,"name":"BW101","driver_version":"6.3.1","vbios_version":"1.2.3\u0007","firmware":{"SMC":"00.01.02.03","MEC\u202e":"47","SDMA":"N/A"}}]}`
	r, err := ParseReplay(strings.NewReader(raw), false)
	if err != nil {
		t.Fatal(err)
	}
	s, err := r.Read(t.Context())
	if err != nil || s.System.Kernel != "5.10" || s.System.OS != "ExampleLinux" || s.System.DTK != "25.04.2" || s.System.Driver != "6.3.1" || s.Devices[0].VBIOS != "1.2.3" || s.Devices[0].FirmwareText() != "SMC 00.01.02.03  MEC 47" {
		t.Fatal(s, err)
	}
}
