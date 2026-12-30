#!/bin/sh
# A synthetic CLI for Linux smoke tests. Unknown argument lists fail closed.
set -eu
case "$*" in
    "--version")
        printf '%s\n' 'Version 1.19.0 (synthetic build)'
        ;;
    "--showbus --showproductname --showdriverversion --showvbios --showfwinfo")
        printf '%s\n' 'Driver Version: 6.3.31-V1.5.3' \
          'HCU[2] : PCI Bus: 0000:42:00.0' \
          'HCU[2] : VBIOS version: 6.100.002000A.000002' \
          'HCU[2] : SMC Firmware Version: 00.01.02.00' \
          'HCU[0] : PCI Bus: 0000:21:00.0' \
          'HCU[0] : VBIOS version: 6.100.002000A.000001' \
          'HCU[0] : SMC Firmware Version: 00.01.01.00' \
          'HCU[0] : MEC2 Firmware Version: 19'
        ;;
    "--showuse --showmeminfo vram --showtemp --showpower --showmaxpower --showclocks --showbus --showproductname --json")
        printf '%s\n' 'Warning: synthetic report' \
          '{"card0":{"Card Series":"K100_AI","PCI Bus":"0000:21:00.0","HCU use (%)":"74.5","vram Total Memory (MiB)":"65520","vram Total Used Memory (MiB)":"8192","Temperature (Sensor edge) (C)":"64.0","Average Graphics Package Power (W)":"175.0"},"card2":{"Card Series":"Z100L","PCI Bus":"0000:42:00.0","DCU use (%)":"0","vram Total Memory (MiB)":"32752","vram Total Used Memory (MiB)":"2"}}'
        ;;
    "--showpids")
        # Point at the test's parent rather than an arbitrary host process.
        printf 'PIDs for KFD processes:\nPID: %s\n  PASID: 91\n  HCU Index: [0, 2]\n  VRAM USED(MiB): 2048\n' "$PPID"
        ;;
    *) exit 88 ;;
esac
