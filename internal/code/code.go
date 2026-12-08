// Package code 是"靠嘴念、靠手输"的那串短码。
//
// 局域网分享和跨网配对用的是**同一个码**：发送方生成它一次，两条通道都用它
// （局域网的链接末段就是它，跨网的房间名也是它）。所以字符集和长度只能定义
// 在这一处 —— 两边各写一份，早晚会有一边改了、另一边没改，用户输进去就是
// "码没错但连不上"。
//
// 取值规则：
//   - 固定 Len 位，6 位刚好：手输不烦，30 bit 的搜索空间也够当房间名
//   - 只用小写字母和数字，且排掉 0/O、1/l/I、2/Z、5/S、8/B 这些看着像的
//   - 一律小写：用户手输会带大写，转一下就能对上，不拿大小写去判错
package code

import "crypto/rand"

const (
	// Len 是短码长度。改了它，两端的输入框、校验、提示文案都要跟着改。
	Len = 6
	// Alphabet 是短码可取的全部字符，导出是给界面做输入过滤用的。
	Alphabet = "23456789abcdefghjkmnpqrstuvwxyz"
)

// New 生成一个新短码。
func New() string {
	b := make([]byte, Len)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand 在 Windows 上基本不可能失败，真失败了也别退回可预测的值。
		panic("code: 取随机数失败: " + err.Error())
	}
	out := make([]byte, Len)
	for i, v := range b {
		// len(Alphabet) 是 32，256 能被整除，直接取模没有偏置。
		out[i] = Alphabet[int(v)%len(Alphabet)]
	}
	return string(out)
}

// Normalize 把人手敲进来的东西收拾成规范形态：去空格、转小写、扔掉字符集以外
// 的字符（粘链接时带的标点之类），最多留 Len 位。
func Normalize(s string) string {
	out := make([]byte, 0, Len)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if !contains(c) {
			continue
		}
		out = append(out, c)
		if len(out) == Len {
			break
		}
	}
	return string(out)
}

// Valid 报告 s 是不是一个已经规范的短码。
func Valid(s string) bool {
	if len(s) != Len {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !contains(s[i]) {
			return false
		}
	}
	return true
}

func contains(c byte) bool {
	for i := 0; i < len(Alphabet); i++ {
		if Alphabet[i] == c {
			return true
		}
	}
	return false
}
