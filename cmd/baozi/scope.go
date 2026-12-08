package main

import (
	"strings"

	"baozi/internal/index"
)

// 搜索的作用域：查询最前面那段路径，用来限定"只在哪个盘 / 哪个目录里找"。
//
// 起因：模糊模式里空格是"每个词都得命中**文件名**"的与关系，所以 `c: baozi`
// 永远搜不到东西（Windows 文件名不允许冒号，`c:` 这个词一次也命不中）；而
// 老代码只在查询里出现 `\` 或 `/` 时切到"整串路径子串"，`c:\ baozi` 里的空格
// 又会被算进子串里，照样零结果。两头都走不通。
//
// 现在的口径：
//
//	`c:\ baozi`         → 作用域 c:\ + 关键词 baozi（C 盘里找 baozi）
//	`c:\work baozi`     → 作用域 c:\ + 关键词 work / baozi（和上一行等价，见下）
//	`c:\work\ 报告`     → 作用域 c:\work\ + 关键词 报告
//	`d:\work\`          → 作用域整个目录，没有关键词（等于浏览这个目录）
//	`\baozi\`           → 不是作用域，仍走老的"路径子串"，行为不变
//	`work\baozi`        → 同上
//
// 一个刻意的取舍：作用域只认第一个空格之前的那一段，也就是路径里不能有空格。
// 换来的是 `c:\Progra~` 这类最常用写法不用加引号，也不用引入一门查询语法。
// 带空格的目录仍然能搜到 —— 只是不能当作用域，得写成 `c:\ work` 再叠加词。

// splitScope 把查询开头那段路径剥成作用域，剩下的部分当关键词返回。
// 认不出作用域时原样返回（scope 为空）。
func splitScope(q string) (scope, rest string) {
	s := strings.TrimSpace(q)
	if s == "" {
		return "", ""
	}
	// 第一段 = 第一个空格/制表符之前；剩下的字面保留原大小写（命令参数要用原文）。
	end := len(s)
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		end = i
	}
	token, tail := s[:end], strings.TrimSpace(s[end:])

	// 归一化只用来判断"像不像路径"：斜杠统一成反斜杠、折小写。
	// 这两步对 ASCII 与汉字都不改字节数，所以切点可以直接用回原串。
	norm := strings.ToLower(strings.ReplaceAll(token, "/", `\`))
	cut, ok := scopeCut(norm)
	if !ok {
		return "", s
	}
	scope = norm[:cut]
	// 只有盘符（c: / c:b）时补一个分隔符，好让 pathInScope 按目录边界比。
	if len(scope) == 2 && scope[1] == ':' {
		scope += `\`
	}
	rest = strings.TrimSpace(token[cut:] + " " + tail)
	// `c:` 单独一段不认：那多半是正在敲 `c:\...` 的中途状态，认了就会在
	// 每敲一个字符时触发一次"整个 C 盘"的遍历（PathOf 要把 179 万条都拼一遍），
	// 卡得像是死机。写成 `c:\` 或 `c: baozi` 都照认。
	if cut == 2 && rest == "" {
		return "", s
	}
	return scope, rest
}

// scopeCut 返回"作用域到第几个字节为止"。
//
// 规则：以最后一个分隔符为界 —— 它之前是作用域，之后的部分留给关键词。
// 所以 `c:\baozi` 是"在 C 盘找 baozi"，而不是"C 盘下那个叫 baozi 的目录"；
// 想表达后者就在结尾补一个反斜杠（`c:\baozi\`）。
func scopeCut(norm string) (int, bool) {
	switch {
	case len(norm) >= 2 && isDriveLetter(norm[0]) && norm[1] == ':':
		if i := strings.LastIndex(norm, `\`); i >= 2 { // 至少 "c:\"
			if i == len(norm)-1 { // 结尾就是目录：整段当作用域
				return len(norm), true
			}
			return i + 1, true
		}
		return 2, true // 只有盘符：c: / c:b
	case strings.HasPrefix(norm, `\\`):
		if len(norm) <= 3 { // `\\` 或 `\x` 这种半截，不认
			return 0, false
		}
		if i := strings.LastIndex(norm, `\`); i >= 2 {
			if i == len(norm)-1 {
				return len(norm), true
			}
			if strings.Count(norm, `\`) == 3 { // \\server\share：共享根整体是作用域
				return len(norm), true
			}
			return i + 1, true
		}
		return len(norm), true // \\server
	}
	return 0, false
}

// pathInScope 判断一条路径是否落在作用域里（大小写不敏感）。
func pathInScope(path, scope string) bool {
	if scope == "" {
		return true
	}
	low := strings.ToLower(path)
	if strings.HasSuffix(scope, `\`) {
		return strings.HasPrefix(low, scope)
	}
	// 作用域末尾没有分隔符时按目录边界比：c:\work 不该命中 c:\workshop。
	return low == scope || strings.HasPrefix(low, scope+`\`)
}

// scopeFilter 是扫描索引时的作用域判定，按"父目录"记住上一次的结论。
//
// 为什么要缓存：判定一条路径是否在作用域里，只能顺父链拼出绝对路径（PathOf）。
// 对 179 万条逐个拼，整盘浏览要将近一秒。而索引是按目录深度优先排的，同一目录
// 下的成千上万条挨在一起 —— 记住上一个父目录就够了，路径拼装次数从"条目数"
// 降到"目录数"，快了约一个量级。
type scopeFilter struct {
	tab   *index.Table
	scope string
	// 上一次算过的父目录及其结论；parent = -2 表示还没算过。
	parent int32
	ok     bool
}

func newScopeFilter(tab *index.Table, scope string) *scopeFilter {
	return &scopeFilter{tab: tab, scope: scope, parent: -2}
}

// has 判断第 i 条是否在作用域内。
func (f *scopeFilter) has(i int32) bool {
	if f.scope == "" {
		return true
	}
	n := f.tab.At(i)
	if n == nil {
		return false
	}
	if n.Parent < 0 {
		// 盘根自己：它就是 "C:\"，直接按路径比。
		return pathInScope(f.tab.PathOf(i), f.scope)
	}
	if n.Parent != f.parent {
		f.parent = n.Parent
		dir := f.tab.PathOf(n.Parent)
		// 子项的路径 = 父目录 + "\" + 名字，所以"父目录带分隔符后是否以作用域
		// 开头"就是全部子项的共同答案。作用域末尾不带分隔符（UNC）时退回逐条比。
		f.ok = strings.HasPrefix(strings.ToLower(dir)+`\`, f.scope) || pathInScope(dir, f.scope)
	}
	return f.ok
}

func isDriveLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
