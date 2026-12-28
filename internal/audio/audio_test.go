package audio

import (
	"math"
	"testing"
	"time"
)

func peakOf(buf []float32) float32 {
	var peak float32
	for _, v := range buf {
		if a := float32(math.Abs(float64(v))); a > peak {
			peak = a
		}
	}
	return peak
}

func TestAdditiveSynthRendersNote(t *testing.T) {
	s := NewAdditiveSynth(44100)
	s.NoteOn(60, 100)

	left := make([]float32, 4410)
	right := make([]float32, 4410)
	s.Render(left, right)

	if peakOf(left) == 0 {
		t.Fatal("左声道没有输出")
	}
	if peakOf(right) == 0 {
		t.Fatal("右声道没有输出")
	}
	if peakOf(left) > 1.5 {
		t.Fatalf("输出幅度异常: %f", peakOf(left))
	}
}

func TestAdditiveSynthSilentWhenIdle(t *testing.T) {
	s := NewAdditiveSynth(44100)

	left := make([]float32, 1024)
	right := make([]float32, 1024)
	s.Render(left, right)

	if peakOf(left) != 0 || peakOf(right) != 0 {
		t.Fatal("没有音符时应当静音")
	}
}

func TestAdditiveSynthNoteOffDecays(t *testing.T) {
	s := NewAdditiveSynth(44100)
	s.NoteOn(60, 100)

	left := make([]float32, 4410)
	right := make([]float32, 4410)
	s.Render(left, right)
	s.NoteOff(60)

	// 释音后渲染 2 秒，尾部应当基本静音。
	for i := 0; i < 20; i++ {
		s.Render(left, right)
	}
	if peak := peakOf(left); peak > 1e-3 {
		t.Fatalf("释音后仍有明显输出: %f", peak)
	}
}

func TestAdditiveSynthPolyphony(t *testing.T) {
	s := NewAdditiveSynth(44100)
	s.NoteOn(60, 90)
	s.NoteOn(64, 90)
	s.NoteOn(67, 90)

	left := make([]float32, 4410)
	right := make([]float32, 4410)
	s.Render(left, right)

	active := 0
	for i := range s.voices {
		if s.voices[i].active {
			active++
		}
	}
	if active != 3 {
		t.Fatalf("期望 3 个活动声部，实际 %d", active)
	}
}

func TestAdditiveSynthVelocityZeroIsNoteOff(t *testing.T) {
	s := NewAdditiveSynth(44100)
	s.NoteOn(60, 100)
	s.NoteOn(60, 0)

	left := make([]float32, 4410)
	right := make([]float32, 4410)
	for i := 0; i < 20; i++ {
		s.Render(left, right)
	}
	if peak := peakOf(left); peak > 1e-3 {
		t.Fatalf("力度 0 应当等价于释音，仍有输出: %f", peak)
	}
}

// fakeSynth 记录收到的调用，用于验证事件队列。
type fakeSynth struct {
	noteOn  []int
	noteOff []int
	sustain bool
	allOff  int
	renders int
}

func (f *fakeSynth) NoteOn(key, velocity int)   { f.noteOn = append(f.noteOn, key) }
func (f *fakeSynth) NoteOff(key int)            { f.noteOff = append(f.noteOff, key) }
func (f *fakeSynth) SetSustain(on bool)         { f.sustain = on }
func (f *fakeSynth) AllNotesOff(immediate bool) { f.allOff++ }
func (f *fakeSynth) Render(left, right []float32) {
	f.renders++
	for i := range left {
		left[i] = 0.25
		right[i] = 0.25
	}
}
func (f *fakeSynth) Name() string { return "fake" }

func TestEngineDrainsEventsOnStream(t *testing.T) {
	fake := &fakeSynth{}
	e := NewEngine(fake, 16)

	e.NoteOn(60, 100)
	e.NoteOff(60)
	e.SetSustain(true)
	e.AllNotesOff(false)

	samples := make([][2]float64, 64)
	n, ok := e.Stream(samples)
	if !ok || n != len(samples) {
		t.Fatalf("Stream 返回 n=%d ok=%v", n, ok)
	}

	if len(fake.noteOn) != 1 || fake.noteOn[0] != 60 {
		t.Fatalf("NoteOn 事件未正确投递: %v", fake.noteOn)
	}
	if len(fake.noteOff) != 1 || fake.noteOff[0] != 60 {
		t.Fatalf("NoteOff 事件未正确投递: %v", fake.noteOff)
	}
	if !fake.sustain {
		t.Fatal("延音事件未正确投递")
	}
	if fake.allOff != 1 {
		t.Fatalf("AllNotesOff 事件未正确投递: %d", fake.allOff)
	}
	if samples[0][0] != 0.25 {
		t.Fatalf("渲染结果未写入 samples: %v", samples[0])
	}
}

func TestEnginePlayNoteAutoRelease(t *testing.T) {
	fake := &fakeSynth{}
	e := NewEngine(fake, 16)

	e.PlayNote(60, 100, 20*time.Millisecond)
	time.Sleep(60 * time.Millisecond)

	samples := make([][2]float64, 8)
	e.Stream(samples)

	if len(fake.noteOn) != 1 {
		t.Fatalf("期望 1 次 NoteOn，实际 %d", len(fake.noteOn))
	}
	if len(fake.noteOff) != 1 {
		t.Fatalf("期望自动释音 1 次，实际 %d", len(fake.noteOff))
	}
}

func TestEnginePlayNoteRetriggerCancelsOldTimer(t *testing.T) {
	fake := &fakeSynth{}
	e := NewEngine(fake, 16)

	// 同一个音高连续触发两次：第一次的定时器不应掐断第二个音。
	e.PlayNote(60, 100, 20*time.Millisecond)
	e.PlayNote(60, 100, 400*time.Millisecond)
	time.Sleep(60 * time.Millisecond)

	samples := make([][2]float64, 8)
	e.Stream(samples)

	if len(fake.noteOff) != 0 {
		t.Fatalf("旧的释音定时器不应触发，实际释音 %d 次", len(fake.noteOff))
	}
}

func TestEngineName(t *testing.T) {
	e := NewEngine(&fakeSynth{}, 8)
	if e.Name() != "fake" {
		t.Fatalf("引擎名不对: %s", e.Name())
	}
}
