package main

import (
	"fmt"
	"testing"

	"baozi/internal/history"

	"github.com/egoist/mygo/ui"
)

// 首页网格的容量必须跟着**实测**几何走，而不是常量估算。
//
// 这条测试复现的是真机上"已固定"区被压到底栏上的那一幕：测试环境的字体比
// 真机雅黑矮一点，按常量估出来的行高（cardRowStep）少算几像素，一屏几行叠
// 起来就几十像素，固定卡的名字正好压在底栏的键帽上。所以这里直接喂两组
// 实测值（矮字体 / 高字体），量出来的行数必须跟着变。
func TestHomeRowsFitFollowsMeasuredGeometry(t *testing.T) {
	a := testApp(t)
	a.cfg.Panel.Width, a.cfg.Panel.Height = 1000, 638
	a.homePanelW = 1000
	a.homeChromeH = 108 // 顶栏 + 两条分割线 + 底栏（实测值，比常量 100 大 8）
	a.homeTitleH = 28
	a.homeRowH = 110
	a.pinnedCount = 3

	fit := a.homeRowsFit()
	// 1000 宽排 9 列 → 3 个固定卡占 1 行；剩下的高度能放 3 行最近使用。
	// 手算：盒高 530 - (28+4+110) = 388；3 行要 32+330+24 = 386 ✓、4 行要 508 ✗。
	if fit.pinnedRows != 1 || fit.recentRows != 3 || !fit.pinnedTitle {
		t.Fatalf("1000x638、卡高 110 时应是 最近 3 行 / 固定 1 行（带标题），实际 %+v", fit)
	}

	// 换成"真机字体"：一行高 140、标题 30。能放的行数必须跟着少一行以上，
	// 否则就是又在按常量估。
	a.homeRowH, a.homeTitleH = 140, 30
	tall := a.homeRowsFit()
	if tall.pinnedRows != 1 {
		t.Fatalf("固定段应仍占 1 行，实际 %d", tall.pinnedRows)
	}
	if tall.recentRows >= fit.recentRows {
		t.Fatalf("行高涨到 140 后还能放 %d 行（矮字体时 %d 行）——容量没跟着实测走",
			tall.recentRows, fit.recentRows)
	}
	if tall.recentRows != 2 {
		t.Fatalf("行高 140、标题 30 时应能放 2 行，实际 %d", tall.recentRows)
	}

	// 面板小到连固定段都放不下：固定段自己按行截断，最近使用整段让位
	// —— 宁可少画固定卡，也不能把它们画到底栏上。
	a.cfg.Panel.Width, a.cfg.Panel.Height = 420, 260
	a.homePanelW = 420 // 宽度和实测时一致，才信实测行高（否则按两行名字的上界估）
	a.homeRowH, a.homeTitleH = 110, 28
	a.pinnedCount = 12 // 420 宽排 4 列 → 本来要 3 行
	small := a.homeRowsFit()
	if small.recentRows != 0 {
		t.Fatalf("小面板放不下最近使用，应为 0 行，实际 %d", small.recentRows)
	}
	if small.pinnedRows != 1 {
		t.Fatalf("小面板只放得下 1 行固定卡，实际 %d 行", small.pinnedRows)
	}

	// 再矮一点：带标题放不下、不带标题放得下——标题让位，卡片保住。
	// （240-140=100... 这里用 260 高、140 的固定开销凑出 120 的网格：
	//  一行 110 加 4 的内边距 = 114 装得下，再加 28 的标题就装不下了。）
	a.homeChromeH = 140
	a.pinnedCount = 3
	tight := a.homeRowsFit()
	if tight.pinnedRows != 1 || tight.pinnedTitle {
		t.Fatalf("放不下标题时应保留卡片、去掉标题，实际 %+v", tight)
	}
}

// 首页内容不许越出网格容器——越出去就是压到底栏上（用户截图里"已固定"
// 的名字和底栏键帽叠在一起）。
//
// 判据用**渲染出来的矩形**：固定卡绑了把手，card() 每帧把上一帧提交的矩形
// 记进 pinRects；网格容器也绑了把手，矩形在 homeBoxRect 里。固定卡的底边
// 必须落在容器内。正常尺寸下还要求固定卡真的画出来了（别为了不溢出就整段
// 藏掉）；只有面板小到物理上放不下一行时，才允许一张都不画。
func TestHomeGridStaysInsideBox(t *testing.T) {
	a := testApp(t)
	for i := 1; i <= 14; i++ {
		a.hist.TouchEntry(history.Entry{
			Path: fmt.Sprintf(`D:\proj\app%02d.exe`, i),
			Name: fmt.Sprintf("app%02d", i),
			Kind: history.KindFile, Ext: ".exe", Hint: `D:\proj`,
		})
	}
	for _, i := range []int{1, 2, 3, 4, 5, 6} {
		if _, ok := a.hist.TogglePin(fmt.Sprintf(`D:\proj\app%02d.exe`, i)); !ok {
			t.Fatalf("TogglePin %d 失败", i)
		}
	}
	stubAllIcons(a)

	a.cfg.Panel.Width, a.cfg.Panel.Height = 1000, 638
	tr := ui.NewTester(a.view, 1000, 638)
	tr.Frame()

	probe := func(label string, w, h int, mustShow bool) {
		a.cfg.Panel.Width, a.cfg.Panel.Height = w, h
		tr.SetSize(w, h)
		a.pinRects = nil
		// 三帧：第一帧摆新尺寸，第二帧读到新尺寸的矩形，第三帧等"标题让位"这类
		// 形状变化收敛。缩放中的单帧过渡不算（60fps 看不见），只要稳定态不溢出。
		tr.Frame()
		tr.Frame()
		tr.Frame()

		box := a.homeBoxRect
		if box.H <= 0 || a.homeRowH <= 0 || a.homeChromeH <= 0 {
			t.Errorf("[%s] 实测几何没取到：box=%v rowH=%.1f chrome=%.1f", label, box, a.homeRowH, a.homeChromeH)
			return
		}
		if mustShow && len(a.pinRects) == 0 {
			t.Fatalf("[%s] 固定卡一张都没画", label)
		}
		for i, r := range a.pinRects {
			if bottom := r.Y + r.H; bottom > box.Y+box.H+0.5 {
				t.Errorf("[%s] 第 %d 张固定卡底边 %.1f 越出网格容器（底边 %.1f）",
					label, i, bottom, box.Y+box.H)
			}
		}
		a.pinRects = nil
	}

	probe("1000x638", 1000, 638, true)
	probe("1100x820", 1100, 820, true)
	probe("700x480", 700, 480, true)
	probe("420x260", 420, 260, false)
	probe("1000x638 再回来", 1000, 638, true)
}
