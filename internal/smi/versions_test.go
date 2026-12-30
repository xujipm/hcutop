package smi

import (
	"strings"
	"testing"
)

func TestToolVersionIsNotVBIOS(t *testing.T) {
	for text, want := range map[string]string{
		"Version 1.19.0 (Sep  2 2025 03:23:30 build-id)": "1.19.0",
		"notice\nhy-smi Version: 1.16.3-beta2":           "1.16.3-beta2",
		"HY-SMI v2.3.1":                                  "2.3.1",
		"\x1b[32mVersion 1.14.2\x1b[0m":                  "1.14.2",
		"ROCM-SMI-LIB Version: 5.7.1":                    "",
		"Driver Version: 6.3.28-V1.3.0b":                 "",
		"HCU[0] : VBIOS version: 1.2.3":                  "",
		"unrecognized argument: --version":               "",
	} {
		if got := parseToolVersion([]byte(text)); got != want {
			t.Errorf("%q version %q, want %q", text, got, want)
		}
	}
	c := fake(t, `echo 'Version 1.19.0 (build)' >&2`)
	c.Version(t.Context())
	if c.System.SMI != "1.19.0" || c.System.SMISource != "hy-smi --version" {
		t.Fatal(c.System)
	}
}

func TestVersionsInReport(t *testing.T) {
	text := `Driver Version: 6.3.29-V1.4.0
DTK Version: 25.04.2
Kernel Version: 5.10.0-105-generic
OS Release: Example Linux 9.1
HYHAL Version: 2.6.0
hy-smi Version: 1.20.0
HCU[1] : Card Series: K100_AI
HCU[1] : VBIOS version: 6.312.000000A.000001
HCU[1] : MEC2	Firmware Version:  9
HCU[1] : SMC   Firmware Version:  00.04.01.00
HCU[1] : RLC   Firmware Version:  0
DCU[3] : VBIOS version: N/A
DCU[3] : Firmware Version (MEC): 0x1a
DCU[3] : Driver Version: 6.2.0-V1.0
DCU[3] : Device ID: 0x0123`
	cards, s := Report([]byte(text))
	if s.Kernel != "5.10.0-105-generic" || s.OS != "Example Linux 9.1" {
		t.Fatal(s)
	}
	if s.Driver != "6.3.29-V1.4.0" || s.DTK != "25.04.2" || s.HYHAL != "2.6.0" || s.SMI != "1.20.0" {
		t.Fatal(s)
	}
	if len(cards) != 2 || cards[0].Name != "K100_AI" || cards[0].VBIOS != "6.312.000000A.000001" || cards[0].FirmwareText() != "SMC 00.04.01.00  MEC2 9  RLC 0" {
		t.Fatal(cards)
	}
	if cards[1].VBIOS != "" || cards[1].Driver != "6.2.0-V1.0" || cards[1].Firmware["MEC"] != "0x1a" {
		t.Fatal(cards[1])
	}
	raw := `{"system":{"Driver Version":"6.2.22","DTK Version":"25.04.3","HYHAL Version":"1.0","hy_smi_version":"1.19.0"},"card_0":{"VBIOS Version":"1.2.3","firmware":{"SMC":"01.02.03.04","MEC":19}},"card_3":{"VBIOS":"V1.0.0","SDMA Firmware Version":12}}`
	cards, s = Report([]byte(raw))
	if s.Driver != "6.2.22" || s.DTK != "25.04.3" || s.HYHAL != "1.0" || s.SMI != "1.19.0" || len(cards) != 2 || cards[0].VBIOS != "1.2.3" || cards[0].FirmwareText() != "SMC 01.02.03.04  MEC 19" || cards[1].Firmware["SDMA"] != "12" {
		t.Fatal(s, cards)
	}
}

func TestUnrelatedVersionsIgnored(t *testing.T) {
	raw := `HIP Version: 6.2
ROCm Runtime Version: 6.3
Version: 1.2.3
ROCM-SMI-LIB Version: 1.1.2
Driver Version: missing
HCU[0]: Firmware Version: 1.2
HCU[0]: VBIOS version: 6.1`
	cards, s := Report([]byte(raw))
	if s.Driver != "" || s.SMI != "" || s.DTK != "" || s.HYHAL != "" || len(cards) != 1 || cards[0].FirmwareText() != "1.2" {
		t.Fatal(s, cards)
	}
}

func TestInventoryOldFlags(t *testing.T) {
	c := fake(t, `case "$*" in
 *--showfwinfo*) echo 'unsupported' >&2;exit 2;;
 "--showbus --showproductname") echo 'DCU[4] : PCI Bus: 0000:af:00.0';;
 "--showdriverversion") echo 'Driver Version: 6.2.1';;
 *) exit 1;;
esac`)
	ds, err := c.Identify(t.Context(), true)
	c.Driver(t.Context())
	if err != nil || len(ds) != 1 || ds[0].ID != 4 || !strings.HasSuffix(ds[0].Bus, "af:00.0") || c.System.Driver != "6.2.1" {
		t.Fatal(ds, c.System, err)
	}
}
