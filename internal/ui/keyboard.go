package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"music/internal/keys"
)

// 键盘渲染的单元格宽度。
const (
	cellW  = 5 // 白键
	blackW = 3 // 黑键
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true)
	mutedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	accentStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	goodStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	badStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))

	whiteStyle        = lipgloss.NewStyle().Width(cellW).Align(lipgloss.Center).Background(lipgloss.Color("255")).Foreground(lipgloss.Color("236"))
	blackStyle        = lipgloss.NewStyle().Width(blackW).Align(lipgloss.Center).Background(lipgloss.Color("238")).Foreground(lipgloss.Color("255"))
	pressedWhiteStyle = whiteStyle.Background(lipgloss.Color("203")).Foreground(lipgloss.Color("255"))
	pressedBlackStyle = blackStyle.Background(lipgloss.Color("203")).Foreground(lipgloss.Color("255"))
	targetWhiteStyle  = whiteStyle.Background(lipgloss.Color("33")).Foreground(lipgloss.Color("255"))
	targetBlackStyle  = blackStyle.Background(lipgloss.Color("33")).Foreground(lipgloss.Color("255"))

	nameStyle = lipgloss.NewStyle().Width(cellW).Align(lipgloss.Center).Foreground(lipgloss.Color("245"))
)

// keyboardWidth 是键盘渲染的总宽度。
func keyboardWidth() int { return len(keys.WhiteKeys) * cellW }

// columnSpan 返回某个键在键盘渲染中占据的起始列与宽度。
//
// 瀑布流与键盘共用这个换算，保证音符块与琴键严格对齐。
func columnSpan(whiteIndex int, black bool) (start, width int) {
	if black {
		return (whiteIndex+1)*cellW - blackW/2, blackW
	}
	return whiteIndex * cellW, cellW
}

func keyStyle(black, pressed, target bool) lipgloss.Style {
	switch {
	case pressed && black:
		return pressedBlackStyle
	case pressed:
		return pressedWhiteStyle
	case target && black:
		return targetBlackStyle
	case target:
		return targetWhiteStyle
	case black:
		return blackStyle
	default:
		return whiteStyle
	}
}

func orFalse(f func(int) bool) func(int) bool {
	if f == nil {
		return func(int) bool { return false }
	}
	return f
}

// renderKeyboard 渲染三行键盘：黑键行、白键行、音名行。
//
// pressed 与 target 用于判断某个 MIDI 音高当前是否被按下、是否是待弹目标，
// 传 nil 表示都不高亮。
func renderKeyboard(base int, pressed, target func(int) bool) string {
	pressed, target = orFalse(pressed), orFalse(target)

	n := len(keys.WhiteKeys)
	total := keyboardWidth()

	var blackParts []string
	cursor := 0
	for i := 0; i < n; i++ {
		r, ok := keys.BlackAfter[i]
		if !ok {
			continue
		}
		start, width := columnSpan(i, true)
		if start < cursor {
			start = cursor
		}
		if start > cursor {
			blackParts = append(blackParts, strings.Repeat(" ", start-cursor))
		}

		offset, _ := keys.Offset(r)
		midi := base + offset
		blackParts = append(blackParts, keyStyle(true, pressed(midi), target(midi)).Render(string(r)))
		cursor = start + width
	}
	if cursor < total {
		blackParts = append(blackParts, strings.Repeat(" ", total-cursor))
	}

	var whiteParts, nameParts []string
	for i, r := range keys.WhiteKeys {
		offset, _ := keys.Offset(r)
		midi := base + offset

		_ = i
		whiteParts = append(whiteParts, keyStyle(false, pressed(midi), target(midi)).Render(string(r)))
		nameParts = append(nameParts, nameStyle.Render(keys.NoteName(midi)))
	}

	return strings.Join([]string{
		strings.Join(blackParts, ""),
		strings.Join(whiteParts, ""),
		strings.Join(nameParts, ""),
	}, "\n")
}

// block 是瀑布流某一列区间上的一个色块。
type block struct {
	start int
	width int
	style lipgloss.Style
}

// renderBlocks 把一行里的色块渲染成定宽字符串，空隙用空格补齐。
func renderBlocks(blocks []block, total int) string {
	if len(blocks) == 0 {
		return strings.Repeat(" ", total)
	}

	// 按起始列排序（数量很小，插入排序即可）。
	for i := 1; i < len(blocks); i++ {
		b := blocks[i]
		j := i - 1
		for j >= 0 && blocks[j].start > b.start {
			blocks[j+1] = blocks[j]
			j--
		}
		blocks[j+1] = b
	}

	var parts []string
	cursor := 0
	for _, b := range blocks {
		if b.start < cursor {
			continue // 与前一个色块重叠，跳过
		}
		if b.start > cursor {
			parts = append(parts, strings.Repeat(" ", b.start-cursor))
		}
		parts = append(parts, b.style.Render(strings.Repeat(" ", b.width)))
		cursor = b.start + b.width
	}
	if cursor < total {
		parts = append(parts, strings.Repeat(" ", total-cursor))
	}
	return strings.Join(parts, "")
}
