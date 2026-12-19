// Package emulator provides QEMU emulation orchestration for elmos.
package emulator

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	elconfig "github.com/NguyenTrongPhuc552003/elmos/core/config"
	elcontext "github.com/NguyenTrongPhuc552003/elmos/core/context"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
	"github.com/NguyenTrongPhuc552003/elmos/core/infra/filesystem"
)

// QEMURunner orchestrates QEMU execution.
type QEMURunner struct {
	exec executor.Executor
	fs   filesystem.FileSystem
	cfg  *elconfig.Config
	ctx  *elcontext.Context
}

// NewQEMURunner creates a new QEMURunner with the given dependencies.
func NewQEMURunner(exec executor.Executor, fs filesystem.FileSystem, cfg *elconfig.Config, ctx *elcontext.Context) *QEMURunner {
	return &QEMURunner{
		exec: exec,
		fs:   fs,
		cfg:  cfg,
		ctx:  ctx,
	}
}

// Run starts QEMU with the built kernel.
func (q *QEMURunner) Run(ctx context.Context, opts RunOptions) error {
	archCfg := q.cfg.GetArchConfig()
	if archCfg == nil {
		return fmt.Errorf("unsupported architecture for QEMU: %s", q.cfg.Build.Arch)
	}

	// Check QEMU binary
	if _, err := q.exec.LookPath(archCfg.QEMUBinary); err != nil {
		return fmt.Errorf("QEMU not found: %s (%s)", archCfg.QEMUBinary, qemuInstallHint(runtime.GOOS))
	}

	// Check kernel image
	kernelImage := q.ctx.GetKernelImage()
	if !q.fs.Exists(kernelImage) {
		return fmt.Errorf("kernel image not found: %s (run 'elmos kernel build')", kernelImage)
	}

	// Check disk image
	if !q.fs.Exists(q.cfg.Paths.DiskImage) {
		return fmt.Errorf("disk image not found: %s (run 'elmos rootfs create')", q.cfg.Paths.DiskImage)
	}

	// Prepare modules sync script
	if err := q.prepareModulesSync(); err != nil {
		// Non-fatal, just warn
		fmt.Printf("Warning: Failed to prepare module sync: %v\n", err)
	}

	// Build QEMU command arguments
	args := q.buildArgs(archCfg, kernelImage, opts)

	// Execute QEMU
	return q.executeQEMU(ctx, archCfg.QEMUBinary, args)
}

// Debug starts QEMU in debug mode and waits for GDB connection.
func (q *QEMURunner) Debug(ctx context.Context, graphical bool) error {
	return q.Run(ctx, RunOptions{
		Debug:     true,
		Graphical: graphical,
	})
}

// ConnectGDB launches cross-GDB and connects to a running QEMU instance.
func (q *QEMURunner) ConnectGDB() error {
	archCfg := q.cfg.GetArchConfig()
	if archCfg == nil {
		return fmt.Errorf("unsupported architecture for GDB: %s", q.cfg.Build.Arch)
	}

	if archCfg.GDBBinary == "" {
		return fmt.Errorf("GDB not configured for architecture: %s", q.cfg.Build.Arch)
	}

	gdbPath, err := q.findGDB(archCfg.GDBBinary)
	if err != nil {
		return err
	}

	vmlinux := q.ctx.GetVmlinux()
	if !q.fs.Exists(vmlinux) {
		return fmt.Errorf("vmlinux not found: %s", vmlinux)
	}

	// Build GDB args
	args := []string{
		gdbPath,
		vmlinux,
		"-ex", fmt.Sprintf("target remote localhost:%d", q.cfg.QEMU.GDBPort),
		"-ex", "layout src",
		"-ex", "break start_kernel",
	}

	// Use syscall.Exec to replace current process with GDB
	env := os.Environ()
	return q.exec.Exec(gdbPath, args, env)
}

// findGDB returns the cross debugger: from PATH, or else from elmos's own
// toolchains (<toolchains>/x-tools/<target>/bin), where elmos doctor also
// finds it (CheckCrossGDB).
func (q *QEMURunner) findGDB(binary string) (string, error) {
	if p, err := q.exec.LookPath(binary); err == nil {
		return p, nil
	}
	if strings.HasSuffix(binary, "-gdb") && q.cfg.Paths.ToolchainsDir != "" {
		target := strings.TrimSuffix(binary, "-gdb")
		p := filepath.Join(q.cfg.Paths.ToolchainsDir, "x-tools", target, "bin", binary)
		if q.fs.Exists(p) {
			return p, nil
		}
	}
	return "", fmt.Errorf("cross-GDB not found: %s (not on PATH, not in elmos toolchains)", binary)
}

