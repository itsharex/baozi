package main

import "testing"

// TestIsUninstallFlag 只验参数识别：正常启动（无参数）和其它参数都不能进
// 无人值守卸载分支，否则双击启动会忽然变成"删数据然后退出"。
func TestIsUninstallFlag(t *testing.T) {
	yes := []string{"--uninstall", "-uninstall", " Uninstall "}
	for _, a := range yes {
		if !isUninstallFlag([]string{a}) {
			t.Errorf("%q 应该识别为卸载命令", a)
		}
	}
	no := [][]string{nil, {}, {"--help"}, {"--update-now"}, {"--uninstallx"}, {"x", "--uninstall"}}
	for _, args := range no {
		if isUninstallFlag(args) {
			t.Errorf("%v 不该被识别为卸载命令", args)
		}
	}
}
