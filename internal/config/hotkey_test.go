package config

import "testing"

// 双击 Ctrl 的默认间隔是 200ms。50ms 那档实测大半次数打不开面板——
// 它只认"真正的连击"，手速正常的人按两下 Ctrl 中间就有 80~150ms。
func TestDoubleCtrlDefault(t *testing.T) {
	if got := Default().Hotkey.DoubleCtrlIntervalMs; got != 200 {
		t.Fatalf("默认间隔 %d ms，想要 200", got)
	}
}

// 旧配置里落盘的 50ms 是上一版的默认值，当成"从来没调过"升到新默认；
// 用户自己调过的值必须原样保留，否则设置里改了也不生效。
func TestDoubleCtrlLegacyDefaultMigrates(t *testing.T) {
	c := Default()
	c.Hotkey.DoubleCtrlIntervalMs = 50
	c.normalize()
	if c.Hotkey.DoubleCtrlIntervalMs != 200 {
		t.Fatalf("旧默认 50 没升上去，得到 %d", c.Hotkey.DoubleCtrlIntervalMs)
	}

	c = Default()
	c.Hotkey.DoubleCtrlIntervalMs = 350
	c.normalize()
	if c.Hotkey.DoubleCtrlIntervalMs != 350 {
		t.Fatalf("用户设的 350 被改成了 %d", c.Hotkey.DoubleCtrlIntervalMs)
	}
}
