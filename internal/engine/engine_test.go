package engine

import (
	"math"
	"testing"
	"time"

	"music/internal/score"
)

// fakeSink 记录引擎发出的发声调用。
type fakeSink struct {
	on     []int
	off    []int
	allOff int
}

func (f *fakeSink) NoteOn(key, vel int)        { f.on = append(f.on, key) }
func (f *fakeSink) NoteOff(key int)            { f.off = append(f.off, key) }
func (f *fakeSink) AllNotesOff(immediate bool) { f.allOff++ }

// testScore 构造单声部测试乐谱：BPM 60，即 1 秒 = 480 tick。
func testScore(notes ...score.Note) *score.Score {
	return &score.Score{
		Title: "test",
		BPM:   60,
		Time:  "4/4",
		Tracks: []score.Track{
			{Name: "右手", Hand: "right", Notes: notes},
		},
	}
}

func threeNotes() *score.Score {
	return testScore(
		score.Note{T: 480, D: 480, P: 60, V: 80},
		score.Note{T: 960, D: 480, P: 62, V: 80},
		score.Note{T: 1440, D: 480, P: 64, V: 80},
	)
}

func advanceTo(e *Engine, ticks float64) {
	need := (ticks - e.Pos()) / e.TicksPerSecond()
	if need <= 0 {
		return
	}
	e.Advance(time.Duration(need * float64(time.Second)))
}

func newEngine(t *testing.T, sc *score.Score, modes ...Mode) (*Engine, *fakeSink) {
	t.Helper()

	sink := &fakeSink{}
	e := New(sc, sink, 60)
	if len(modes) > 0 {
		e.SetModes(modes)
	}
	return e, sink
}

func TestParseTimeSignature(t *testing.T) {
	cases := []struct {
		in    string
		beats int
		ticks float64
	}{
		{"4/4", 4, 480},
		{"3/4", 3, 480},
		{"6/8", 6, 240},
		{"", 4, 480},
		{"abc", 4, 480},
	}

	for _, c := range cases {
		beats, ticks := parseTimeSignature(c.in)
		if beats != c.beats || ticks != c.ticks {
			t.Errorf("parseTimeSignature(%q) = (%d, %v), 期望 (%d, %v)", c.in, beats, ticks, c.beats, c.ticks)
		}
	}
}

func TestAdvanceMovesPosition(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	e.Advance(time.Second)
	if got := e.Pos(); math.Abs(got-480) > 0.01 {
		t.Fatalf("1 秒后位置应为 480，实际 %v", got)
	}
}

func TestTempoScalesSpeed(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.SetTempo(0.5)
	e.Play()

	e.Advance(time.Second)
	if got := e.Pos(); math.Abs(got-240) > 0.01 {
		t.Fatalf("半速 1 秒后位置应为 240，实际 %v", got)
	}
}

func TestTempoClamped(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)

	e.SetTempo(0.1)
	if e.Tempo() != MinTempo {
		t.Errorf("应被限制到 %v，实际 %v", MinTempo, e.Tempo())
	}

	e.SetTempo(9)
	if e.Tempo() != MaxTempo {
		t.Errorf("应被限制到 %v，实际 %v", MaxTempo, e.Tempo())
	}
}

func TestAutoTrackPlaysNotes(t *testing.T) {
	e, sink := newEngine(t, threeNotes(), ModeAuto)
	e.Play()

	advanceTo(e, 500)
	if len(sink.on) != 1 || sink.on[0] != 60 {
		t.Fatalf("应当发出第一个音符，实际: %v", sink.on)
	}

	advanceTo(e, 1000)
	if len(sink.on) != 2 || sink.on[1] != 62 {
		t.Fatalf("应当发出第二个音符，实际: %v", sink.on)
	}

	advanceTo(e, 1000)
	if len(sink.off) != 1 || sink.off[0] != 60 {
		t.Fatalf("第一个音符应当释音，实际: %v", sink.off)
	}
}

func TestMuteTrackIsSilent(t *testing.T) {
	e, sink := newEngine(t, threeNotes(), ModeMute)
	e.Play()

	advanceTo(e, 1500)
	if len(sink.on) != 0 {
		t.Fatalf("静音声部不应发声，实际: %v", sink.on)
	}
}

func TestHumanTrackDoesNotAutoPlay(t *testing.T) {
	e, sink := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	advanceTo(e, 500)
	if len(sink.on) != 0 {
		t.Fatalf("跟弹声部不应自动发声，实际: %v", sink.on)
	}
}

func TestPressPerfect(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	advanceTo(e, 480)
	judge, delta := e.Press(60)

	if judge != JudgePerfect {
		t.Fatalf("准点按下应为 Perfect，实际 %v", judge)
	}
	if math.Abs(delta) > 0.001 {
		t.Errorf("偏差应接近 0，实际 %v", delta)
	}
	if s := e.Stats(); s.Perfect != 1 || s.Combo != 1 {
		t.Errorf("统计不对: %+v", s)
	}
}

