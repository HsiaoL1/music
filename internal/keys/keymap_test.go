package keys

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in    string
		wantR rune
		wantM Modifier
		wantK bool
	}{
		{"a", 'a', ModNone, true},
		{"A", 'a', ModShift, true},
		{"ctrl+a", 'a', ModCtrl, true},
		{"shift+a", 'a', ModShift, true},
		{"w", 'w', ModNone, true},
		{";", ';', ModNone, true},
		{"'", '\'', ModNone, true},
		{"esc", 0, ModNone, false},
		{"ctrl+c", 0, ModCtrl, false},
		{"1", 0, ModNone, false},
		{"", 0, ModNone, false},
	}

	for _, c := range cases {
		r, mod, ok := Parse(c.in)
		if ok != c.wantK {
			t.Errorf("Parse(%q) ok = %v, 期望 %v", c.in, ok, c.wantK)
			continue
		}
		if !c.wantK {
			continue
		}
		if r != c.wantR || mod != c.wantM {
			t.Errorf("Parse(%q) = (%q, %v), 期望 (%q, %v)", c.in, r, mod, c.wantR, c.wantM)
		}
	}
}

func TestOffsetsCoverFullOctaves(t *testing.T) {
	// 11 个白键 + 7 个黑键应当覆盖 C 到 F 的连续半音。
	seen := map[int]rune{}
	for r, off := range whiteOffsets {
		seen[off] = r
	}
	for r, off := range blackOffsets {
		seen[off] = r
	}

	for i := 0; i <= 17; i++ {
		if _, ok := seen[i]; !ok {
			t.Errorf("半音偏移 %d 没有对应按键", i)
		}
	}
}

func TestWhiteKeysMatchOffsets(t *testing.T) {
	if len(WhiteKeys) != len(whiteOffsets) {
		t.Fatalf("WhiteKeys 长度 %d 与 whiteOffsets %d 不一致", len(WhiteKeys), len(whiteOffsets))
	}
	for _, r := range WhiteKeys {
		if IsBlack(r) {
			t.Errorf("%q 不应被标记为黑键", r)
		}
		if _, ok := Offset(r); !ok {
			t.Errorf("%q 没有偏移", r)
		}
	}
}

func TestBlackAfterIndices(t *testing.T) {
	for i, r := range BlackAfter {
		if i < 0 || i >= len(WhiteKeys) {
			t.Errorf("黑键索引 %d 越界", i)
		}
		if !IsBlack(r) {
			t.Errorf("%q 应当是黑键", r)
		}
	}
}

func TestNoteName(t *testing.T) {
	cases := map[int]string{
		60: "C4",
		61: "C#4",
		69: "A4",
		71: "B4",
		72: "C5",
		50: "D3",
	}
	for midi, want := range cases {
		if got := NoteName(midi); got != want {
			t.Errorf("NoteName(%d) = %s, 期望 %s", midi, got, want)
		}
	}
}
