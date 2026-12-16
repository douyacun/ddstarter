//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// 使用独立进程组同时回收 pnpm 与它启动的编译器。
func configureGroup(p *exec.Cmd) { p.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
func terminate(p *exec.Cmd, force bool) {
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	_ = syscall.Kill(-p.Process.Pid, sig)
}
