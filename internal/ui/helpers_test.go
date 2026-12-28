package ui

import (
	"regexp"

	"music/internal/keys"
)

var ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

// stripANSI 去掉颜色转义序列，便于按可见宽度断言。
func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

// offsetOf 返回单个按键字符对应的半音偏移。
func offsetOf(key string) (int, bool) {
	rs := []rune(key)
	if len(rs) != 1 {
		return 0, false
	}
	return keys.Offset(rs[0])
}
