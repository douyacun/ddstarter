package main

import (
	"os/exec"
	"strconv"
)

func configureGroup(p *exec.Cmd) {}

// Windows 通过系统命令结束本次进程树。
func terminate(p *exec.Cmd, force bool) {
	args := []string{"/pid", strconv.Itoa(p.Process.Pid), "/t"}
	if force {
		args = append(args, "/f")
	}
	_ = exec.Command("taskkill", args...).Run()
}
