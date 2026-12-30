#!/bin/sh
# A synthetic CLI for Linux smoke tests. Unknown argument lists fail closed.
set -eu
case "$*" in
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
