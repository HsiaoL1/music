package ui

import (
	"strings"
	"testing"
	"time"

	"music/internal/engine"
)

// enterPractice 切到练习模式并返回模型。
func enterPractice(t *testing.T) *Model {
	t.Helper()

	m, _, _ := newTestApp(t)
	press(t, m, "tab")
	if m.mode != modePractice {
		t.Fatal("应当处于练习模式")
	}
	return m
}

func TestPracticeDefaultsToFirstTrackHuman(t *testing.T) {
	m := enterPractice(t)

	modes := m.prac.clock.Modes()
	if len(modes) != 2 {
		t.Fatalf("应有 2 个声部，实际 %d", len(modes))
	}
	if modes[0] != engine.ModeHuman || modes[1] != engine.ModeAuto {
		t.Errorf("默认应为右手跟弹、左手自动，实际 %v", modes)
	}
}

func TestPracticeTransposesToFit(t *testing.T) {
	m := enterPractice(t)

	// 卡农右手最高音 F#5 超出键盘范围，应自动移调。
	if m.prac.clock.Transpose() == 0 {
		t.Error("应当发生移调")
	}
	if m.prac.clock.OutOfRange() != 0 {
		t.Errorf("移调后不应有超出音域的音符，实际 %d", m.prac.clock.OutOfRange())
	}
}

func TestPracticePressJudges(t *testing.T) {
	m := enterPractice(t)

	// 右手第一个音符在 t=0，移调后落在某个键上。
	target := m.prac.clock.Targets()
	if len(target) != 1 {
		t.Fatalf("应当有 1 个目标音，实际 %v", target)
	}

	m.prac.clock.Play()
	m.prac.clock.Advance(time.Millisecond)

	// 找到该目标对应的按键。
	key := keyForMidi(t, m.prac.clock.Base(), target[0])
	press(t, m, key)

	st := m.prac.clock.Stats()
	if st.Perfect+st.Great != 1 {
		t.Fatalf("应当命中 1 个音符: %+v", st)
	}
	if !strings.Contains(m.prac.feedback, "Perfect") && !strings.Contains(m.prac.feedback, "Great") {
		t.Errorf("应当给出判定反馈，实际 %q", m.prac.feedback)
	}
}

func TestPracticeWrongKeyCountsAsWrong(t *testing.T) {
	m := enterPractice(t)

	m.prac.clock.Play()
	m.prac.clock.Advance(time.Millisecond)

	// 目标音之外的一个键。
	target := m.prac.clock.Targets()[0]
	key := keyForMidi(t, m.prac.clock.Base(), target-1)
	press(t, m, key)

	if m.prac.clock.Stats().Wrong != 1 {
		t.Errorf("应记一次按错: %+v", m.prac.clock.Stats())
	}
	if !strings.Contains(m.prac.feedback, "按错") {
		t.Errorf("应提示按错，实际 %q", m.prac.feedback)
	}
}

func TestPracticeTempoKeys(t *testing.T) {
	m := enterPractice(t)

	before := m.prac.clock.Tempo()
	press(t, m, "right")
	if m.prac.clock.Tempo() <= before {
		t.Errorf("→ 应当加快速度: %v → %v", before, m.prac.clock.Tempo())
	}

	press(t, m, "left")
	press(t, m, "left")
	if m.prac.clock.Tempo() >= before {
		t.Errorf("← 应当减慢速度: %v", m.prac.clock.Tempo())
	}
}

func TestPracticeSpaceTogglesPlay(t *testing.T) {
	m := enterPractice(t)

	if m.prac.clock.Playing() {
		t.Fatal("进入练习模式时不应自动播放")
	}

	press(t, m, " ")
	if !m.prac.clock.Playing() {
		t.Error("空格应当开始播放")
	}

	press(t, m, " ")
	if m.prac.clock.Playing() {
		t.Error("再按空格应当暂停")
	}
}

func TestPracticeTabCyclesPresets(t *testing.T) {
	m := enterPractice(t)

	// 2 个声部 → 4 个预设：右手、左手、双手、全部自动。
	if len(m.prac.presets) != 4 {
		t.Fatalf("应有 4 个预设，实际 %d", len(m.prac.presets))
	}

	press(t, m, "tab")
	modes := m.prac.clock.Modes()
	if modes[0] != engine.ModeAuto || modes[1] != engine.ModeHuman {
		t.Errorf("第二个预设应为左手跟弹: %v", modes)
	}

	press(t, m, "tab")
	modes = m.prac.clock.Modes()
	if modes[0] != engine.ModeHuman || modes[1] != engine.ModeHuman {
		t.Errorf("第三个预设应为双手跟弹: %v", modes)
	}
}

