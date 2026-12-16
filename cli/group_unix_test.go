//go:build unix

package main

import (
	"context"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestDevGroup 回收开发脚本启动的孙进程，避免残留服务占用端口。
func TestDevGroup(t *testing.T) {
	testRoot(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- supervise(ctx, []task{{"test", ".", []string{"sh", "-c", "sleep 30 & echo $! > pid; wait"}}})
	}()
	var pid int
	for ctx.Err() == nil && pid <= 0 {
		time.Sleep(20 * time.Millisecond)
		b, _ := os.ReadFile("pid")
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	cancel()
	<-done
	if pid <= 0 {
		t.Fatal("未启动测试进程")
	}
	for range 100 {
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("子进程未回收")
}
