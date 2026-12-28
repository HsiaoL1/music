// Package keys 定义键盘到音高的映射。
package keys

import (
	"fmt"
	"strings"
	"unicode"
)

// Modifier 表示按下音符键时同时按住的修饰键。
type Modifier int

const (
	// ModNone 普通按键：固定时值。
	ModNone Modifier = iota
	// ModShift 延音（长时值）。
	ModShift
	// ModCtrl 短促音。
	ModCtrl
)

// whiteOffsets 白键按键 → 相对基准 C 的半音偏移。
var whiteOffsets = map[rune]int{
	'a': 0, 's': 2, 'd': 4, 'f': 5, 'g': 7, 'h': 9, 'j': 11,
	'k': 12, 'l': 14, ';': 16, '\'': 17,
}

// blackOffsets 黑键按键 → 相对基准 C 的半音偏移。
var blackOffsets = map[rune]int{
	'w': 1, 'e': 3, 't': 6, 'y': 8, 'u': 10, 'o': 13, 'p': 15,
}

// WhiteKeys 是白键按键的排列顺序（低音到高音），界面渲染用。
var WhiteKeys = []rune{'a', 's', 'd', 'f', 'g', 'h', 'j', 'k', 'l', ';', '\''}

// BlackAfter 表示第 i 个白键右侧紧邻的黑键按键（没有则无条目）。
var BlackAfter = map[int]rune{
	0: 'w', 1: 'e', 3: 't', 4: 'y', 5: 'u', 7: 'o', 8: 'p',
}

// Offset 返回按键对应的半音偏移。
func Offset(r rune) (int, bool) {
	if o, ok := whiteOffsets[r]; ok {
		return o, true
	}
	if o, ok := blackOffsets[r]; ok {
		return o, true
	}
	return 0, false
}

// IsBlack 判断按键是否是黑键。
func IsBlack(r rune) bool {
	_, ok := blackOffsets[r]
	return ok
}

var (
	whiteIndexByOffset = map[int]int{}
	blackAfterByOffset = map[int]int{}
)

func init() {
	for i, r := range WhiteKeys {
		if off, ok := whiteOffsets[r]; ok {
			whiteIndexByOffset[off] = i
		}
	}
	for i, r := range BlackAfter {
		if off, ok := blackOffsets[r]; ok {
			blackAfterByOffset[off] = i
		}
	}
}

// Locate 把相对基准音的半音偏移换算成键盘上的位置。
//
// 返回值：
//   - whiteIndex：白键序号；若是黑键，则是它左侧紧邻的白键序号
//   - black：是否为黑键
//   - ok：偏移是否落在键盘可弹奏范围内
func Locate(offset int) (whiteIndex int, black bool, ok bool) {
	if i, found := whiteIndexByOffset[offset]; found {
		return i, false, true
	}
	if i, found := blackAfterByOffset[offset]; found {
		return i, true, true
	}
	return 0, false, false
}

// Parse 解析 Bubble Tea 的 msg.String()，返回音符按键与修饰键。
//
// 终端拿不到松键事件，所以时值由修饰键决定：
//
//	"a"      → 普通
//	"A"      → Shift 延音（终端把 Shift+字母 上报成大写）
//	"ctrl+a" → Ctrl 短促
//
// 非音符键返回 ok=false。
func Parse(s string) (rune, Modifier, bool) {
	mod := ModNone

	if rest, ok := strings.CutPrefix(s, "ctrl+"); ok {
		mod = ModCtrl
		s = rest
	} else if rest, ok := strings.CutPrefix(s, "shift+"); ok {
		mod = ModShift
		s = rest
	}

	rs := []rune(s)
	if len(rs) != 1 {
		return 0, mod, false
	}

	r := rs[0]
	if unicode.IsUpper(r) {
		mod = ModShift
		r = unicode.ToLower(r)
	}

	if _, ok := Offset(r); !ok {
		return 0, mod, false
	}
	return r, mod, true
}

var noteNames = [...]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

// NoteName 把 MIDI 音高转成音名（60 → "C4"）。
func NoteName(midi int) string {
	if midi < 0 {
		midi = 0
	}
	return fmt.Sprintf("%s%d", noteNames[midi%12], midi/12-1)
}
