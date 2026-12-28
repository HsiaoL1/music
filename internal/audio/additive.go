package audio

import (
	"math"
	"math/rand"
)

const (
	tableBits = 11
	tableSize = 1 << tableBits
	tableMask = tableSize - 1

	maxVoices = 48
	harmonics = 12
)

// voice 是一个正在发声的声部。
type voice struct {
	active   bool
	key      int
	released bool

	// 两个读指针（微失谐的双弦）
	phase1, phase2 float64
	inc1, inc2     float64

	gain float32

	// 双段衰减包络
	envFast, envSlow float32
	kFast, kSlow     float32

	// 释音
	rel   float32
	kRel  float32
	kSus  float32
	panL  float32
	panR  float32
	lp    float32
	lpK   float32
	noise float32
	nDec  float32
	nLP   float32
}

// AdditiveSynth 是内置的加法合成器，作为找不到 SoundFont 时的回退引擎。
//
// 设计要点：
//   - 12 个谐波预计算成一张波表，运行时每个声部每采样只查两次表
//   - 双段指数衰减（快起音 + 慢余音），音越高衰减越快
//   - 起音带一小段击弦噪声
//   - 两个读指针相差约 2.8 音分，产生自然的拍频
//   - 力度同时影响音量与亮度（一阶低通截止）
//   - 按音高做轻微声像分布，获得立体声宽度
type AdditiveSynth struct {
	sampleRate float64
	table      []float32
	voices     [maxVoices]voice
	sustain    bool
	rng        *rand.Rand
}

// NewAdditiveSynth 创建加法合成器。sampleRate 必须为正。
func NewAdditiveSynth(sampleRate int32) *AdditiveSynth {
	return &AdditiveSynth{
		sampleRate: float64(sampleRate),
		table:      buildTable(),
		rng:        rand.New(rand.NewSource(1)),
	}
}

// buildTable 生成一个周期的谐波叠加波表，并归一化到峰值 1。
func buildTable() []float32 {
	table := make([]float32, tableSize)

	var peak float64
	for i := 0; i < tableSize; i++ {
		x := 2 * math.Pi * float64(i) / float64(tableSize)
		var s float64
		for n := 1; n <= harmonics; n++ {
			s += math.Sin(float64(n)*x) / math.Pow(float64(n), 1.15)
		}
		table[i] = float32(s)
		if math.Abs(s) > peak {
			peak = math.Abs(s)
		}
	}
	for i := range table {
		table[i] = float32(float64(table[i]) / peak)
	}
	return table
}

// midiToFreq 把 MIDI 音高换算成频率（A4 = 440Hz）。
func midiToFreq(key int) float64 {
	return 440 * math.Pow(2, float64(key-69)/12)
}

func (s *AdditiveSynth) readTable(phase float64) float32 {
	idx := phase * tableSize
	i0 := int(idx)
	frac := float32(idx - float64(i0))
	i0 &= tableMask
	i1 := (i0 + 1) & tableMask
	return s.table[i0] + (s.table[i1]-s.table[i0])*frac
}

// allocVoice 找一个空闲声部；同音高已存在则复用；全满时偷最安静的那个。
func (s *AdditiveSynth) allocVoice(key int) *voice {
	for i := range s.voices {
		if s.voices[i].active && s.voices[i].key == key {
			return &s.voices[i]
		}
	}
	for i := range s.voices {
		if !s.voices[i].active {
			return &s.voices[i]
		}
	}
	quietest := &s.voices[0]
	for i := range s.voices {
		if s.voices[i].envSlow < quietest.envSlow {
			quietest = &s.voices[i]
		}
	}
	return quietest
}

