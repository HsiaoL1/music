package score

import (
	"testing"
)

func TestLoadCanon(t *testing.T) {
	sc, err := Load("canon")
	if err != nil {
		t.Fatalf("加载 canon 失败: %v", err)
	}

	if sc.BPM <= 0 {
		t.Errorf("BPM 应为正数: %d", sc.BPM)
	}
	if len(sc.Tracks) != 2 {
		t.Fatalf("期望 2 个声部，实际 %d", len(sc.Tracks))
	}
	if sc.NoteCount() == 0 {
		t.Fatal("曲目没有音符")
	}
	if sc.LengthTicks() <= 0 {
		t.Fatal("曲目长度应为正")
	}
	if sc.Duration() <= 0 {
		t.Fatal("曲目时长应为正")
	}

	hands := map[string]bool{}
	for _, tr := range sc.Tracks {
		hands[tr.Hand] = true
	}
	if !hands["right"] || !hands["left"] {
		t.Errorf("应当同时包含左右手声部: %v", hands)
	}
}

func TestBuiltinContainsCanon(t *testing.T) {
	names := Builtin()
	found := false
	for _, n := range names {
		if n == "canon" {
			found = true
		}
	}
	if !found {
		t.Fatalf("内置曲目应包含 canon，实际: %v", names)
	}
}

func TestLoadMissing(t *testing.T) {
	if _, err := Load("不存在的曲目"); err == nil {
		t.Fatal("加载不存在的曲目应当报错")
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		sc   Score
	}{
		{"缺标题", Score{BPM: 60, Tracks: []Track{{Name: "x"}}}},
		{"bpm 非正", Score{Title: "x", BPM: 0, Tracks: []Track{{Name: "x"}}}},
		{"没有声部", Score{Title: "x", BPM: 60}},
		{"起始 tick 为负", Score{Title: "x", BPM: 60, Tracks: []Track{
			{Name: "x", Notes: []Note{{T: -1, D: 480, P: 60, V: 80}}},
		}}},
		{"时值为零", Score{Title: "x", BPM: 60, Tracks: []Track{
			{Name: "x", Notes: []Note{{T: 0, D: 0, P: 60, V: 80}}},
		}}},
		{"音高越界", Score{Title: "x", BPM: 60, Tracks: []Track{
			{Name: "x", Notes: []Note{{T: 0, D: 480, P: 200, V: 80}}},
		}}},
		{"力度越界", Score{Title: "x", BPM: 60, Tracks: []Track{
			{Name: "x", Notes: []Note{{T: 0, D: 480, P: 60, V: 200}}},
		}}},
	}

	for _, c := range cases {
		if err := c.sc.Validate(); err == nil {
			t.Errorf("%s 应当校验失败", c.name)
		}
	}
}

func TestValidateOK(t *testing.T) {
	sc := Score{
		Title: "x",
		BPM:   60,
		Tracks: []Track{
			{Name: "右手", Hand: "right", Notes: []Note{{T: 0, D: 480, P: 60, V: 80}}},
		},
	}
	if err := sc.Validate(); err != nil {
		t.Fatalf("合法乐谱不应报错: %v", err)
	}
	if sc.LengthTicks() != 480 {
		t.Errorf("长度应为 480，实际 %d", sc.LengthTicks())
	}
	// 60 BPM 下一个四分音符 = 1 秒。
	if d := sc.Duration(); d.Seconds() != 1 {
		t.Errorf("时长应为 1 秒，实际 %v", d)
	}
}
