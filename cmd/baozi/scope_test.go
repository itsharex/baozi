package main

import (
	"strings"
	"testing"

	"baozi/internal/index"
)

// 「作用域」：查询开头的路径段限定只在某个盘/目录里找，其余的词照旧在文件名上做与。
// 起因是 `c:\ baozi` / `c: baozi` 在原来的实现里都是零结果。
func TestSplitScope(t *testing.T) {
	cases := []struct {
		q, scope, rest string
	}{
		// 盘符 + 关键词：空格分隔
		{`c: baozi`, `c:\`, "baozi"},
		{`c:\ baozi`, `c:\`, "baozi"},
		// 盘符和关键词连在一起：以最后一个分隔符为界
		{`c:\baozi`, `c:\`, "baozi"},
		{`C:\Work\报告`, `c:\work\`, "报告"},
		{`c:baozi`, `c:\`, "baozi"},
		// 末尾带分隔符 = 纯目录，没有关键词
		{`c:\work\`, `c:\work\`, ""},
		{`C:/Work/ Notes`, `c:\work\`, "Notes"},
		// 多个词照旧
		{`d:\ 报告 2026`, `d:\`, "报告 2026"},
		// 盘符单独一段不认：那是敲 `c:\...` 的中途状态
		{`c:`, "", `c:`},
		// 不是盘符开头的一律不认，保持老的「路径子串」行为
		{`\baozi\`, "", `\baozi\`},
		{`work\baozi`, "", `work\baozi`},
		{`baozi`, "", `baozi`},
		{``, "", ``},
		{`   `, "", ``},
		// UNC：共享根整体是作用域，再往下取到最后一个分隔符
		{`\\server\share`, `\\server\share`, ""},
		{`\\server\share\x`, `\\server\share\`, "x"},
	}
	for _, c := range cases {
		scope, rest := splitScope(c.q)
		if scope != c.scope || rest != c.rest {
			t.Errorf("splitScope(%q) = (%q, %q)，期望 (%q, %q)",
				c.q, scope, rest, c.scope, c.rest)
		}
	}
}

func TestPathInScope(t *testing.T) {
	cases := []struct {
		path, scope string
		want        bool
	}{
		{`C:\baozi\note.txt`, `c:\`, true},
		{`D:\baozi\note.txt`, `c:\`, false},
		{`C:\Work\a.txt`, `c:\work\`, true},     // 大小写不敏感
		{`C:\work\a.txt`, `c:\work`, true},      // 作用域不带分隔符时按目录边界比
		{`C:\workshop\a.txt`, `c:\work`, false}, // 不能把 workshop 当成 work 的子目录
		{`C:\work\a.txt`, ``, true},             // 空作用域 = 不限
	}
	for _, c := range cases {
		if got := pathInScope(c.path, c.scope); got != c.want {
			t.Errorf("pathInScope(%q, %q) = %v，期望 %v", c.path, c.scope, got, c.want)
		}
	}
}

// scopeIndex 造一张两个盘根的表：C 盘有 baozi-note.txt、work\报告.txt，
// D 盘也有一份同名文件，用来验证作用域真的只放行一边。
func scopeIndex() *index.Table {
	type spec struct {
		name   string
		parent int32
		dir    bool
	}
	entries := []spec{
		{`C:\`, -1, true},
		{`baozi-note.txt`, 0, false},
		{`work`, 0, true},
		{`报告.txt`, 2, false},
		{`D:\`, -1, true},
		{`baozi-note.txt`, 4, false},
	}
	var names []byte
	nodes := make([]index.Node, 0, len(entries))
	for _, e := range entries {
		kind := index.KindFile
		if e.dir {
			kind = index.KindDir
		}
		nodes = append(nodes, index.Node{
			Parent:  e.parent,
			NameOff: uint32(len(names)),
			NameLen: uint16(len(e.name)),
			Kind:    kind,
		})
		names = append(names, e.name...)
	}
	return &index.Table{Nodes: nodes, Names: names}
}

// 回归：`c:\ baozi` 以前一条都搜不到 —— 空格让 `c:\` 变成文件名里必须出现的
// 子串，而文件名不可能含冒号；`c: baozi` 更早，连路径模式都进不去。
func TestSearchScopeRestrictsDrive(t *testing.T) {
	a := testApp(t)
	a.cat.Store(scopeIndex())

	got := a.searchAll(`c:\ baozi`)
	if len(got) == 0 {
		t.Fatal(`搜 "c:\ baozi" 什么都没找到`)
	}
	for _, r := range got {
		if !strings.HasPrefix(strings.ToLower(r.Path), `c:\`) {
			t.Fatalf("作用域是 c 盘，却混进了 %q", r.Path)
		}
	}

	got = a.searchAll(`d: baozi`)
	if len(got) == 0 {
		t.Fatal(`搜 "d: baozi" 什么都没找到`)
	}
	for _, r := range got {
		if !strings.HasPrefix(strings.ToLower(r.Path), `d:\`) {
			t.Fatalf("作用域是 d 盘，却混进了 %q", r.Path)
		}
	}

	// 只有目录、没有关键词：列出这个目录里的东西。
	got = a.searchAll(`c:\work\`)
	if len(got) == 0 {
		t.Fatal(`搜 "c:\work\" 什么都没找到`)
	}
	for _, r := range got {
		if !strings.HasPrefix(strings.ToLower(r.Path), `c:\work\`) {
			t.Fatalf("作用是列出 c:\\work，却混进了 %q", r.Path)
		}
	}
	var sawReport bool
	for _, r := range got {
		if r.Name == "报告.txt" {
			sawReport = true
		}
	}
	if !sawReport {
		t.Fatalf("c:\\work 下应有 报告.txt，实际只有 %d 条：%v", len(got), got)
	}

	// 反过来：不带作用域时照旧两个盘都能命中。
	got = a.searchAll("baozi")
	var c, d int
	for _, r := range got {
		switch {
		case strings.HasPrefix(strings.ToLower(r.Path), `c:\`):
			c++
		case strings.HasPrefix(strings.ToLower(r.Path), `d:\`):
			d++
		}
	}
	if c == 0 || d == 0 {
		t.Fatalf("不带作用域时两个盘都该有结果，实际 c=%d d=%d", c, d)
	}
}

// 通配符模式也要认作用域：`c:\ *.txt` 不该把 D 盘的 txt 带进来。
func TestSearchScopeAppliesToGlob(t *testing.T) {
	a := testApp(t)
	a.cat.Store(scopeIndex())

	a.query = `c:\ *.txt`
	got := a.searchAll(`c:\ *.txt`)
	if len(got) == 0 {
		t.Fatal(`搜 "c:\ *.txt" 什么都没找到`)
	}
	for _, r := range got {
		if !strings.HasPrefix(strings.ToLower(r.Path), `c:\`) {
			t.Fatalf("通配符模式作用域没生效，混进了 %q", r.Path)
		}
	}
}
