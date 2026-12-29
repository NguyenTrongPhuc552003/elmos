#!/usr/bin/env python3
"""Add KDAL's QEMU test device to a device tree blob.

Usage: kdal-dt-node.py TEST_DEVICE_JSON DTB

TEST_DEVICE_JSON is KDAL's scripts/ci/qemu-test-device.json (schema
kdal-qemu-test-device/1, KDAL docs/qemu-test-device-20261219.md). The node
is added at the root of DTB with fdtput, called with an argument list and
never through a shell, after every field is checked: the file comes from
KDAL's tree, and a node name such as `x$(cmd)@0` must not run anything on
the runner (E5-2, docs/developer/a5-elmos-20261229.md). Prints the node as
dtc shows it. Exits 1 with a FAIL line when the file is refused.
"""
import json
import re
import subprocess
import sys

NODE = re.compile(r"[a-z0-9,._+-]+@[0-9a-f]+")
COMPATIBLE = re.compile(r"[a-z0-9,._+-]+")
HEX = re.compile(r"0x[0-9a-fA-F]{1,16}")


def fields(t):
    """The checked node, compatible, reg and interrupts cells, or ValueError."""
    if t.get("schema") != "kdal-qemu-test-device/1":
        raise ValueError(f"schema is {t.get('schema')!r}, not kdal-qemu-test-device/1")
    node, compat = t.get("node"), t.get("compatible")
    if not isinstance(node, str) or not NODE.fullmatch(node):
        raise ValueError(f"node {node!r} is not name@unit-address")
    if not isinstance(compat, str) or not COMPATIBLE.fullmatch(compat):
        raise ValueError(f"compatible {compat!r} is not a compatible string")
    cells = {}
    for k in ("base", "size"):
        v = t.get(k)
        if not isinstance(v, str) or not HEX.fullmatch(v):
            raise ValueError(f"{k} {v!r} is not a 0x hexadecimal number")
        cells[k] = int(v, 16)
    for k in ("spi", "flags"):
        v = t.get(k)
        if type(v) is not int or not 0 <= v < 1 << 32:
            raise ValueError(f"{k} {v!r} is not a 32-bit unsigned integer")
        cells[k] = v
    if node.split("@", 1)[1] != f"{cells['base']:x}":
        raise ValueError(f"node {node!r} does not name the base {t['base']}")
    reg = ["0", f"{cells['base']:x}", "0", f"{cells['size']:x}"]
    irq = ["0", f"{cells['spi']:x}", f"{cells['flags']:x}"]
    return node, compat, reg, irq


def show(dtb, node):
    """The node's lines in dtc's source form."""
    dts = subprocess.run(["dtc", "-q", "-I", "dtb", "-O", "dts", dtb],
                         check=True, capture_output=True, text=True).stdout.splitlines()
    out, on = [], False
    for line in dts:
        if line.strip() == node + " {":
            on = True
        if on:
            out.append(line)
            if line.strip() == "};":
                break
    return "\n".join(out)


def main(argv):
    if len(argv) != 3:
        print(__doc__.strip().splitlines()[2], file=sys.stderr)
        return 2
    try:
        with open(argv[1]) as f:
            node, compat, reg, irq = fields(json.load(f))
    except (OSError, ValueError, AttributeError) as e:
        print(f"FAIL: {argv[1]}: {e}", file=sys.stderr)
        return 1
    dtb, path = argv[2], "/" + node
    for cmd in (["fdtput", "-c", dtb, path],
                ["fdtput", "-t", "s", dtb, path, "compatible", compat],
                ["fdtput", "-t", "x", dtb, path, "reg", *reg],
                ["fdtput", "-t", "x", dtb, path, "interrupts", *irq]):
        subprocess.run(cmd, check=True)
    print(show(dtb, node))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
