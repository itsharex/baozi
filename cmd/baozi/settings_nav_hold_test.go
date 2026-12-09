package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 点左栏远端的一项，右栏平滑滚过去。整个滚动过程（以及之后）里，左栏高亮
// 都必须咬住点中的那一项 —— 不许被阅读线中途抢走，也就不许"从上到下依次
// 走一遍"。以前 ScrollIntoView 的平滑滚动走框架的 wheel 动画，track.Scrolling()
// 看不到它，spy 每帧都在跑，高亮就踩着台阶咯噔过去。
func TestSettingsNavHighlightHoldsWhileScrolling(t *testing.T) {
	a := testApp(t)
	s := &settingsWindow{app: a}
	s.load()
	tr := ui.NewTester(s.view, 900, 820)
	tr.Frame()

	if err := tr.Click(settingsNavItems[secAbout]); err != nil {
		t.Fatalf("点左栏「%s」失败：%v", settingsNavItems[secAbout], err)
	}
	tr.Frame()
	if s.navSel != secAbout {
		t.Fatalf("点左栏「%s」没选中它，navSel=%d", settingsNavItems[secAbout], s.navSel)
	}

	start := s.track.Y
	scrolled := false
	for i := 0; i < 180; i++ {
		tr.Advance(16 * time.Millisecond)
		tr.Frame()
		if s.navSel != secAbout {
			t.Fatalf("滚动第 %d 帧高亮跑到「%s」（y=%.1f，起点 %.1f）",
				i, settingsNavItems[s.navSel], s.track.Y, start)
		}
		if s.track.Y != start {
			scrolled = true
		}
	}
	if !scrolled {
		t.Fatal("右栏没有滚动，「关于」本来就在视口里，这条测不到东西")
	}
	if s.navTarget != -1 {
		t.Fatalf("滚动停了跳转锁还挂着，navTarget=%d", s.navTarget)
	}
}