func TestPressGreat(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	// 晚 0.1 秒：超过 Perfect 窗口但在 Great 窗口内。
	advanceTo(e, 480+48)
	judge, delta := e.Press(60)

	if judge != JudgeGreat {
		t.Fatalf("偏差 0.1 秒应为 Great，实际 %v", judge)
	}
	if delta <= PerfectWindow || delta > GreatWindow {
		t.Errorf("偏差应在 (%v, %v]，实际 %v", PerfectWindow, GreatWindow, delta)
	}
}

func TestPressTooEarlyIsWrong(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	// 早 0.2 秒：超出 Great 窗口。
	advanceTo(e, 480-96)
	judge, _ := e.Press(60)

	if judge != JudgeNone {
		t.Fatalf("过早按下不应命中，实际 %v", judge)
	}
	if e.Stats().Wrong != 1 {
		t.Errorf("应记为按错: %+v", e.Stats())
	}
}

func TestPressWrongKey(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	advanceTo(e, 480)
	judge, _ := e.Press(61)

	if judge != JudgeNone {
		t.Fatalf("按错音不应命中，实际 %v", judge)
	}
}

func TestMissWhenNotPlayed(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	advanceTo(e, 480+120) // 超过漏弹窗口
	if s := e.Stats(); s.Miss != 1 {
		t.Fatalf("应当记一次漏弹: %+v", s)
	}

	events := e.DrainEvents()
	if len(events) != 1 || events[0].Judge != JudgeMiss {
		t.Fatalf("应当产生 Miss 事件: %+v", events)
	}
}

func TestComboResetsOnMiss(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	advanceTo(e, 480)
	e.Press(60)
	advanceTo(e, 960)
	e.Press(62)

	if s := e.Stats(); s.Combo != 2 || s.MaxCombo != 2 {
		t.Fatalf("连击应为 2: %+v", s)
	}

	advanceTo(e, 1440+120) // 第三个音符漏弹
	s := e.Stats()
	if s.Combo != 0 {
		t.Errorf("漏弹后连击应清零: %+v", s)
	}
	if s.MaxCombo != 2 {
		t.Errorf("最大连击应保留: %+v", s)
	}
}

func TestAccuracy(t *testing.T) {
	var s Stats
	if s.Accuracy() != 0 {
		t.Error("没有判定时准确率应为 0")
	}

	s.Perfect, s.Great, s.Miss = 7, 2, 1
	if got := s.Accuracy(); math.Abs(got-90) > 0.001 {
		t.Errorf("准确率应为 90，实际 %v", got)
	}
}

func TestWaitModeHoldsAtNote(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.SetWait(true)
	e.Play()

	advanceTo(e, 900) // 远超第一个音符
	if got := e.Pos(); math.Abs(got-480) > 0.01 {
		t.Fatalf("等弹模式应停在 480，实际 %v", got)
	}
	if !e.Waiting() {
		t.Fatal("应当处于等待状态")
	}
	if s := e.Stats(); s.Miss != 0 {
		t.Errorf("等弹模式不应产生漏弹: %+v", s)
	}

	judge, _ := e.Press(60)
	if judge != JudgePerfect {
		t.Fatalf("弹对后应判定 Perfect，实际 %v", judge)
	}
	if e.Waiting() {
		t.Error("弹对后应当继续前进")
	}

	advanceTo(e, 600)
	if got := e.Pos(); got <= 480 {
		t.Errorf("应当继续前进，当前 %v", got)
	}
}

func TestWaitModeIgnoresWrongKey(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.SetWait(true)
	e.Play()

	advanceTo(e, 900)
	if judge, _ := e.Press(61); judge != JudgeNone {
		t.Fatalf("按错音不应命中，实际 %v", judge)
	}
	if !e.Waiting() {
		t.Error("按错音后仍应等待")
	}
}

func TestLoopRewinds(t *testing.T) {
	sc := testScore(
		score.Note{T: 0, D: 480, P: 60, V: 80},
		score.Note{T: 1920, D: 480, P: 62, V: 80},
	)
	e, _ := newEngine(t, sc, ModeAuto)
	e.SetLoop(0, 0) // 循环第 1 小节（0..1920 tick）
	e.Play()

	advanceTo(e, 1900)
	if _, _, ok := e.Loop(); !ok {
		t.Fatal("循环应当已设置")
	}

	advanceTo(e, 2000)
	if got := e.Pos(); got > 200 {
		t.Fatalf("应当回到循环起点附近，实际 %v", got)
	}
}

func TestSetLoopClears(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.SetLoop(0, 1)
	if _, _, ok := e.Loop(); !ok {
		t.Fatal("应当已设置循环")
	}

	e.ClearLoop()
	if _, _, ok := e.Loop(); ok {
		t.Error("应当已清除循环")
	}
}