// buildArgs constructs the QEMU command line arguments.
func (q *QEMURunner) buildArgs(archCfg *elconfig.ArchConfig, kernelImage string, opts RunOptions) []string {
	args := []string{
		"-m", q.cfg.QEMU.Memory,
		"-smp", fmt.Sprintf("%d", q.cfg.QEMU.SMP),
		"-kernel", kernelImage,
		"-machine", archCfg.QEMUMachine,
	}

	if archCfg.QEMUCPU != "" {
		args = append(args, "-cpu", archCfg.QEMUCPU)
	}

	if archCfg.QEMUBios != "" {
		args = append(args, "-bios", "default")
	}

	// Disk and networking
	args = append(args,
		"-drive", fmt.Sprintf("file=%s,format=raw,if=virtio", OptionValue(q.cfg.Paths.DiskImage)),
		"-device", "virtio-net-device,netdev=net0",
		"-netdev", fmt.Sprintf("user,id=net0,hostfwd=tcp:127.0.0.1:%d-:22", q.cfg.QEMU.SSHPort),
	)

	// 9p share for modules
	args = append(args,
		"-fsdev", fmt.Sprintf("local,id=moddev,path=%s,security_model=none", OptionValue(q.cfg.Paths.ModulesDir)),
		"-device", "virtio-9p-pci,fsdev=moddev,mount_tag=modules_mount",
	)

	// Boot parameters
	appendStr := "root=/dev/vda rw init=/init earlycon"

	// Display mode
	if opts.Graphical {
		args = append(args, displayArgs(runtime.GOOS)...)
		args = append(args,
			"-device", "virtio-gpu-pci",
			"-device", "virtio-keyboard-pci",
			"-device", "virtio-mouse-pci",
		)
		appendStr += " console=tty0"
	} else {
		args = append(args,
			"-nographic",
			"-serial", "mon:stdio",
		)
		appendStr += fmt.Sprintf(" console=%s", archCfg.Console)
	}

	// KASLR moves the kernel, so 'break start_kernel' at its link address
	// would never hit (S5)
	if opts.Debug {
		appendStr += " nokaslr"
	}
	args = append(args, "-append", appendStr)

	// Debug: the stub listens where ConnectGDB connects (QEMU.GDBPort);
	// -s would always use 1234. On 127.0.0.1 only: an empty host part
	// listens on every interface (stabilization-20261217, S1).
	if opts.Debug {
		args = append(args, "-gdb", fmt.Sprintf("tcp:127.0.0.1:%d", q.cfg.QEMU.GDBPort), "-S")
	}

	return args
}

// executeQEMU runs the QEMU binary with signal handling.
func (q *QEMURunner) executeQEMU(ctx context.Context, binary string, args []string) error {
	// For now, we need to use the shell executor's direct run
	// since we need interactive stdin/stdout
	shellExec, ok := q.exec.(*executor.ShellExecutor)
	if !ok {
		return fmt.Errorf("executor does not support interactive mode")
	}

	// Set up signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigChan)

	// Create the command manually for interactive execution
	cmd := &struct {
		binary string
		args   []string
	}{binary, args}

	// Execute in separate goroutine; cancelling its context stops QEMU
	qctx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() {
		done <- shellExec.Run(qctx, cmd.binary, cmd.args...)
	}()

	// Wait for either completion or signal. On a signal QEMU is stopped
	// and waited for, and the run fails: it was interrupted (S6).
	select {
	case err := <-done:
		return err
	case sig := <-sigChan:
		fmt.Println("\nReceived interrupt, stopping QEMU...")
		stop()
		if err := <-done; err != nil {
			return fmt.Errorf("QEMU stopped by %v: %w", sig, err)
		}
		return fmt.Errorf("QEMU stopped by %v", sig)
	case <-ctx.Done():
		stop()
		if err := <-done; err != nil {
			return fmt.Errorf("%w (QEMU: %v)", ctx.Err(), err)
		}
		return ctx.Err()
	}
}

// prepareModulesSync creates the guest sync script in the modules directory.
func (q *QEMURunner) prepareModulesSync() error {
	syncPath := filepath.Join(q.cfg.Paths.ModulesDir, "guesync.sh")

	content := `#!/bin/sh
# Auto-generated by elmos
echo '  [GUEST] Processing module queues...'

# Load all built modules found in the shared directory
if [ -d "/mnt/modules" ]; then
    for ko in $(find /mnt/modules -name "*.ko" -type f 2>/dev/null); do
        modname=$(basename "$ko" .ko)
        echo "  [GUEST] Loading: $modname"
        insmod "$ko"
        if [ $? -eq 0 ]; then
            echo "  [GUEST]   -> $modname loaded OK"
        else
            echo "  [GUEST]   -> $modname FAILED (already loaded or error)"
        fi
    done
else
    echo "  [GUEST] Warning: /mnt/modules not found"
fi
`

	return q.fs.WriteFile(syncPath, []byte(content), 0755)
}

// CheckDebugConfig verifies that the kernel has debugging enabled.
func (q *QEMURunner) CheckDebugConfig() error {
	if !q.ctx.HasConfig() {
		return fmt.Errorf("kernel config not found")
	}

	configFile := filepath.Join(q.cfg.Paths.KernelDir, ".config")
	content, err := q.fs.ReadFile(configFile)
	if err != nil {
		return err
	}

	configStr := string(content)
	hasDebugKernel := strings.Contains(configStr, "CONFIG_DEBUG_KERNEL=y")
	hasDWARF := strings.Contains(configStr, "CONFIG_DEBUG_INFO_DWARF_TOOLCHAIN_DEFAULT=y") ||
		strings.Contains(configStr, "CONFIG_DEBUG_INFO_DWARF5=y")

	if !hasDebugKernel || !hasDWARF {
		return fmt.Errorf("kernel debugging not enabled in .config (need CONFIG_DEBUG_KERNEL and DWARF info)")
	}

	return nil
}

// displayArgs is the graphical display for a host: cocoa exists only in
// macOS builds of QEMU, so other hosts leave the choice to QEMU.
func displayArgs(goos string) []string {
	if goos == "darwin" {
		return []string{"-display", "cocoa"}
	}
	return nil
}

// qemuInstallHint says how to get QEMU on a host.
func qemuInstallHint(goos string) string {
	switch goos {
	case "darwin":
		return "run 'brew install qemu'"
	case "windows":
		return "install QEMU from qemu.org and put it on PATH"
	default:
		return "install QEMU's system emulators with your package manager"
	}
}