// NoteOn 触发一个音。
func (s *AdditiveSynth) NoteOn(key, velocity int) {
	if velocity <= 0 {
		s.NoteOff(key)
		return
	}
	if velocity > 127 {
		velocity = 127
	}

	v := s.allocVoice(key)
	freq := midiToFreq(key)

	vel := float32(velocity) / 127

	v.active = true
	v.key = key
	v.released = false
	v.phase1 = 0
	v.phase2 = 0.25
	v.inc1 = freq / s.sampleRate
	v.inc2 = v.inc1 * 1.0016 // 约 2.8 音分失谐

	v.gain = vel * vel * 0.32

	// 音越高衰减越快
	scale := math.Pow(2, -float64(key-60)/28)
	v.envFast = 1
	v.envSlow = 1
	v.kFast = float32(math.Exp(-1 / (s.sampleRate * 0.18 * scale)))
	v.kSlow = float32(math.Exp(-1 / (s.sampleRate * 2.6 * scale)))

	v.rel = 1
	v.kRel = float32(math.Exp(-1 / (s.sampleRate * 0.12)))
	v.kSus = float32(math.Exp(-1 / (s.sampleRate * 1.2)))

	// 力度越大越亮：一阶低通截止随力度升高
	cutoff := 1200 + 10000*float64(vel)
	v.lpK = float32(1 - math.Exp(-2*math.Pi*cutoff/s.sampleRate))
	v.lp = 0

	// 按音高做轻微声像分布
	pan := float64(key-60) / 48
	if pan > 0.4 {
		pan = 0.4
	} else if pan < -0.4 {
		pan = -0.4
	}
	angle := (pan + 1) * math.Pi / 4
	v.panL = float32(math.Cos(angle))
	v.panR = float32(math.Sin(angle))

	// 击弦噪声
	v.noise = 0.10 * vel
	v.nDec = float32(math.Exp(-1 / (s.sampleRate * 0.008)))
	v.nLP = 0
}

// NoteOff 释音。
func (s *AdditiveSynth) NoteOff(key int) {
	for i := range s.voices {
		v := &s.voices[i]
		if v.active && v.key == key {
			v.released = true
			v.kRel = v.kSus
			if !s.sustain {
				v.kRel = float32(math.Exp(-1 / (s.sampleRate * 0.12)))
			}
		}
	}
}

// SetSustain 切换延音踏板：开启时释音更慢。
func (s *AdditiveSynth) SetSustain(on bool) { s.sustain = on }

// AllNotesOff 释掉所有音。
func (s *AdditiveSynth) AllNotesOff(immediate bool) {
	for i := range s.voices {
		v := &s.voices[i]
		if !v.active {
			continue
		}
		if immediate {
			v.active = false
			continue
		}
		v.released = true
		v.kRel = float32(math.Exp(-1 / (s.sampleRate * 0.12)))
	}
}

// Render 渲染音频。
func (s *AdditiveSynth) Render(left, right []float32) {
	n := len(left)
	for i := 0; i < n; i++ {
		left[i] = 0
		right[i] = 0
	}

	for vi := range s.voices {
		v := &s.voices[vi]
		if !v.active {
			continue
		}
		for i := 0; i < n; i++ {
			s1 := s.readTable(v.phase1)
			s2 := s.readTable(v.phase2)

			v.phase1 += v.inc1
			if v.phase1 >= 1 {
				v.phase1 -= 1
			}
			v.phase2 += v.inc2
			if v.phase2 >= 1 {
				v.phase2 -= 1
			}

			x := (s1 + s2) * 0.5

			if v.noise > 1e-4 {
				ns := float32(s.rng.Float64()*2 - 1)
				v.nLP += 0.35 * (ns - v.nLP)
				x += v.nLP * v.noise
				v.noise *= v.nDec
			}

			v.lp += v.lpK * (x - v.lp)

			env := 0.6*v.envFast + 0.4*v.envSlow
			v.envFast *= v.kFast
			v.envSlow *= v.kSlow

			out := v.lp * v.gain * env * v.rel

			left[i] += out * v.panL
			right[i] += out * v.panR

			if v.released {
				v.rel *= v.kRel
				if v.rel < 1e-4 {
					v.active = false
					break
				}
			}
		}
	}
}

// Name 返回引擎名。
func (s *AdditiveSynth) Name() string { return "内置加法合成" }
