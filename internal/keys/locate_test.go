package keys

import "testing"

func TestLocate(t *testing.T) {
	cases := []struct {
		offset    int
		wantIndex int
		wantBlack bool
		wantOK    bool
	}{
		{0, 0, false, true},  // C
		{1, 0, true, true},   // C#，跟在第 0 个白键后
		{2, 1, false, true},  // D
		{3, 1, true, true},   // D#
		{4, 2, false, true},  // E
		{5, 3, false, true},  // F
		{6, 3, true, true},   // F#
		{11, 6, false, true}, // B
		{12, 7, false, true}, // 高音 C
		{13, 7, true, true},  // 高音 C#
		{17, 10, false, true},
		{18, 0, false, false},
		{-1, 0, false, false},
	}

	for _, c := range cases {
		idx, black, ok := Locate(c.offset)
		if ok != c.wantOK {
			t.Errorf("Locate(%d) ok = %v, 期望 %v", c.offset, ok, c.wantOK)
			continue
		}
		if !c.wantOK {
			continue
		}
		if idx != c.wantIndex || black != c.wantBlack {
			t.Errorf("Locate(%d) = (%d, %v), 期望 (%d, %v)", c.offset, idx, black, c.wantIndex, c.wantBlack)
		}
	}
}

func TestLocateCoversEveryKey(t *testing.T) {
	// 每个按键的偏移都应能反查回键盘位置。
	for _, r := range WhiteKeys {
		off, ok := Offset(r)
		if !ok {
			t.Fatalf("%q 没有偏移", r)
		}
		idx, black, ok := Locate(off)
		if !ok || black {
			t.Errorf("白键 %q 反查失败: idx=%d black=%v ok=%v", r, idx, black, ok)
		}
		if WhiteKeys[idx] != r {
			t.Errorf("白键 %q 反查到了 %q", r, WhiteKeys[idx])
		}
	}

	for i, r := range BlackAfter {
		off, ok := Offset(r)
		if !ok {
			t.Fatalf("%q 没有偏移", r)
		}
		idx, black, ok := Locate(off)
		if !ok || !black {
			t.Errorf("黑键 %q 反查失败: idx=%d black=%v ok=%v", r, idx, black, ok)
		}
		if idx != i {
			t.Errorf("黑键 %q 应跟随第 %d 个白键，实际 %d", r, i, idx)
		}
	}
}
