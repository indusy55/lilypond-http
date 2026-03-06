// pkg/executil/runner.go
package executil

import (
	"bytes"
	"context"
	"os/exec"
	"syscall"
	"time"
)

type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Err      error
}

// RunCommand 统一封装“带超时”的外部命令执行。
// 这里专门给 lilypond 子进程使用，避免业务层重复写命令控制逻辑。
func RunCommand(timeout time.Duration, name string, args ...string) *Result {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	// Setpgid=true 会让子进程成为新的进程组组长。
	// 超时时用负 pid kill，可连同该组内孙进程一起结束，避免僵尸进程泄漏。
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return &Result{Err: err, ExitCode: -1}
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		// 先杀进程组，再兜底杀主进程。
		// 这是生产里常见的“强制回收”做法，防止超时命令长期占资源。
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Process.Kill()
		err = <-done
	}
	res := &Result{
		Stdout: stdout.String(),
		Stderr: stderr.String(),
	}
	if err != nil {
		if ctx.Err() != nil {
			res.Err = ctx.Err()
		} else {
			res.Err = err
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
		}
	} else {
		res.ExitCode = 0
	}
	return res
}
