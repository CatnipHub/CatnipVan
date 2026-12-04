//go:build windows

package hostbridge

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

type winProcess struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	mu     sync.Mutex
	closed bool
}

func (p *winProcess) Stdin() io.Writer  { return p.stdin }
func (p *winProcess) Stdout() io.Reader { return p.stdout }

func (p *winProcess) Wait() error {
	return p.cmd.Wait()
}

func (p *winProcess) Kill() error {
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

func hostAvailable() bool { return true }

func startHostProcess(ctx context.Context, binary string, args []string, workDir string) (hostProcess, error) {
	bin := resolveHostBinary(binary)
	if bin == "" {
		return nil, fmt.Errorf("catnipvan-host binary not found (build with native/host/build.ps1)")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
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
	return &winProcess{cmd: cmd, stdin: in, stdout: bufio.NewReader(out)}, nil
}

func resolveHostBinary(configured string) string {
	candidates := []string{configured, configured + ".exe", "catnipvan-host.exe", "catnipvan-host",
		`native\host\out\catnipvan-host.exe`, `native\host\build\Release\catnipvan-host.exe`}
	for _, c := range candidates {
		if c == "" {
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
