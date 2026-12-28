package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"music/internal/audio"
	"music/internal/score"
)

// stubSynth 记录收到的调用，用于验证按键是否真的触发了发声。
type stubSynth struct {
	noteOn  []int
	noteOff []int
	allOff  int
}

func (s *stubSynth) NoteOn(key, velocity int)   { s.noteOn = append(s.noteOn, key) }
func (s *stubSynth) NoteOff(key int)            { s.noteOff = append(s.noteOff, key) }
func (s *stubSynth) SetSustain(on bool)         {}
func (s *stubSynth) AllNotesOff(immediate bool) { s.allOff++ }
func (s *stubSynth) Render(left, right []float32) {
	for i := range left {
		left[i] = 0
		right[i] = 0
	}
}
func (s *stubSynth) Name() string { return "stub" }

func newTestModel(t *testing.T) (*Model, *audio.Engine, *stubSynth) {
	t.Helper()

	synth := &stubSynth{}
	eng := audio.NewEngine(synth, 64)

	sc, err := score.Load("canon")
	if err != nil {
		t.Fatalf("加载内置曲目失败: %v", err)
	}

	return New(eng, 60, sc, "test"), eng, synth
}

// drain 消费事件队列，让断言能看到合成器收到的调用。
func drain(eng *audio.Engine) {
	eng.Stream(make([][2]float64, 8))
}

func keyMsg(s string) tea.KeyMsg {
	switch s {
	case "ctrl+a":
		return tea.KeyMsg{Type: tea.KeyCtrlA}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func press(t *testing.T, m *Model, s string) tea.Cmd {
	t.Helper()
	_, cmd := m.Update(keyMsg(s))
	return cmd
}

func TestPressWhiteKeyPlaysNote(t *testing.T) {
	m, eng, synth := newTestModel(t)

	press(t, m, "a")
	drain(eng)

	if len(synth.noteOn) != 1 || synth.noteOn[0] != 60 {
		t.Fatalf("按 a 应当触发 C4(60)，实际: %v", synth.noteOn)
	}
	if !strings.Contains(m.last, "C4") {
		t.Errorf("最近音符显示不对: %q", m.last)
	}
	if _, ok := m.pressed[60]; !ok {
		t.Error("按下的键应当进入按下状态")
	}
}

func TestPressBlackKey(t *testing.T) {
	m, eng, synth := newTestModel(t)

	press(t, m, "w") // C#4 = 61
	drain(eng)

	if len(synth.noteOn) != 1 || synth.noteOn[0] != 61 {
		t.Fatalf("按 w 应当触发 C#4(61)，实际: %v", synth.noteOn)
	}
}

func TestModifiersChangeHoldDuration(t *testing.T) {
	cases := []struct {
		key  string
		want string
	}{
		{"a", "时值 0.90s"},
		{"A", "时值 4.00s"},
		{"ctrl+a", "时值 0.25s"},
	}

	for _, c := range cases {
		m, _, _ := newTestModel(t)
		press(t, m, c.key)
		if !strings.Contains(m.last, c.want) {
			t.Errorf("按 %q 后期望包含 %q，实际: %q", c.key, c.want, m.last)
		}
	}
}

func TestOctaveShift(t *testing.T) {
	m, eng, synth := newTestModel(t)

	press(t, m, "x") // 上移一个八度
	if m.base != 72 {
		t.Fatalf("基准音应为 72，实际 %d", m.base)
	}

	press(t, m, "a")
	drain(eng)
	if len(synth.noteOn) != 1 || synth.noteOn[0] != 72 {
		t.Fatalf("上移八度后按 a 应触发 C5(72)，实际: %v", synth.noteOn)
	}

	press(t, m, "z")
	if m.base != 60 {
		t.Fatalf("下移后基准音应为 60，实际 %d", m.base)
	}
}

func TestOctaveShiftClamped(t *testing.T) {
	m, _, _ := newTestModel(t)

	for i := 0; i < 20; i++ {
		press(t, m, "z")
	}
	if m.base != minBase {
		t.Errorf("基准音应被限制在 %d，实际 %d", minBase, m.base)
	}

	for i := 0; i < 20; i++ {
		press(t, m, "x")
	}
	if m.base != maxBase {
		t.Errorf("基准音应被限制在 %d，实际 %d", maxBase, m.base)
	}
}

func TestOctaveShiftClearsPressed(t *testing.T) {
	m, _, _ := newTestModel(t)

	press(t, m, "a")
	if len(m.pressed) == 0 {
		t.Fatal("应当有按下状态")
	}

	press(t, m, "x")
	if len(m.pressed) != 0 {
		t.Errorf("移八度应当清空按下状态，实际 %d 个", len(m.pressed))
	}
}

func TestNonNoteKeyIgnored(t *testing.T) {
	m, eng, synth := newTestModel(t)

	press(t, m, "1")
	press(t, m, "tab")
	drain(eng)

	if len(synth.noteOn) != 0 {
		t.Fatalf("非音符键不应发声，实际: %v", synth.noteOn)
	}
}

func TestQuitKeys(t *testing.T) {
	for _, key := range []string{"q", "esc", "ctrl+c"} {
		m, _, _ := newTestModel(t)
		cmd := press(t, m, key)
		if cmd == nil {
			t.Fatalf("按 %q 应当返回退出命令", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("按 %q 应当产生 QuitMsg", key)
		}
	}
}

func TestPruneExpiresPressed(t *testing.T) {
	m, _, _ := newTestModel(t)

	press(t, m, "a")
	if len(m.pressed) == 0 {
		t.Fatal("应当有按下状态")
	}

	m.Update(tickMsg(time.Now().Add(time.Hour)))
	if len(m.pressed) != 0 {
		t.Errorf("过期后应当清空按下状态，实际 %d 个", len(m.pressed))
	}
}

func TestViewContainsKeyboard(t *testing.T) {
	m, _, _ := newTestModel(t)

	view := m.View()
	for _, want := range []string{"终端钢琴", "C4", "F5", "Z / X 移八度"} {
		if !strings.Contains(view, want) {
			t.Errorf("界面应包含 %q", want)
		}
	}
}
