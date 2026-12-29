#!/usr/bin/env bash
# SPDX-License-Identifier: GPL-2.0-only
# Builds kdal.ko from a KDAL tree against the SDK kernel, with KDAL's code
# (its kernel-prepare.sh and Kbuild) in a container that sees only a copy
# of the SDK and the KDAL tree: not the workspace, not the runner's
# $GITHUB_ENV, $GITHUB_PATH or $GITHUB_OUTPUT files, not the SDK files the
# demo ships (R4-7, docs/developer/r4-7-isolated-kdal-20261227.md), and
# not KDAL_DIR's .git: the container gets a copy of the tree without any
# .git, so it cannot leave a hook (core.fsmonitor and the like) for a later
# git command on the runner, such as actions/checkout's post-step (E5-1,
# docs/developer/a5-elmos-20261229.md). Only kdal.ko, a regular file, is
# copied back.
#
# Usage: scripts/ci/kdal-isolated-build.sh SDK_DIR KDAL_DIR WORK_DIR
# After it: KDAL_DIR/kdal.ko, WORK_DIR/kdal-build.log. SDK_DIR is not
# written, nor is anything in KDAL_DIR but kdal.ko. The container is
# ubuntu:24.04 by digest, the release and clang (18) the SDK kernel was
# built with.
set -euo pipefail
IMAGE=ubuntu:24.04@sha256:541f4bc68ba6724c7bbf055e3f8e9fd1be134f690a5521a22e7904249ed82f09
sdk=$(cd "${1:?SDK_DIR}" && pwd)
kdal=$(cd "${2:?KDAL_DIR}" && pwd)
mkdir -p "${3:?WORK_DIR}"
work=$(cd "$3" && pwd)
[ -f "$sdk/SHA256SUMS" ] || { echo "kdal-isolated-build: $sdk has no SHA256SUMS" >&2; exit 1; }
[ -f "$kdal/scripts/ci/kernel-prepare.sh" ] || { echo "kdal-isolated-build: $kdal is not a KDAL tree" >&2; exit 1; }
case "$work/" in "$kdal/"*) echo "kdal-isolated-build: WORK_DIR is inside KDAL_DIR" >&2; exit 1 ;; esac
rm -rf "$work/kbuild" "$work/kdal-src" && mkdir -p "$work/kbuild" "$work/kdal-src"
cp -a "$sdk/." "$work/kbuild/"
rm -f "$kdal/kdal.ko"
# the KDAL tree without any .git (the top one and a submodule's): what the
# container writes stays in this copy
tar -C "$kdal" --exclude=.git -cf - . | tar -C "$work/kdal-src" -xf -
rm -f "$work/kdal-src/kdal.ko"
uid=$(id -u) gid=$(id -g)
docker run --rm \
	-v "$work/kbuild:/k" -v "$work/kdal-src:/kdal" -w /kdal \
	-e DEBIAN_FRONTEND=noninteractive -e UID_GID="$uid:$gid" \
	"$IMAGE" bash -euo pipefail -c '
		apt-get update -qq >/dev/null
		apt-get install -y -qq --no-install-recommends ca-certificates curl xz-utils \
			clang lld llvm make bc flex bison libelf-dev libssl-dev >/dev/null
		status=0
		{ scripts/ci/kernel-prepare.sh /k | tail -2 > /k/kpaths &&
		  make -C "$(sed -n 1p /k/kpaths)" M=/kdal ARCH=arm64 LLVM=1 modules; } > /k/kdal-build.log 2>&1 || status=$?
		chown -R "$UID_GID" /kdal /k
		exit "$status"
	' || status=$?
if [ -f "$work/kbuild/kdal-build.log" ]; then
	cp "$work/kbuild/kdal-build.log" "$work/"
fi
if [ "${status:-0}" -ne 0 ]; then
	tail -30 "$work/kdal-build.log" >&2
	exit 1
fi
ko=$work/kdal-src/kdal.ko
if [ -L "$ko" ] || [ ! -f "$ko" ]; then
	echo "kdal-isolated-build: no kdal.ko, or kdal.ko is not a regular file" >&2
	exit 1
fi
cp "$ko" "$kdal/kdal.ko"
# the SDK the demo ships is untouched: nothing of it was mounted
(cd "$sdk" && sha256sum -c --quiet SHA256SUMS)
echo "kdal-isolated-build: $kdal/kdal.ko"
