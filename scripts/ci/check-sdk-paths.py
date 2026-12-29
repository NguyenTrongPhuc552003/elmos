#!/usr/bin/env python3
"""Every input of the SDK's root file system is in sdk.yml's paths filters.

Usage: check-sdk-paths.py [REPO_ROOT]

sdk.yml runs on a push to main and on a pull request only when a changed
file matches its `paths` lists. The root file system is built by
./sdk/rootfs, so a change in any package it imports (in this module), in
go.mod or go.sum, or in the init templates the rootfs engine embeds,
changes the SDK and must start the workflow. The lists missed some of
them (E5-5, docs/developer/a5-elmos-20261229.md). The imports are read
from the Go files (not _test.go) without the Go toolchain; the check
fails on any input that no pattern of either list matches.
"""
import fnmatch
import os
import re
import sys

MODULE = "github.com/NguyenTrongPhuc552003/elmos/"
MAIN = "sdk/rootfs"
# data the rootfs engine reads through package assets (GetInitScript,
# GetGuestSync): the init templates, not the other embedded templates
DATA = ("assets/templates/init",)
WORKFLOW = ".github/workflows/sdk.yml"
IMPORT = re.compile(r'"(' + re.escape(MODULE) + r'[^"]+)"')


def packages(root):
    """The in-module packages MAIN imports, MAIN included, as directories."""
    seen, todo = set(), [MAIN]
    while todo:
        d = todo.pop()
        if d in seen:
            continue
        seen.add(d)
        for f in sorted(os.listdir(os.path.join(root, d))):
            if f.endswith(".go") and not f.endswith("_test.go"):
                with open(os.path.join(root, d, f)) as src:
                    todo += [m[len(MODULE):] for m in IMPORT.findall(src.read())]
    return seen


def inputs(root):
    """The files whose change changes the root file system."""
    files = ["go.mod", "go.sum"]
    for d in sorted(packages(root)):
        files += [f"{d}/{f}" for f in sorted(os.listdir(os.path.join(root, d)))
                  if f.endswith(".go") and not f.endswith("_test.go")]
    for d in DATA:
        for top, _, names in os.walk(os.path.join(root, d)):
            files += [os.path.relpath(os.path.join(top, n), root) for n in sorted(names)]
    return files


def filters(text):
    """The push and pull_request paths lists of the workflow, by event."""
    lists, event, on_paths = {}, None, False
    for line in text.splitlines():
        m = re.match(r"^  (push|pull_request):", line)
        if m:
            event, on_paths = m.group(1), False
            continue
        if re.match(r"^\S", line):
            event = None
        if event and re.match(r"^    paths:\s*$", line):
            on_paths = True
            lists[event] = []
            continue
        if event and on_paths:
            m = re.match(r'^      - "?([^"]+?)"?\s*$', line)
            if m:
                lists[event].append(m.group(1))
            else:
                on_paths = False
    return lists


def matches(pattern, path):
    """GitHub's paths filter for the patterns this workflow uses."""
    if pattern.endswith("/**"):
        return path.startswith(pattern[:-2])
    return fnmatch.fnmatchcase(path, pattern) and "/" not in path[len(pattern.split("*")[0]):]


def missing(root, text=None):
    """The inputs no pattern covers, as "event: path"; text is the
    workflow (default: the file in root)."""
    if text is None:
        with open(os.path.join(root, WORKFLOW)) as f:
            text = f.read()
    lists = filters(text)
    bad = []
    for event in ("push", "pull_request"):
        pats = lists.get(event)
        if not pats:
            bad.append(f"{event}: no paths list")
            continue
        bad += [f"{event}: {p}" for p in inputs(root) if not any(matches(x, p) for x in pats)]
    return bad


if __name__ == "__main__":
    root = sys.argv[1] if len(sys.argv) > 1 else "."
    bad = missing(root)
    for b in bad:
        print(f"FAIL: {WORKFLOW} paths do not cover {b}")
    if not bad:
        print(f"{WORKFLOW}: the paths filters cover every input of {MAIN} "
              f"({len(inputs(root))} files)")
    sys.exit(1 if bad else 0)
