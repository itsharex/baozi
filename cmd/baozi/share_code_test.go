package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"baozi/internal/share"
)

// 端到端：一边开着局域网共享，一边在接收页只输短码。
// 这条链路上没有"用户选通道"这一步——先探局域网、找到就直取，
// 所以这里断言的正是"同一个码能被 Baozi 内部收走"。
func TestRecvByCodeOverLAN(t *testing.T) {
	a := testApp(t)

	src := t.TempDir()
	fileA := filepath.Join(src, "report.txt")
	if err := os.WriteFile(fileA, []byte("quarterly numbers"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirB := filepath.Join(src, "photos")
	if err := os.MkdirAll(dirB, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "a.png"), []byte("png-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}

	sess, err := share.Start("", time.Hour)
	if err != nil {
		t.Fatalf("开共享: %v", err)
	}
	defer sess.Stop()
	if sess.UDPListening() == false {
		t.Skip("发现口没抢到端口（可能另一个实例开着），跳过这条端到端")
	}
	sess.Add(fileA, dirB)
	sess.SetText("一段顺带的文本")

	dst := t.TempDir()
	r := &shareWindow{app: a, mode: shareRecv}
	r.net = &netShare{win: r}
	r.net.joinCode = sess.Token()
	r.net.dir = dst

	r.startRecv()

	// 局域网这条路正常情况下几百毫秒就完事；给足 8 秒兜住慢机器。
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		sn := r.net.snapshot()
		switch sn.stage {
		case p2pDone:
			if sn.channel != "lan" {
				t.Fatalf("应当走局域网通道，实际 %q（%s）", sn.channel, sn.note)
			}
			if b, err := os.ReadFile(filepath.Join(dst, "report.txt")); err != nil || string(b) != "quarterly numbers" {
				t.Fatalf("文件没落到目标目录：%v %q", err, b)
			}
			if b, err := os.ReadFile(filepath.Join(dst, "photos", "a.png")); err != nil || string(b) != "png-bytes" {
				t.Fatalf("目录里的文件没保留结构：%v %q", err, b)
			}
			if got := r.net.got(); got != "一段顺带的文本" {
				t.Fatalf("顺带的文本没收到：%q", got)
			}
			return
		case p2pFailed:
			t.Fatalf("接收失败：%s", sn.note)
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("8 秒还没收完，最后状态：%+v", r.net.snapshot())
}