func TestPracticeBothHandsWarnsOutOfRange(t *testing.T) {
	m := enterPractice(t)

	press(t, m, "tab") // 左手跟弹
	press(t, m, "tab") // 双手跟弹

	if m.prac.clock.OutOfRange() == 0 {
		t.Fatal("双手跟弹应当有超出音域的音符")
	}
	if !strings.Contains(m.View(), "超出键盘音域") {
		t.Error("界面应提示有音符超出音域")
	}
}

func TestPracticeWaitToggle(t *testing.T) {
	m := enterPractice(t)

	press(t, m, "w")
	if !m.prac.clock.Wait() {
		t.Error("W 应当开启等弹模式")
	}

	press(t, m, "w")
	if m.prac.clock.Wait() {
		t.Error("再按 W 应当关闭等弹模式")
	}
}

func TestPracticeLoopCycle(t *testing.T) {
	m := enterPractice(t)

	press(t, m, "l")
	if m.prac.loopStage != 1 {
		t.Fatalf("第一次按 L 应记录起点，实际阶段 %d", m.prac.loopStage)
	}
	if _, _, ok := m.prac.clock.Loop(); ok {
		t.Error("只有起点时不应启用循环")
	}

	press(t, m, "l")
	if m.prac.loopStage != 2 {
		t.Fatalf("第二次按 L 应启用循环，实际阶段 %d", m.prac.loopStage)
	}
	if _, _, ok := m.prac.clock.Loop(); !ok {
		t.Error("循环应当已启用")
	}

	press(t, m, "l")
	if m.prac.loopStage != 0 {
		t.Errorf("第三次按 L 应清除循环，实际阶段 %d", m.prac.loopStage)
	}
	if _, _, ok := m.prac.clock.Loop(); ok {
		t.Error("循环应当已清除")
	}
}

func TestPracticeRestart(t *testing.T) {
	m := enterPractice(t)

	m.prac.clock.Play()
	m.prac.clock.Advance(2 * time.Second)
	if m.prac.clock.Pos() == 0 {
		t.Fatal("应当已经前进")
	}

	press(t, m, "r")
	if m.prac.clock.Pos() != 0 {
		t.Errorf("R 应当回到开头，实际 %v", m.prac.clock.Pos())
	}
	if !m.prac.clock.Playing() {
		t.Error("R 之后应当继续播放")
	}
}

func TestPracticeMissFeedback(t *testing.T) {
	m := enterPractice(t)

	m.prac.clock.Play()
	// 前进到第一个音符的漏弹窗口之后。
	m.prac.clock.Advance(2 * time.Second)
	m.prac.tick(time.Now())

	if m.prac.clock.Stats().Miss == 0 {
		t.Fatal("应当产生漏弹")
	}
	if m.prac.feedback != "Miss" {
		t.Errorf("应提示 Miss，实际 %q", m.prac.feedback)
	}
}

func TestPracticeViewContainsSections(t *testing.T) {
	m := enterPractice(t)

	view := m.View()
	for _, want := range []string{"跟弹练习", "命中", "连击", "═══", "空格 播放/暂停"} {
		if !strings.Contains(view, want) {
			t.Errorf("界面应包含 %q", want)
		}
	}
}

func TestPracticeWaterfallRowsMatchSize(t *testing.T) {
	m := enterPractice(t)
	m.prac.setSize(30)

	lines := strings.Split(m.prac.waterfall(), "\n")
	if len(lines) != m.prac.rows {
		t.Errorf("瀑布流应有 %d 行，实际 %d", m.prac.rows, len(lines))
	}

	width := keyboardWidth()
	for i, line := range lines {
		if len([]rune(stripANSI(line))) != width {
			t.Errorf("第 %d 行宽度应为 %d，实际 %d", i, width, len([]rune(stripANSI(line))))
		}
	}
}

// keyForMidi 找到能弹出指定 MIDI 音高的按键字符串。
func keyForMidi(t *testing.T, base, midi int) string {
	t.Helper()

	offset := midi - base
	for _, key := range []string{"a", "w", "s", "e", "d", "f", "t", "g", "y", "h", "u", "j", "k", "o", "l", "p", ";", "'"} {
		if off, ok := offsetOf(key); ok && off == offset {
			return key
		}
	}
	t.Fatalf("音高 %d（偏移 %d）没有对应按键", midi, offset)
	return ""
}
