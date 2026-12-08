package main

import (
	_ "embed"
	"log"
	"sync"

	"strings"

	"baozi/internal/search"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 图标资源（同一个包子形象，三个地方各取所需）：
//
//	assets/tray.png      托盘/通知栏，32×32 PNG（TrayOptions.Icon 要 PNG）
//	assets/baozi.ico     16/24/32/48/64/128/256 多尺寸，由 rsrc 打进 exe
//	assets/icon-256.png  256 预览，只用于文档
//
// 每个尺寸都是按解析式重画的（圆角方块 + 包子 + 顶部三道褶，4×4 超采样），
// 不是把一张大图缩下来——16px 上褶会自动省掉，缩图会糊成三条竖杠。
// 生成器在 tools/icongen（//go:build ignore），改配色/形状后跑一遍即可。

//go:embed assets/tray.png
var trayPNG []byte

// trayIcon 返回托盘图标。
func trayIcon() []byte { return trayPNG }

// 结果列表里的类型图标：单色线框，颜色跟着主题走（TextColor）。
//
// 之前用的是系统给的文件类型图标（IShellItemImageFactory 按 24px 要的 PNG），
// 问题很实际：那是"资源管理器里长什么样"的彩色位图，白色纸片在深色玻璃底上
// 极刺眼，24px 又不是图标原生尺寸，按 DPI 放大后边缘糊，同一排里花花绿绿
// 也不成体系。Pane 的文件行是同一套单色线框图标，这里照它的做法来。
//
// 应用例外：应用的彩色图标是辨识度本身，继续用系统图标（见 appIcon）。
var (
	glyphFile = svg(`<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/>`)
	glyphDoc  = svg(`<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M9 13h6"/><path d="M9 17h4"/>`)
	glyphDir  = svg(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	glyphImg  = svg(`<rect width="18" height="18" x="3" y="3" rx="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21"/>`)
	glyphVid  = svg(`<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="m10 11 5 2.5-5 2.5Z"/>`)
	glyphAud  = svg(`<path d="M9 18V6l12-2v12"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`)
	glyphZip  = svg(`<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>`)
	glyphCode = svg(`<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="m11 12-2 2 2 2"/><path d="m15 12 2 2-2 2"/>`)
	glyphTerm = svg(`<polyline points="4 17 10 11 4 5"/><line x1="12" x2="20" y1="19" y2="19"/>`)

	// 右键菜单的线框图标：固定（图钉）、打开所在文件夹、拷贝路径、从历史删除（垃圾桶）。
	// 和上面同一套 24 网格线框，只是用菜单时走 mygo.NewMenuIconSVG 转成模板位图
	// （见 menuIcons），颜色由菜单的 IconColor 给。
	glyphPin    = svg(`<path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V17a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-1.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V6h1a2 2 0 0 0 0-4H8a2 2 0 0 0 0 4h1Z"/>`)
	glyphFolder = svg(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	glyphCopy   = svg(`<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	glyphTrash  = svg(`<path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/><line x1="10" x2="10" y1="11" y2="17"/><line x1="14" x2="14" y1="11" y2="17"/>`)
	glyphUnpin  = svg(`<path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V17a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-1.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V6h1a2 2 0 0 0 0-4H8a2 2 0 0 0 0 4h1Z"/><line x1="2" x2="22" y1="2" y2="22"/>`)

	// 互传「怎么发」的两张卡片：局域网画成一屋子设备挂在同一个交换机上，
	// 跨网画成地球。选型靠图标一眼分开，不靠读那一行长标签。
	glyphLan = svg(`<rect width="6" height="6" x="9" y="2" rx="1"/><rect width="6" height="6" x="2" y="16" rx="1"/><rect width="6" height="6" x="16" y="16" rx="1"/><path d="M5 16v-3a1 1 0 0 1 1-1h12a1 1 0 0 1 1 1v3"/><path d="M12 12V8"/>`)
	glyphWan = svg(`<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/>`)
)

// svg 把一段路径包成 24 网格的线框图标（描边取当前文字色）。
func svg(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" ` +
		`stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

// 扩展名分组：决定用哪个线框图标。查不到就退回通用文件图标。
var (
	docExts   = toSet("txt md markdown pdf doc docx dot rtf odt xls xlsx xlsm csv tsv ppt pptx pps ppsx wps et dps epub")
	imageExts = toSet("png jpg jpeg jfif gif bmp dib webp ico svg tif tiff heic heif raw cr2 nef avif")
	videoExts = toSet("mp4 mkv mov avi wmv flv webm ts m4v mpg mpeg 3gp rmvb vob")
	audioExts = toSet("mp3 wav flac aac m4a ogg opus wma ape mid midi amr")
	zipExts   = toSet("zip rar 7z tar gz tgz bz2 xz z zst lz4 iso cab jar apk whl")
	codeExts  = toSet("go js jsx ts tsx py pyw java kt kts c h cc cpp cxx hpp hxx cs rs " +
		"rb php swift lua pl sql sh bash zsh ps1 psm1 bat cmd " +
		"json yaml yml toml ini cfg conf xml html htm css scss less vue svelte proto gradle cmake")
)

func toSet(names string) map[string]bool {
	m := make(map[string]bool, 64)
	for _, n := range strings.Fields(names) {
		m[n] = true
	}
	return m
}

// glyphFor 返回结果左侧的类型图标。应用返回 nil —— 它用系统彩色图标。
func glyphFor(r search.Result) *ui.SVG {
	switch r.Kind {
	case search.KindApp:
		return nil
	case search.KindDir:
		return glyphDir
	case search.KindCommand:
		return glyphTerm
	}
	ext := strings.ToLower(strings.TrimPrefix(r.Ext, "."))
	switch {
	case docExts[ext]:
		return glyphDoc
	case imageExts[ext]:
		return glyphImg
	case videoExts[ext]:
		return glyphVid
	case audioExts[ext]:
		return glyphAud
	case zipExts[ext]:
		return glyphZip
	case codeExts[ext]:
		return glyphCode
	}
	return glyphFile
}

// 右键菜单的模板图标（mygo.MenuIcon）：把上面的线框 SVG 转成菜单能用的位图。
// template=true 只取形状覆盖率，颜色由菜单项的 IconColor 给（见 itemMenu）。
//
// 懒加载：第一次建菜单时才转，之后复用。转换本身不依赖消息循环，
// 但 mygo 初始化前调用不保证安全，所以放这里而不是包级 var。
var (
	menuIconOnce sync.Once
	menuIcons    struct {
		pin, unpin, folder, copy, trash *mygo.MenuIcon
	}
)

func buildMenuIcons() {
	build := func(s *ui.SVG) *mygo.MenuIcon {
		ic, err := mygo.NewMenuIconSVG(s, true)
		if err != nil {
			log.Printf("菜单图标构建失败: %v", err)
			return nil
		}
		return ic
	}
	menuIcons.pin = build(glyphPin)
	menuIcons.unpin = build(glyphUnpin)
	menuIcons.folder = build(glyphFolder)
	menuIcons.copy = build(glyphCopy)
	menuIcons.trash = build(glyphTrash)
}

// ensureMenuIcons 幂等地构建菜单图标。itemMenu 每次建菜单前调一下。
func ensureMenuIcons() {
	menuIconOnce.Do(buildMenuIcons)
}
