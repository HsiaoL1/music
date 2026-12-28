package ui

import (
	"strings"
	"testing"

	"music/internal/keys"
)

// TestKeyboardColumnsMatchWaterfall 保证瀑布流色块与琴键使用同一套列换算。
func TestKeyboardColumnsMatchWaterfall(t *testing.T) {
	base := 60
	view := renderKeyboard(base, nil, nil)
	lines := strings.Split(view, "\n")
	if len(lines) != 3 {
		t.Fatalf("键盘应渲染 3 行，实际 %d", len(lines))
	}

	blackRow := []rune(stripANSI(lines[0]))
	whiteRow := []rune(stripANSI(lines[1]))

	for i, r := range keys.WhiteKeys {
		offset, ok := keys.Offset(r)
		if !ok {
			t.Fatalf("%q 没有偏移", r)
		}
		wi, black, ok := keys.Locate(offset)
		if !ok || black {
			t.Fatalf("白键 %q 反查失败", r)
		}

		start, width := columnSpan(wi, false)
		if start != i*cellW || width != cellW {
			t.Errorf("白键 %q 列区间应为 (%d, %d)，实际 (%d, %d)", r, i*cellW, cellW, start, width)
		}

		// 标签在单元格内居中。
		labelCol := start + width/2
		if labelCol >= len(whiteRow) || whiteRow[labelCol] != r {
			t.Errorf("白键 %q 应出现在第 %d 列", r, labelCol)
		}
	}

	for i, r := range keys.BlackAfter {
		offset, ok := keys.Offset(r)
		if !ok {
			t.Fatalf("%q 没有偏移", r)
		}
		wi, black, ok := keys.Locate(offset)
		if !ok || !black {
			t.Fatalf("黑键 %q 反查失败", r)
		}
		if wi != i {
			t.Errorf("黑键 %q 应跟随第 %d 个白键，实际 %d", r, i, wi)
		}

		start, width := columnSpan(wi, true)
		labelCol := start + width/2
		if labelCol >= len(blackRow) || blackRow[labelCol] != r {
			t.Errorf("黑键 %q 应出现在第 %d 列", r, labelCol)
		}
	}
}

func TestRenderBlocksFillsWidth(t *testing.T) {
	total := 20

	// 空行应补满空格。
	if got := len([]rune(renderBlocks(nil, total))); got != total {
		t.Errorf("空行宽度应为 %d，实际 %d", total, got)
	}

	blocks := []block{
		{start: 10, width: 5, style: noteHumanStyle},
		{start: 2, width: 3, style: noteAutoStyle},
	}
	got := []rune(stripANSI(renderBlocks(blocks, total)))
	if len(got) != total {
		t.Fatalf("宽度应为 %d，实际 %d", total, len(got))
	}
	for _, i := range []int{2, 3, 4, 10, 11, 12, 13, 14} {
		if got[i] != ' ' {
			t.Errorf("第 %d 列应被色块覆盖", i)
		}
	}
	if got[5] != ' ' || got[9] != ' ' {
		t.Error("色块之间的空隙应保持为空格")
	}
}

func TestRenderBlocksSkipsOverlap(t *testing.T) {
	blocks := []block{
		{start: 0, width: 6, style: noteHumanStyle},
		{start: 2, width: 4, style: noteAutoStyle}, // 与前一个重叠
	}
	got := []rune(stripANSI(renderBlocks(blocks, 10)))
	if len(got) != 10 {
		t.Fatalf("宽度应为 10，实际 %d", len(got))
	}
}
