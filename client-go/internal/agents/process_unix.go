//go:build !windows

package agents

import (
	"errors"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// A fresh process group covers the CLI launcher and its ordinary subprocesses.
type unixProcess struct {
	cmd      *exec.Cmd
	once     sync.Once
	closeErr error
}

func startProcess(cmd *exec.Cmd) (process, error) {
	cmd.WaitDelay = time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &unixProcess{cmd: cmd}, nil
}
func (p *unixProcess) Close() error {
	p.once.Do(func() {
		p.closeErr = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(p.closeErr, syscall.ESRCH) {
			p.closeErr = nil
		}
	})
	return p.closeErr
}
func (p *unixProcess) Wait() (int, error) {
	err := p.cmd.Wait()
	_ = p.Close()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}
