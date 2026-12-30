package smi

import (
	"regexp"
	"strings"

	"github.com/xujipm/hcutop/internal/model"
)

// Only --version may return an unqualified "Version ...". In a whole
// report it could instead be a library or firmware version.
var versionLine = regexp.MustCompile(`(?i)^(?:(?:hy[-_ ]?smi)[\t :,-]+(?:version[\t :=]+)?|version[\t :=]+)v?([0-9]+(?:\.[0-9]+)+[a-z0-9.+_~-]*)(?:[\t ]+.*)?$`)
var versionWord = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9.+_~-]*$`)

func parseToolVersion(raw []byte) string {
	for line := range strings.SplitSeq(string(ansi.ReplaceAll(raw, nil)), "\n") {
		if match := versionLine.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
			return model.Clean(match[1], 96)
		}
	}
	return ""
}

func versionValue(s string) string {
	words := strings.Fields(s)
	if len(words) == 0 || !versionWord.MatchString(words[0]) || !strings.ContainsAny(words[0], "0123456789") {
		return ""
	}
	return model.Clean(words[0], 128)
}

func setSystem(sys *model.SystemInfo, k, val string) {
	switch key(k) {
	case "kernelversion", "kernelrelease", "linuxkernel", "linuxkernelversion":
		if validText(val) {
			sys.Kernel = model.Clean(val, 128)
		}
	case "osrelease", "prettyname", "osversion", "operatingsystem":
		if validText(val) {
			sys.OS = model.Clean(val, 128)
		}
	case "driverversion", "hcudriverversion", "dcudriverversion", "hygondriverversion":
		if s := versionValue(val); s != "" {
			sys.Driver, sys.DriverSource = s, "hy-smi"
		}
	case "dtkversion", "dtk":
		if s := versionValue(val); s != "" {
			sys.DTK, sys.DTKSource = s, "hy-smi"
		}
	case "hysmiversion", "hysmi":
		if s := versionValue(val); s != "" {
			sys.SMI, sys.SMISource = s, "hy-smi"
		}
	case "hyhalversion", "hyhal":
		if s := versionValue(val); s != "" {
			sys.HYHAL, sys.HYHALSource = s, "hy-smi"
		}
	}
}

func firmwareComponent(k string) string {
	for _, label := range []string{"firmwareversion", "fwversion"} {
		if k == label || k == "firmware" {
			return "FW"
		}
		if name, ok := strings.CutSuffix(k, label); ok {
			return name
		}
		if name, ok := strings.CutPrefix(k, label); ok {
			return name
		}
	}
	return ""
}
