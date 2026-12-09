package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 心跳必须在服务"起来的那一刻"就有，不能等首轮索引建完。
//
// 之前它写在索引循环的末尾，而首轮全量扫描在循环之前跑（本机 222 万项约 21 秒）：
// 用户装完立刻打开设置，主程序看不到心跳，就在界面上写「已安装但未运行」。
func TestHeartbeatWrittenRightAfterStart(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go startHeartbeat(ctx, dir)

	path := filepath.Join(dir, "index.heartbeat")
	deadline := time.Now().Add(2 * time.Second)
	for {
		if st, err := os.Stat(path); err == nil && st.Size() > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("服务起来两秒了还没有心跳文件 —— 装完立刻打开设置就会显示「已安装但未运行」")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// 心跳跟着 ctx 停：服务被停掉后这个 goroutine 不能继续往上写文件。
func TestHeartbeatStopsWithContext(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		startHeartbeat(ctx, dir)
		close(done)
	}()

	path := filepath.Join(dir, "index.heartbeat")
	waitFile(t, path)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ctx 取消了还在跳")
	}
}

func waitFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if st, err := os.Stat(path); err == nil && st.Size() > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s 没出现", path)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
