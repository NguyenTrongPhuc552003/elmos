#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# The getting-started path for one architecture, without prompts
# (docs/developer/getting-started-ci.md): init, arch, kernel clone, config
# and build, rootfs create, qemu run until "System ready.", the kernel's
# release (the SDK's), and qemu debug answering on its GDB port. Prints one "ROW name ok|FAIL" line per step
# and stops at the first failure.
#
# Usage: scripts/ci/getting-started.sh ARCH [ELMOS]
set -uo pipefail

arch=${1:?arch}
elmos=${2:-build/elmos}
logs=${LOGS:-build/getting-started}
mkdir -p "$logs"

row() { # row NAME COMMAND...: run with the log in $logs/NAME.log
	local name=$1 st
	shift
	echo "== $name: $*"
	"$@" >"$logs/$name.log" 2>&1
	st=$?
	if [ "$st" = 0 ]; then
		echo "ROW $name ok"
		return 0
	fi
	echo "ROW $name FAIL (exit $st)"
	tail -40 "$logs/$name.log"
	return 1
}

wait_for() { # wait_for FILE TEXT SECONDS
	local i
	for ((i = 0; i < $3; i++)); do
		grep -q "$2" "$1" 2>/dev/null && return 0
		sleep 1
	done
	return 1
}

stop_qemu() {
	pkill -f "qemu-system-" 2>/dev/null || true
	sleep 2
}

boot() {
	"$elmos" qemu run </dev/null >"$logs/console-run.log" 2>&1 &
	local pid=$! ok=0
	wait_for "$logs/console-run.log" "System ready." 600 && ok=1
	stop_qemu
	kill "$pid" 2>/dev/null
	wait "$pid" 2>/dev/null
	tail -5 "$logs/console-run.log"
	[ "$ok" = 1 ]
}

gdb_stub() {
	"$elmos" qemu debug </dev/null >"$logs/console-debug.log" 2>&1 &
	local pid=$! ok=0
	python3 - <<'PY' && ok=1
import socket, sys, time
for _ in range(60):
    try:
        s = socket.create_connection(("127.0.0.1", 1234), timeout=5)
        break
    except OSError:
        time.sleep(1)
else:
    sys.exit("no GDB stub on port 1234")
s.sendall(b"$qSupported#37")
data, end = b"", time.time() + 10
while time.time() < end and b"PacketSize" not in data:
    data += s.recv(4096)
print(data[:120])
sys.exit(0 if b"PacketSize" in data else "no qSupported answer")
PY
	stop_qemu
	kill "$pid" 2>/dev/null
	wait "$pid" 2>/dev/null
	[ "$ok" = 1 ]
}

# the release of the kernel G3 built: the SDK's, so modules built against
# the SDK load in it (EL-10, docs/developer/kernel-release-20261219.md)
release() {
	local want got
	want="$(. sdk/versions.env && echo "$LINUX_VERSION").0"
	got=$(grep -o "Linux version [^ ]*" "$logs/console-run.log" | head -1)
	echo "want: Linux version $want; got: $got"
	[ "$got" = "Linux version $want" ]
}

# a module built after `elmos module header` carries the SDK kernel's
# release (R2-E1, docs/developer/module-release-20261220.md)
module_release() {
	local want got ko
	want="$(. sdk/versions.env && echo "$LINUX_VERSION").0"
	"$elmos" module new g7release && "$elmos" module header &&
		"$elmos" module build g7release || return 1
	ko=$(find . -name g7release.ko -not -path "./$logs/*" | head -1)
	[ -n "$ko" ] || { echo "no g7release.ko"; return 1; }
	got=$(strings "$ko" | sed -n 's/^vermagic=\([^ ]*\).*/\1/p' | head -1)
	echo "want: vermagic $want; got: vermagic $got ($ko)"
	[ "$got" = "$want" ]
}

row G1-init "$elmos" init ci &&
	row G1-arch "$elmos" arch "$arch" &&
	row G2-clone "$elmos" kernel clone &&
	row G3-config "$elmos" kernel config defconfig &&
	row G3-build "$elmos" kernel build &&
	row G4-rootfs "$elmos" rootfs create &&
	row G5-run boot &&
	row G5-release release &&
	row G6-debug gdb_stub &&
	row G7-module module_release
