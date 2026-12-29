// Command demoboot is the Linux demo release's boot check
// (docs/developer/demo-release.md, workflow step 3): it prepares a release
// directory with the same code as `elmos demo linux` (demo.PrepareLinux),
// runs QEMU with demo.LinuxArgs, reads the console until every marker has
// appeared in order, and stops QEMU.
//
// Usage: go run ./sdk/demoboot DIR [SECONDS]
// Exit status 0 if every marker appeared, in order, within SECONDS
// (default 300).
package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/NguyenTrongPhuc552003/elmos/core/domain/demo"
)

// DeviceMarker is the demand line of KDAL's test device: the node
// KDAL's scripts/ci/qemu-test-device.json names ("kdal-gpio@9030000", the
// node the release adds to virt-kdal.dtb), as KDAL's demand report prints
// it ("node": "%pOF", src/core/demand.c). guesync.sh prints the "KDAL
// resource demand" header whenever the report can be read, also when it
// lists no device, so the header alone did not show the device (E5-10,
// docs/developer/a5-elmos-go-20261229.md).
const DeviceMarker = `"node": "/kdal-gpio@9030000"`

// Markers are the console lines the check waits for, in boot order: each
// counts only after the one before it.
var Markers = []string{
	"Linux version 6.18.0 (haven@ci)",
	"Run /init as init process",
	"[GUEST] kdal loaded OK",
	"KDAL resource demand",
	DeviceMarker,
	"System ready.",
}

// scanner follows the console: next is the index of the first marker not
// yet seen in order.
type scanner struct{ next int }

// line takes one console line; it reports whether every marker is seen.
func (s *scanner) line(l string) bool {
	for s.next < len(Markers) && strings.Contains(l, Markers[s.next]) {
		s.next++
	}
	return s.next == len(Markers)
}

// missing returns the markers not yet seen in order.
func (s *scanner) missing() []string {
	return Markers[s.next:]
}

func run(dir string, limit time.Duration) error {
	if err := demo.PrepareLinux(dir); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "qemu-system-aarch64", demo.LinuxArgs(dir)...)
	cmd.Stdin = nil
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return err
	}
	var seen scanner
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		fmt.Println(line)
		if seen.line(line) {
			break
		}
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if m := seen.missing(); len(m) > 0 {
		return fmt.Errorf("after %.0f s, markers missing or out of order: %s", time.Since(start).Seconds(), strings.Join(m, " | "))
	}
	fmt.Printf("demoboot: every marker in %.1f s\n", time.Since(start).Seconds())
	return nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: demoboot DIR [SECONDS]")
		os.Exit(2)
	}
	limit := 300 * time.Second
	if len(os.Args) > 2 {
		s, err := strconv.Atoi(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, "demoboot: SECONDS is not a number")
			os.Exit(2)
		}
		limit = time.Duration(s) * time.Second
	}
	if err := run(os.Args[1], limit); err != nil {
		fmt.Fprintln(os.Stderr, "demoboot:", err)
		os.Exit(1)
	}
}
