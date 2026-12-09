package main

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
	"time"

	"baozi/internal/config"
)

// hook 的状态全在包级变量里（系统里只有一个钩子进程），测试也照这个用：
// 每次跑之前清干净，跑完数一下捕获到几次 toggle。
type keyEvent struct {
	down bool
	vk   uint32
}

func ctrlDown() keyEvent           { return keyEvent{true, vkLControl} }
func ctrlUp() keyEvent             { return keyEvent{false, vkLControl} }
func otherDown(vk uint32) keyEvent { return keyEvent{true, vk} }
func otherUp(vk uint32) keyEvent   { return keyEvent{false, vk} }

const vkC = 0x43
const vkShiftL = 0xA0

// run 按顺序喂一串按键事件，返回触发了几次唤出。
func run(t *testing.T, evs ...keyEvent) int {
	t.Helper()
	var buf bytes.Buffer
	out = bufio.NewWriter(&buf)
	armed, dirty = false, false
	lastCtrlUp = time.Time{}
	interval = config.DefaultDoubleCtrlIntervalMs * time.Millisecond
	disableFullscreen = false
	for _, e := range evs {
		msg := uint32(wmKeyUp)
		if e.down {
			msg = wmKeyDown
		}
		onKey(msg, e.vk)
	}
	return strings.Count(buf.String(), "toggle")
}

// 干净的连按两下要能唤出：这是全部功能的前提。
func TestDoubleCtrlFires(t *testing.T) {
	if n := run(t, ctrlDown(), ctrlUp(), ctrlDown()); n != 1 {
		t.Fatalf("连按两下 Ctrl 触发了 %d 次，想要 1 次", n)
	}
	// 只按一下不算。
	if n := run(t, ctrlDown(), ctrlUp()); n != 0 {
		t.Fatalf("按一下 Ctrl 也触发了 %d 次", n)
	}
}

// Ctrl+C 之后马上按 Ctrl（比如要去按 Ctrl+V），中间那次"松手"不能被当成
// 双击的前半 —— 否则面板会自己弹出来抢走这次 Ctrl+V。
func TestCtrlCThenCtrlDoesNotFire(t *testing.T) {
	n := run(t,
		ctrlDown(), otherDown(vkC), otherUp(vkC), ctrlUp(), // Ctrl+C
		ctrlDown(), // Ctrl+V 的 Ctrl
	)
	if n != 0 {
		t.Fatalf("Ctrl+C 之后按 Ctrl 触发了 %d 次，想要 0 次", n)
	}
}

// 但 Ctrl+C 之后正经连按两下，仍然要能唤出（别把状态机卡死）。
func TestDoubleCtrlWorksAfterCtrlC(t *testing.T) {
	n := run(t,
		ctrlDown(), otherDown(vkC), otherUp(vkC), ctrlUp(), // Ctrl+C
		ctrlDown(), ctrlUp(), ctrlDown(), // 再连按两下
	)
	if n != 1 {
		t.Fatalf("Ctrl+C 之后的连按触发了 %d 次，想要 1 次", n)
	}
}

// 按住 Ctrl 顺便按了个修饰键（Shift 之类）不算"脏"，仍然可以连按。
func TestModifierDoesNotDirtyHold(t *testing.T) {
	n := run(t,
		ctrlDown(), otherDown(vkShiftL), otherUp(vkShiftL), ctrlUp(),
		ctrlDown(),
	)
	if n != 1 {
		t.Fatalf("Ctrl+Shift 之后连按触发了 %d 次，想要 1 次", n)
	}
}

// 第二下按得太慢就不算双击：间隔归零的容差由 interval 决定。
func TestDoubleCtrlTooSlow(t *testing.T) {
	var buf bytes.Buffer
	out = bufio.NewWriter(&buf)
	armed, dirty = false, false
	disableFullscreen = false
	interval = 20 * time.Millisecond

	onKey(wmKeyDown, vkLControl)
	onKey(wmKeyUp, vkLControl)
	time.Sleep(60 * time.Millisecond)
	onKey(wmKeyDown, vkLControl)

	if n := strings.Count(buf.String(), "toggle"); n != 0 {
		t.Fatalf("超时的第二下还是触发了 %d 次", n)
	}
}
