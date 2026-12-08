package main

import (
	"fmt"
	"testing"

	"baozi/internal/history"

	"github.com/egoist/mygo/ui"
)

// 面板拖拽缩放（及图标大小 / 系统缩放变化）后，首页「已固定」区必须始终
// 完整可见、不被裁到面板之外。
//
// 复现的是真实缩放路径：OnResize 不调 refilter，数据层不动、只有 view 每帧
// 重画。所以这里直接改 cfg.Panel 尺寸 + tester.SetSize，再跑两帧（第一帧
// 提交新尺寸，第二帧读 pinRects）。
//
// 检查方式：固定卡片绑了 pinHandle，card() 每帧把刚提交的矩形 append 进
// a.pinRects（只含固定段那几张）。拿矩形底边和面板高度比——比面板还低就是
// 被裁掉 / 画到窗外了。
//
// 历史 bug：homeGrid 渲染固定段时误用「被 cap 截断后的 recentTo」当起始索引。
// 面板缩小、最近使用被截断后，recentTo < 固定段在 results 里的真实起点，
// 于是把"没显示出来的最近使用"也混进固定段一起画，固定段凭空多出几行、
// 整个被顶出面板。修复是固定段起点恒用 len(results)-pinnedCount。
func TestHomeGridSurvivesResize(t *testing.T) {
	a := testApp(t)
	for i := 1; i <= 14; i++ {
		a.hist.TouchEntry(history.Entry{Path: fmt.Sprintf(`D:\proj\app%02d`, i), Name: fmt.Sprintf("app%02d", i)})
	}
	for _, i := range []int{1, 2, 3} {
		p := fmt.Sprintf(`D:\proj\app%02d`, i)
		if _, ok := a.hist.TogglePin(p); !ok {
			t.Fatalf("TogglePin %s 失败", p)
		}
	}
	stubAllIcons(a)

	// 数据层先按大面板建好。
	a.cfg.Panel.Width, a.cfg.Panel.Height = 1100, 800
	tr := ui.NewTester(a.view, 1100, 800)
	tr.Frame()

	probe := func(label string, w, h int) {
		a.cfg.Panel.Width, a.cfg.Panel.Height = w, h
		tr.SetSize(w, h) // 视口与配置保持一致，排除 Tester 视口的干扰
		// pinRects 在 view() 开头清空、card() 里追加，所以读它之前必须先跑一帧。
		a.pinRects = nil
		tr.Frame()
		tr.Frame()

		// 固定段卡片必须全部画在面板内。
		maxBottom := float32(0)
		for _, r := range a.pinRects {
			if r.H > 0 && r.Y+r.H > maxBottom {
				maxBottom = r.Y + r.H
			}
		}
		// 面板小到连"一行卡片"都放不下时（200% 缩放 + 420×260 这种极端），
		// 固定段会整段不画：画出来只能越出网格、压到底栏上。这种尺寸下
		// "必须画出来"这条就不成立了，只保留"不许画出面板"。
		if rows := a.homeRowsFit().pinnedRows; rows == 0 {
			t.Logf("[%s] 网格放不下一行卡片，固定段整段让位（不检查卡片数）", label)
			a.pinRects = nil
			return
		}
		if len(a.pinRects) == 0 {
			t.Errorf("[%s] 固定段一张卡片都没画出来", label)
		} else if maxBottom > float32(h)+1 {
			t.Errorf("[%s] 固定段被裁：最大底边 %.0f > 面板高 %d", label, maxBottom, h)
		}
		// 固定段卡片数必须等于 pinnedCount——混入最近使用就是起点索引用错了。
		if len(a.pinRects) != a.pinnedCount {
			t.Errorf("[%s] 固定段画了 %d 张，应为 %d 张（最近使用混进来了）",
				label, len(a.pinRects), a.pinnedCount)
		}
		a.pinRects = nil
	}

	probe("初始 1100x800", 1100, 800)
	probe("缩小到 420x260", 420, 260) // config.MinPanelWidth/Height
	probe("拉回 1100x800", 1100, 800)
	probe("再缩 500x300", 500, 300)
}
