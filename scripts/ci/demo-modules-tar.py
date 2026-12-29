#!/usr/bin/env python3
"""Write the demo's modules.tar.gz, the same bytes for the same files.

Usage: demo-modules-tar.py SRC_DIR OUT

SRC_DIR holds guesync.sh and kdal/kdal.ko. The tar members have owner
root (0:0, no names), time 0 and fixed modes; the gzip header has time 0
and no file name. tarfile's "w:gz" mode writes the current time and the
archive's name into the gzip header, so two builds of the same files gave
two archives (E5-9, docs/developer/a5-elmos-20261229.md).
"""
import gzip
import os
import sys
import tarfile

MEMBERS = (("guesync.sh", 0o755), ("kdal", 0o755), ("kdal/kdal.ko", 0o644))


def write(src, out):
    with open(out, "wb") as raw, \
            gzip.GzipFile(filename="", mode="wb", fileobj=raw, mtime=0) as gz, \
            tarfile.open(fileobj=gz, mode="w", format=tarfile.USTAR_FORMAT) as tf:
        for name, mode in MEMBERS:
            path = os.path.join(src, name)
            info = tf.gettarinfo(path, arcname=name)
            info.uid = info.gid = 0
            info.uname = info.gname = ""
            info.mtime = 0
            info.mode = mode
            if info.isdir():
                tf.addfile(info)
            elif info.isfile():
                with open(path, "rb") as f:
                    tf.addfile(info, f)
            else:
                raise SystemExit(f"FAIL: {path} is not a regular file or a directory")


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit("usage: demo-modules-tar.py SRC_DIR OUT")
    write(sys.argv[1], sys.argv[2])