func TestSetLoopIgnoresInvalid(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)

	e.SetLoop(2, 1) // 终点早于起点
	if _, _, ok := e.Loop(); ok {
		t.Error("非法区间不应生效")
	}

	e.SetLoop(-1, 0)
	if _, _, ok := e.Loop(); ok {
		t.Error("负数起点不应生效")
	}

	e.SetLoop(100, 200) // 超出全曲
	if _, _, ok := e.Loop(); ok {
		t.Error("超出全曲的区间不应生效")
	}
}

func TestTransposeFitsHumanRange(t *testing.T) {
	// 跟弹音符 64..78，超出基准 60 的键盘范围（60..77）。
	sc := testScore(
		score.Note{T: 0, D: 480, P: 64, V: 80},
		score.Note{T: 480, D: 480, P: 78, V: 80},
	)
	e, _ := newEngine(t, sc, ModeHuman)

	if e.Transpose() != -1 {
		t.Fatalf("应当移调 -1，实际 %d", e.Transpose())
	}
	if e.OutOfRange() != 0 {
		t.Errorf("移调后不应有超出音域的音符，实际 %d", e.OutOfRange())
	}

	e.Play()
	advanceTo(e, 0)
	if judge, _ := e.Press(63); judge != JudgePerfect {
		t.Errorf("应当按移调后的音高判定，实际 %v", judge)
	}
}

func TestTransposeZeroWhenFits(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	if e.Transpose() != 0 {
		t.Errorf("音域合适时不应移调，实际 %d", e.Transpose())
	}
}

func TestTransposeCannotFitWideRange(t *testing.T) {
	sc := testScore(
		score.Note{T: 0, D: 480, P: 50, V: 80},
		score.Note{T: 480, D: 480, P: 78, V: 80},
	)
	e, _ := newEngine(t, sc, ModeHuman)

	if e.Transpose() != 0 {
		t.Errorf("跨度超过键盘范围时不应移调，实际 %d", e.Transpose())
	}
	if e.OutOfRange() == 0 {
		t.Error("应当报告有音符超出音域")
	}
}

func TestVisibleReturnsUpcomingNotes(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	notes := e.Visible(time.Second) // 视野 1 秒 = 480 tick
	if len(notes) != 1 {
		t.Fatalf("视野内应只有 1 个音符，实际 %d", len(notes))
	}
	if notes[0].Key != 60 || !notes[0].InRange {
		t.Errorf("音符内容不对: %+v", notes[0])
	}
}

func TestVisibleMarksHitAndMissed(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	advanceTo(e, 480)
	e.Press(60)
	notes := e.Visible(time.Second)
	if len(notes) == 0 || !notes[0].Hit {
		t.Fatalf("命中的音符应被标记: %+v", notes)
	}
}

func TestTargets(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	targets := e.Targets()
	if len(targets) != 1 || targets[0] != 60 {
		t.Fatalf("目标应为 60，实际 %v", targets)
	}

	advanceTo(e, 480)
	e.Press(60)

	targets = e.Targets()
	if len(targets) != 1 || targets[0] != 62 {
		t.Fatalf("下一个目标应为 62，实际 %v", targets)
	}
}

func TestFinishedAtEnd(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeAuto)
	e.Play()

	advanceTo(e, 5000)
	if !e.Finished() {
		t.Fatal("应当已播完")
	}
	if e.Playing() {
		t.Error("播完后不应仍在播放")
	}
}

func TestRestartClearsProgress(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	advanceTo(e, 480)
	e.Press(60)
	e.Restart()

	if e.Pos() != 0 || e.Playing() || e.Finished() {
		t.Errorf("重置后状态不对: pos=%v playing=%v finished=%v", e.Pos(), e.Playing(), e.Finished())
	}
	if s := e.Stats(); s.Perfect != 0 || s.Combo != 0 {
		t.Errorf("重置后统计应清空: %+v", s)
	}
}

func TestSetModesLengthMismatch(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.SetModes([]Mode{ModeAuto, ModeHuman}) // 声部数不匹配

	if modes := e.Modes(); len(modes) != 1 || modes[0] != ModeHuman {
		t.Errorf("长度不匹配时不应修改模式: %v", modes)
	}
}

func TestBarAndBeat(t *testing.T) {
	e, _ := newEngine(t, threeNotes(), ModeHuman)
	e.Play()

	advanceTo(e, 480)
	if e.Bar() != 0 || e.Beat() != 1 {
		t.Errorf("第 1 小节第 2 拍: bar=%d beat=%d", e.Bar(), e.Beat())
	}

	advanceTo(e, 1920+480)
	if e.Bar() != 1 {
		t.Errorf("应进入第 2 小节，实际 %d", e.Bar())
	}
}

func TestModeString(t *testing.T) {
	if ModeAuto.String() != "自动" || ModeMute.String() != "静音" || ModeHuman.String() != "跟弹" {
		t.Error("模式名不对")
	}
}
