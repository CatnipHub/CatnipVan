//go:build !windows

package hostbridge

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type unixProcess struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	mu     sync.Mutex
	closed bool
}

func (p *unixProcess) Stdin() io.Writer  { return p.stdin }
func (p *unixProcess) Stdout() io.Reader { return p.stdout }

func (p *unixProcess) Wait() error { return p.cmd.Wait() }

func (p *unixProcess) Kill() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	if p.stdin != nil {
		_, _ = io.WriteString(p.stdin, `{"type":"exit"}`+"\n")
		_ = p.stdin.Close()
	}
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
	return nil
}

// Linux can run the loadlibrary-backed catnipvan-host for native Win32 (MC) DLLs.
// macOS is not supported (no -m32 PE path in-tree).
func hostAvailable() bool {
	return runtime.GOOS == "linux"
}

func startHostProcess(ctx context.Context, binary string, args []string, workDir string) (hostProcess, error) {
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("catnipvan-host PE loader is Linux/Windows only (got %s)", runtime.GOOS)
	}
	bin := resolveHostBinary(binary)
	if bin == "" {
		return nil, fmt.Errorf("catnipvan-host binary not found (build with: make -C native/host -f Makefile.linux)")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = workDir
	cmd.Env = os.Environ()
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		_ = in.Close()
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = in.Close()
		return nil, err
	}
	return &unixProcess{cmd: cmd, stdin: in, stdout: bufio.NewReader(out)}, nil
}

func resolveHostBinary(configured string) string {
	candidates := []string{configured}
	if configured == "catnipvan-host.exe" || configured == "" {
		candidates = append(candidates, "catnipvan-host", "native/host/out/catnipvan-host", "bin/catnipvan-host")
	}
	if strings.HasSuffix(configured, ".exe") {
		candidates = append(candidates, strings.TrimSuffix(configured, ".exe"))
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if filepath.IsAbs(c) {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}
