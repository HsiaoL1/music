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

func newTestApp(t *testing.T) (*Model, *audio.Engine, *stubSynth) {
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
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func press(t *testing.T, m *Model, s string) tea.Cmd {
	t.Helper()
	_, cmd := m.Update(keyMsg(s))
	return cmd
}

func TestStartsInFreePlay(t *testing.T) {
	m, _, _ := newTestApp(t)

	if m.mode != modeFreePlay {
		t.Fatal("应当从自由演奏模式启动")
	}
	if !strings.Contains(m.View(), "自由演奏") {
		t.Error("界面应显示自由演奏")
	}
}

func TestTabSwitchesToPractice(t *testing.T) {
	m, _, _ := newTestApp(t)

	press(t, m, "tab")
	if m.mode != modePractice {
		t.Fatal("Tab 应当切到练习模式")
	}
	if !strings.Contains(m.View(), "跟弹练习") {
		t.Error("界面应显示跟弹练习")
	}
}

func TestEscReturnsToFreePlay(t *testing.T) {
	m, _, _ := newTestApp(t)

	press(t, m, "tab")
	press(t, m, "esc")

	if m.mode != modeFreePlay {
		t.Fatal("Esc 应当回到自由演奏")
	}
}

func TestQuitKeys(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		m, _, _ := newTestApp(t)
		cmd := press(t, m, key)
		if cmd == nil {
			t.Fatalf("按 %q 应当返回退出命令", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("按 %q 应当产生 QuitMsg", key)
		}
	}
}

func TestWindowSizeSetsRows(t *testing.T) {
	m, _, _ := newTestApp(t)

	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if m.prac.rows <= defaultRows {
		t.Errorf("终端较高时瀑布流应更多行，实际 %d", m.prac.rows)
	}

	m.Update(tea.WindowSizeMsg{Width: 80, Height: 10})
	if m.prac.rows != minRows {
		t.Errorf("终端较矮时应限制为 %d 行，实际 %d", minRows, m.prac.rows)
	}
}

func TestTickReturnsNextTick(t *testing.T) {
	m, _, _ := newTestApp(t)

	_, cmd := m.Update(tickMsg(time.Now()))
	if cmd == nil {
		t.Fatal("tick 应当返回下一次 tick 命令")
	}
}

// —— 自由演奏 ——

func TestFreePlayWhiteKey(t *testing.T) {
	m, eng, synth := newTestApp(t)

	press(t, m, "a")
	drain(eng)

	if len(synth.noteOn) != 1 || synth.noteOn[0] != 60 {
		t.Fatalf("按 a 应当触发 C4(60)，实际: %v", synth.noteOn)
	}
}

func TestFreePlayBlackKey(t *testing.T) {
	m, eng, synth := newTestApp(t)

	press(t, m, "w")
	drain(eng)

	if len(synth.noteOn) != 1 || synth.noteOn[0] != 61 {
		t.Fatalf("按 w 应当触发 C#4(61)，实际: %v", synth.noteOn)
	}
}

func TestFreePlayModifiers(t *testing.T) {
	cases := []struct {
		key  string
		want string
	}{
		{"a", "时值 0.90s"},
		{"A", "时值 4.00s"},
		{"ctrl+a", "时值 0.25s"},
	}

	for _, c := range cases {
		m, _, _ := newTestApp(t)
		press(t, m, c.key)
		if !strings.Contains(m.free.last, c.want) {
			t.Errorf("按 %q 后期望包含 %q，实际 %q", c.key, c.want, m.free.last)
		}
	}
}

func TestFreePlayOctaveShift(t *testing.T) {
	m, eng, synth := newTestApp(t)

	press(t, m, "x")
	if m.free.base != 72 {
		t.Fatalf("基准音应为 72，实际 %d", m.free.base)
	}

	press(t, m, "a")
	drain(eng)
	if len(synth.noteOn) != 1 || synth.noteOn[0] != 72 {
		t.Fatalf("上移八度后按 a 应触发 C5(72)，实际: %v", synth.noteOn)
	}
}

func TestFreePlayOctaveClamped(t *testing.T) {
	m, _, _ := newTestApp(t)

	for i := 0; i < 20; i++ {
		press(t, m, "z")
	}
	if m.free.base != minBase {
		t.Errorf("基准音应限制在 %d，实际 %d", minBase, m.free.base)
	}

	for i := 0; i < 20; i++ {
		press(t, m, "x")
	}
	if m.free.base != maxBase {
		t.Errorf("基准音应限制在 %d，实际 %d", maxBase, m.free.base)
	}
}

func TestFreePlayNonNoteKeyIgnored(t *testing.T) {
	m, eng, synth := newTestApp(t)

	press(t, m, "1")
	drain(eng)

	if len(synth.noteOn) != 0 {
		t.Fatalf("非音符键不应发声，实际: %v", synth.noteOn)
	}
}

func TestFreePlayPruneExpiresPressed(t *testing.T) {
	m, _, _ := newTestApp(t)

	press(t, m, "a")
	if len(m.free.pressed) == 0 {
		t.Fatal("应当有按下状态")
	}

	m.Update(tickMsg(time.Now().Add(time.Hour)))
	if len(m.free.pressed) != 0 {
		t.Errorf("过期后应清空按下状态，实际 %d 个", len(m.free.pressed))
	}
}

func TestFreePlayViewContainsKeyboard(t *testing.T) {
	m, _, _ := newTestApp(t)

	view := m.View()
	for _, want := range []string{"终端钢琴", "C4", "F5", "移八度"} {
		if !strings.Contains(view, want) {
			t.Errorf("界面应包含 %q", want)
		}
	}
}
