package main

import (
	"strings"
	"testing"
)

// a console as the demo prints it, the demand report holding the test device
const console = `[    0.000000] Linux version 6.18.0 (haven@ci) (clang version 18) #1 SMP PREEMPT
[    0.912345] Run /init as init process
  [GUEST] Processing module queues...
  [GUEST] kdal loaded OK
  [GUEST] KDAL resource demand (/sys/kernel/debug/kdal/demand):
{"format": "kdal-demand/2", "vocabulary": "FF-A partition manifest binding", "device-regions": [
  {"description": "kdal-gpio@9030000", "node": "/kdal-gpio@9030000", "base-address": "0x9030000", "pages-count": 1, "attributes": "0x3"}
]}
System ready.
`

func seenAll(text string) (bool, []string) {
	var s scanner
	done := false
	for _, l := range strings.Split(text, "\n") {
		done = s.line(l) || done
	}
	return done, s.missing()
}

func TestEveryMarkerInOrder(t *testing.T) {
	if done, m := seenAll(console); !done || len(m) != 0 {
		t.Fatalf("done %v, missing %q", done, m)
	}
}

// E5-10: guesync.sh prints the header whenever the report can be read; a
// report without the test device must not pass
func TestHeaderWithoutTheDeviceFails(t *testing.T) {
	noDevice := strings.Replace(console,
		`  {"description": "kdal-gpio@9030000", "node": "/kdal-gpio@9030000", "base-address": "0x9030000", "pages-count": 1, "attributes": "0x3"}`+"\n", "", 1)
	done, m := seenAll(noDevice)
	if done || len(m) == 0 || m[0] != DeviceMarker {
		t.Fatalf("a report without the device: done %v, missing %q; want %q missing", done, m, DeviceMarker)
	}
}

// a marker counts only after the one before it: the device line before
// the header (or the header before the module loaded) is out of order
func TestMarkersOutOfOrderFail(t *testing.T) {
	lines := strings.Split(console, "\n")
	// swap the header and the module's line
	var swapped []string
	for _, l := range lines {
		switch {
		case strings.Contains(l, "kdal loaded OK"):
			swapped = append(swapped, "  [GUEST] KDAL resource demand (/sys/kernel/debug/kdal/demand):")
		case strings.Contains(l, "KDAL resource demand"):
			swapped = append(swapped, "  [GUEST] kdal loaded OK")
		default:
			swapped = append(swapped, l)
		}
	}
	if done, m := seenAll(strings.Join(swapped, "\n")); done || len(m) == 0 {
		t.Fatalf("header before the module: done %v, missing %q; want a failure", done, m)
	}
}
