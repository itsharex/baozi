package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// jumpTo 点左栏一项，把平滑滚动跑完，返回右栏最后停在哪。
func jumpTo(t *testing.T, tr *ui.Tester, s *settingsWindow, name string) float32 {
	t.Helper()
	if err := tr.Click(name); err != nil {
		t.Fatalf("点左栏「%s」失败：%v", name, err)
	}
	tr.Frame()
	tr.Advance(time.Second)
	tr.Frame()
	return s.track.Y
}

// 点同一项两次，要停在同一个位置：滚动量该由真实排版算出来，
// 不能跟着"上一次滚到哪儿"漂。
func TestSettingsNavJumpLandsSamePlace(t *testing.T) {
	a := testApp(t)
	s := &settingsWindow{app: a}
	s.navJump = -1
	s.load()
	tr := ui.NewTester(s.view, 900, 820)

	first := jumpTo(t, tr, s, settingsNavItems[secRank])
	if first <= 0 {
		t.Fatalf("点「%s」右栏没动，track.Y=%v", settingsNavItems[secRank], first)
	}
	jumpTo(t, tr, s, settingsNavItems[secHotkey])
	again := jumpTo(t, tr, s, settingsNavItems[secRank])
	// 剩下的是 spring 收敛的浮点尾差（不到 0.01 DIP），肉眼不可见；要拦的是
	// 真正的位置漂移 —— 那起码是几十像素。
	if diff := again - first; diff > 0.5 || diff < -0.5 {
		t.Fatalf("同一点「%s」两次，停在两个位置：%v / %v",
			settingsNavItems[secRank], first, again)
	}
}

// 右栏手工滚动时，左栏要跟着换到当前那一段；而且这次换项不能反过来
// 再发一个跳转请求，否则手一滚就被拽回去。
func TestSettingsNavFollowsScroll(t *testing.T) {
	a := testApp(t)
	s := &settingsWindow{app: a}
	s.navJump = -1
	s.load()
	tr := ui.NewTester(s.view, 900, 820)
	if s.navSel != secHotkey {
		t.Fatalf("左栏默认应停在「唤出」，实际 %d", s.navSel)
	}

	// 在右栏中间滚一把（左边 x 是左栏，别滚错了）。
	tr.Wheel(600, 420, 0, 400)
	tr.Frame()
	tr.Advance(2 * time.Second)
	tr.Frame()

	if s.track.Y <= 0 {
		t.Fatalf("右栏没滚起来，track.Y=%v", s.track.Y)
	}
	if s.navSel == secHotkey {
		t.Fatalf("右栏已经滚到 %v，左栏还停在「唤出」", s.track.Y)
	}
	if s.navJump != -1 {
		t.Fatalf("跟着滚动变的选中项不该触发跳转，navJump=%d", s.navJump)
	}
	dumpPreview(t, tr)
}
