#!/usr/bin/env python3
"""Collect the license files of the Go packages linked into hcutop."""
from pathlib import Path
from subprocess import check_output


def go(*args):
    return check_output(["go", *args], text=True).strip()


def main():
    query = "{{if and .Module (not .Module.Main)}}{{.Module.Path}} {{.Module.Version}} {{.Module.Dir}}{{end}}"
    lines = go("list", "-deps", "-f", query, "./cmd/hcutop").splitlines()
    packages = {"Go standard library and runtime": Path(go("env", "GOROOT"))}
    for line in sorted(set(lines)):
        name, version, folder = line.split(" ", 2)
        packages[f"{name} {version}"] = Path(folder)
    sections = ["hcutop | Third-party notices\n\nThe following terms concern the named dependencies."]
    for name, directory in packages.items():
        texts = []
        for filename in ["LICENSE", "LICENSE.txt", "PATENTS", "NOTICE"]:
            source = directory / filename
            if source.is_file():
                texts.append("\n".join(s.rstrip() for s in source.read_text().strip().splitlines()))
        if not texts:
            raise RuntimeError(f"License not found for {name}")
        sections.append(name + "\n" + "-" * len(name) + "\n\n" + "\n\n".join(texts))
    Path("internal/cli/notices.txt").write_text("\n\n".join(sections) + "\n")


if __name__ == "__main__":
    main()
