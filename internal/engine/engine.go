// Package engine 实现时间引擎：权威时钟、乐谱游标、声部模式、判定与统计。
//
// 设计原则：引擎是唯一的时间来源。渲染层每帧调用 Advance 推进时间，
// 再读取状态绘制；判定、漏弹、自动声部发声都由引擎决定。
package engine

import (
	"math"
	"strconv"
	"strings"
	"time"

	"music/internal/score"
)

// 判定窗口（秒）。
const (
	PerfectWindow = 0.07
	GreatWindow   = 0.15
	MissWindow    = 0.22
)

// KeyboardSpan 是键盘可弹奏的半音跨度：基准音起 0..17。
const KeyboardSpan = 17

// 速度倍率范围。
const (
	MinTempo = 0.5
	MaxTempo = 1.5
)

// Mode 是声部模式。
type Mode int

const (
	// ModeAuto 自动演奏。
	ModeAuto Mode = iota
	// ModeMute 静音。
	ModeMute
	// ModeHuman 跟弹（由用户弹奏并判定）。
	ModeHuman
)

// String 返回模式名。
func (m Mode) String() string {
	switch m {
	case ModeAuto:
		return "自动"
	case ModeMute:
		return "静音"
	case ModeHuman:
		return "跟弹"
	default:
		return "未知"
	}
}

// Judge 是判定结果。
type Judge int

const (
	// JudgeNone 没有匹配到音符。
	JudgeNone Judge = iota
	// JudgePerfect 精准命中。
	JudgePerfect
	// JudgeGreat 命中。
	JudgeGreat
	// JudgeMiss 漏弹。
	JudgeMiss
)

// String 返回判定名。
func (j Judge) String() string {
	switch j {
	case JudgePerfect:
		return "Perfect"
	case JudgeGreat:
		return "Great"
	case JudgeMiss:
		return "Miss"
	default:
		return ""
	}
}

// Sink 是引擎输出声音的接口（由 audio.Engine 实现）。
type Sink interface {
	NoteOn(key, vel int)
	NoteOff(key int)
	AllNotesOff(immediate bool)
}

// Stats 是练习统计。
type Stats struct {
	Perfect  int
	Great    int
	Miss     int
	Wrong    int // 按了不匹配的键
	Combo    int
	MaxCombo int
}

// Judged 返回已被判定的音符数。
func (s Stats) Judged() int { return s.Perfect + s.Great + s.Miss }

// Accuracy 返回命中率（0–100），没有判定时为 0。
func (s Stats) Accuracy() float64 {
	j := s.Judged()
	if j == 0 {
		return 0
	}
	return float64(s.Perfect+s.Great) / float64(j) * 100
}

// NoteView 是瀑布流渲染所需的音符快照。
type NoteView struct {
	Track   int
	Mode    Mode
	Key     int     // 移调后的 MIDI 音高
	T       float64 // 起始 tick
	D       float64 // 时值 tick
	Hit     bool
	Missed  bool
	InRange bool // 是否落在键盘可弹奏范围内
}

// Event 是引擎产生的一次判定事件，供界面反馈使用。
type Event struct {
	Judge Judge
	Delta float64 // 实际偏差（秒），负数表示提前
	Key   int
}

type activeNote struct {
	key int
	end float64
}

type trackState struct {
	def    score.Track
	mode   Mode
	notes  []score.Note
	hit    []bool
	missed []bool
	cursor int // 第一个尚未判定（未命中、未漏弹）的音符
	auto   int // 下一个待自动发声的音符
	active []activeNote
}

// Engine 是时间引擎。
type Engine struct {
	score *score.Score
	sink  Sink

	base      int
	transpose int

	tempo    float64
	pos      float64
	playing  bool
	finished bool

	wait    bool
	waiting bool

	loopStart float64
	loopEnd   float64

	beatsPerBar int
	beatTicks   float64
	length      float64

	tracks []*trackState
	stats  Stats
	events []Event
}

// New 创建引擎。base 是键盘基准音（60 = C4）。
func New(sc *score.Score, sink Sink, base int) *Engine {
	if base < 0 {
		base = 60
	}

	beats, beatTicks := parseTimeSignature(sc.Time)

	e := &Engine{
		score:       sc,
		sink:        sink,
		base:        base,
		tempo:       1,
		beatsPerBar: beats,
		beatTicks:   beatTicks,
		length:      float64(sc.LengthTicks()),
	}

	for _, tr := range sc.Tracks {
		notes := append([]score.Note(nil), tr.Notes...)
		sortNotes(notes)
		e.tracks = append(e.tracks, &trackState{
			def:    tr,
			notes:  notes,
			hit:    make([]bool, len(notes)),
			missed: make([]bool, len(notes)),
		})
	}

	return e
}

func sortNotes(notes []score.Note) {
	// 乐谱通常已有序；这里做一次稳定的插入排序，保证按起始 tick 升序。
	for i := 1; i < len(notes); i++ {
		n := notes[i]
		j := i - 1
		for j >= 0 && notes[j].T > n.T {
			notes[j+1] = notes[j]
			j--
		}
		notes[j+1] = n
	}
}

// parseTimeSignature 解析拍号，返回每小节拍数与每拍 tick 数。
func parseTimeSignature(s string) (int, float64) {
	parts := strings.Split(strings.TrimSpace(s), "/")
	if len(parts) != 2 {
		return 4, float64(score.TicksPerQuarter)
	}

	beats, err1 := strconv.Atoi(parts[0])
	denom, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || beats <= 0 || denom <= 0 {
		return 4, float64(score.TicksPerQuarter)
	}

	return beats, float64(score.TicksPerQuarter) * 4 / float64(denom)
}

// SetModes 设置各声部模式，长度必须等于声部数。切换配置会重置进度。
func (e *Engine) SetModes(modes []Mode) {
	if len(modes) != len(e.tracks) {
		return
	}
	for i, m := range modes {
		e.tracks[i].mode = m
	}
	e.transpose = e.computeTranspose()
	e.Restart()
}

// Modes 返回各声部当前模式。
func (e *Engine) Modes() []Mode {
	modes := make([]Mode, len(e.tracks))
	for i, ts := range e.tracks {
		modes[i] = ts.mode
	}
	return modes
}

// TrackNames 返回各声部名称。
func (e *Engine) TrackNames() []string {
	names := make([]string, len(e.tracks))
	for i, ts := range e.tracks {
		names[i] = ts.def.Name
	}
	return names
}

// computeTranspose 计算让所有跟弹声部落入键盘音域所需的最小移调量。
func (e *Engine) computeTranspose() int {
	lo, hi := math.MaxInt, math.MinInt
	found := false

	for _, ts := range e.tracks {
		if ts.mode != ModeHuman {
			continue
		}
		for _, n := range ts.notes {
			found = true
			if n.P < lo {
				lo = n.P
			}
			if n.P > hi {
				hi = n.P
			}
		}
	}
	if !found {
		return 0
	}
	if hi-lo > KeyboardSpan {
		// 跨度超过键盘可弹奏范围，无法通过移调解决。
		return 0
	}

	loShift := e.base - lo                // 移调量下限
	hiShift := e.base + KeyboardSpan - hi // 移调量上限
	if loShift > hiShift {
		return 0
	}

	switch {
	case loShift <= 0 && 0 <= hiShift:
		return 0
	case loShift > 0:
		return loShift
	default:
		return hiShift
	}
}

// Transpose 返回当前移调量（半音）。
func (e *Engine) Transpose() int { return e.transpose }

// OutOfRange 返回跟弹声部中落在键盘音域之外的音符数。
func (e *Engine) OutOfRange() int {
	count := 0
	for _, ts := range e.tracks {
		if ts.mode != ModeHuman {
			continue
		}
		for _, n := range ts.notes {
			if !e.inRange(n.P) {
				count++
			}
		}
	}
	return count
}

func (e *Engine) inRange(pitch int) bool {
	k := pitch + e.transpose
	return k >= e.base && k <= e.base+KeyboardSpan
}

// Base 返回键盘基准音。
func (e *Engine) Base() int { return e.base }

// TicksPerSecond 返回当前速度下的每秒 tick 数。
func (e *Engine) TicksPerSecond() float64 {
	if e.score.BPM <= 0 {
		return 0
	}
	return float64(e.score.BPM) / 60 * float64(score.TicksPerQuarter) * e.tempo
}

// Tempo 返回速度倍率。
func (e *Engine) Tempo() float64 { return e.tempo }

// SetTempo 设置速度倍率，超出范围会被截断。
func (e *Engine) SetTempo(f float64) {
	if f < MinTempo {
		f = MinTempo
	}
	if f > MaxTempo {
		f = MaxTempo
	}
	e.tempo = f
}

// Pos 返回当前位置（tick）。
func (e *Engine) Pos() float64 { return e.pos }

// Length 返回全曲长度（tick）。
func (e *Engine) Length() float64 { return e.length }

// Playing 返回是否正在播放。
func (e *Engine) Playing() bool { return e.playing }

// Finished 返回是否已播完。
func (e *Engine) Finished() bool { return e.finished }

// Wait 返回是否开启了等弹模式。
func (e *Engine) Wait() bool { return e.wait }

// SetWait 开关等弹模式。
func (e *Engine) SetWait(on bool) {
	e.wait = on
	if !on {
		e.waiting = false
	}
}

// Waiting 返回是否正停在某个音符上等待用户弹奏。
func (e *Engine) Waiting() bool { return e.waiting }

// Play 开始播放。
func (e *Engine) Play() {
	if e.finished {
		e.Restart()
	}
	e.playing = true
}

// Pause 暂停。
func (e *Engine) Pause() { e.playing = false }

// Toggle 在播放与暂停间切换。
func (e *Engine) Toggle() {
	if e.playing {
		e.Pause()
		return
	}
	e.Play()
}

// Restart 回到开头并清空统计。
func (e *Engine) Restart() {
	e.releaseAll()
	e.resetFrom(0)
	e.pos = 0
	e.stats = Stats{}
	e.events = nil
	e.playing = false
	e.finished = false
	e.waiting = false
}

func (e *Engine) releaseAll() {
	if e.sink != nil {
		e.sink.AllNotesOff(false)
	}
	for _, ts := range e.tracks {
		ts.active = nil
	}
}

// resetFrom 把判定状态重置到指定位置之后的音符。
func (e *Engine) resetFrom(tick float64) {
	for _, ts := range e.tracks {
		for i := range ts.notes {
			ts.hit[i] = false
			ts.missed[i] = false
		}
		ts.cursor = 0
		for ts.cursor < len(ts.notes) && float64(ts.notes[ts.cursor].T) < tick {
			ts.cursor++
		}
		ts.auto = ts.cursor
		ts.active = nil
	}
}

// SetLoop 设置小节循环区间（包含两端小节，小节从 0 开始）。
// 参数非法（负数、终点早于起点、区间超出全曲）时忽略。
func (e *Engine) SetLoop(startBar, endBar int) {
	if startBar < 0 || endBar < startBar {
		return
	}

	start := float64(startBar) * e.barTicks()
	end := float64(endBar+1) * e.barTicks()
	if end > e.length {
		end = e.length
	}
	if start >= end {
		return
	}

	e.loopStart, e.loopEnd = start, end
}

// ClearLoop 清除小节循环。
func (e *Engine) ClearLoop() { e.loopStart, e.loopEnd = 0, 0 }

// Loop 返回循环区间（起始小节、结束小节），未设置时 ok 为 false。
func (e *Engine) Loop() (int, int, bool) {
	if e.loopEnd <= 0 {
		return 0, 0, false
	}
	return int(e.loopStart / e.barTicks()), int(e.loopEnd/e.barTicks()) - 1, true
}

func (e *Engine) barTicks() float64 { return e.beatTicks * float64(e.beatsPerBar) }

// BarTicks 返回每小节 tick 数。
func (e *Engine) BarTicks() float64 { return e.barTicks() }

// BeatsPerBar 返回每小节拍数。
func (e *Engine) BeatsPerBar() int { return e.beatsPerBar }

// Bar 返回当前所在小节（从 0 开始）。
func (e *Engine) Bar() int {
	bt := e.barTicks()
	if bt <= 0 {
		return 0
	}
	return int(e.pos / bt)
}

// Bars 返回总小节数。
func (e *Engine) Bars() int {
	bt := e.barTicks()
	if bt <= 0 || e.length <= 0 {
		return 0
	}
	return int(math.Ceil(e.length / bt))
}

// Beat 返回当前拍（从 0 开始）以及是否处于拍点附近（供节拍器闪烁）。
func (e *Engine) Beat() int {
	if e.beatTicks <= 0 {
		return 0
	}
	return int(e.pos/e.beatTicks) % e.beatsPerBar
}

// Stats 返回当前统计。
func (e *Engine) Stats() Stats { return e.stats }

// DrainEvents 取走并清空累积的判定事件。
func (e *Engine) DrainEvents() []Event {
	if len(e.events) == 0 {
		return nil
	}
	out := e.events
	e.events = nil
	return out
}

// Advance 推进时间。dt 为真实经过的时间。
func (e *Engine) Advance(dt time.Duration) {
	if !e.playing || e.finished || dt <= 0 {
		return
	}

	next := e.pos + dt.Seconds()*e.TicksPerSecond()

	// 等弹模式：停在下一个待弹音符上，直到用户弹对。
	if e.wait {
		if t, ok := e.nextHumanTick(); ok && next >= t {
			next = t
			e.waiting = true
		} else {
			e.waiting = false
		}
	}

	// 小节循环。
	if e.loopEnd > 0 && next >= e.loopEnd {
		e.releaseAll()
		e.resetFrom(e.loopStart)
		next = e.loopStart
		e.waiting = false
	}

	e.pos = next
	e.scheduleAuto()
	e.judgeMisses()

	if e.pos >= e.length {
		e.pos = e.length
		e.playing = false
		e.finished = true
		e.releaseAll()
	}
}

func (e *Engine) nextHumanTick() (float64, bool) {
	best := math.Inf(1)
	found := false
	for _, ts := range e.tracks {
		if ts.mode != ModeHuman || ts.cursor >= len(ts.notes) {
			continue
		}
		t := float64(ts.notes[ts.cursor].T)
		if t < best {
			best = t
			found = true
		}
	}
	return best, found
}

func (e *Engine) scheduleAuto() {
	for _, ts := range e.tracks {
		if ts.mode != ModeAuto {
			continue
		}

		for ts.auto < len(ts.notes) && float64(ts.notes[ts.auto].T) <= e.pos {
			n := ts.notes[ts.auto]
			key := n.P + e.transpose
			if e.sink != nil {
				e.sink.NoteOn(key, n.V)
			}
			ts.active = append(ts.active, activeNote{key: key, end: float64(n.T + n.D)})
			ts.auto++
		}

		if len(ts.active) == 0 {
			continue
		}
		kept := ts.active[:0]
		for _, a := range ts.active {
			if e.pos >= a.end {
				if e.sink != nil {
					e.sink.NoteOff(a.key)
				}
				continue
			}
			kept = append(kept, a)
		}
		ts.active = kept
	}
}

func (e *Engine) windowTicks(sec float64) float64 {
	return sec * e.TicksPerSecond()
}

func (e *Engine) judgeMisses() {
	missTicks := e.windowTicks(MissWindow)

	for _, ts := range e.tracks {
		if ts.mode != ModeHuman {
			continue
		}
		for ts.cursor < len(ts.notes) {
			i := ts.cursor
			if ts.hit[i] || ts.missed[i] {
				ts.cursor++
				continue
			}
			if e.pos > float64(ts.notes[i].T)+missTicks {
				ts.missed[i] = true
				e.stats.Miss++
				e.stats.Combo = 0
				e.events = append(e.events, Event{Judge: JudgeMiss, Key: ts.notes[i].P + e.transpose})
				ts.cursor++
				continue
			}
			break
		}
	}
}

// Press 处理用户按下的一个键，返回判定结果与时间偏差（秒）。
func (e *Engine) Press(key int) (Judge, float64) {
	greatTicks := e.windowTicks(GreatWindow)

	var (
		bestTrack *trackState
		bestIndex = -1
		bestDelta = math.Inf(1)
	)

	for _, ts := range e.tracks {
		if ts.mode != ModeHuman {
			continue
		}
		for i := ts.cursor; i < len(ts.notes); i++ {
			if ts.hit[i] || ts.missed[i] {
				continue
			}
			n := ts.notes[i]
			if float64(n.T) > e.pos+greatTicks {
				break // 之后的音符更远，不必再看
			}
			if n.P+e.transpose != key {
				continue
			}
			d := e.pos - float64(n.T)
			if math.Abs(d) > greatTicks {
				continue
			}
			if math.Abs(d) < math.Abs(bestDelta) {
				bestTrack, bestIndex, bestDelta = ts, i, d
			}
		}
	}

	if bestTrack == nil {
		e.stats.Wrong++
		return JudgeNone, 0
	}

	bestTrack.hit[bestIndex] = true
	delta := bestDelta / e.TicksPerSecond()

	judge := JudgeGreat
	if math.Abs(delta) <= PerfectWindow {
		judge = JudgePerfect
	}

	if judge == JudgePerfect {
		e.stats.Perfect++
	} else {
		e.stats.Great++
	}
	e.stats.Combo++
	if e.stats.Combo > e.stats.MaxCombo {
		e.stats.MaxCombo = e.stats.Combo
	}

	e.events = append(e.events, Event{Judge: judge, Delta: delta, Key: key})

	e.advanceCursor(bestTrack)

	// 等弹模式下，这一拍的音符都弹完后继续前进。
	if e.waiting {
		if t, ok := e.nextHumanTick(); !ok || t > e.pos {
			e.waiting = false
		}
	}

	return judge, delta
}

func (e *Engine) advanceCursor(ts *trackState) {
	for ts.cursor < len(ts.notes) && (ts.hit[ts.cursor] || ts.missed[ts.cursor]) {
		ts.cursor++
	}
}

// Targets 返回下一个待弹音符的音高（移调后），用于在键盘上高亮目标键。
func (e *Engine) Targets() []int {
	var keys []int
	seen := map[int]bool{}

	for _, ts := range e.tracks {
		if ts.mode != ModeHuman || ts.cursor >= len(ts.notes) {
			continue
		}
		key := ts.notes[ts.cursor].P + e.transpose
		if !e.inRange(ts.notes[ts.cursor].P) || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return keys
}

// Visible 返回瀑布流需要显示的音符：已进入视野且尚未完全过去。
func (e *Engine) Visible(lookahead time.Duration) []NoteView {
	span := lookahead.Seconds() * e.TicksPerSecond()
	if span <= 0 {
		return nil
	}

	var out []NoteView
	for ti, ts := range e.tracks {
		for i, n := range ts.notes {
			start := float64(n.T)
			end := start + float64(n.D)
			if start > e.pos+span || end < e.pos {
				continue
			}
			out = append(out, NoteView{
				Track:   ti,
				Mode:    ts.mode,
				Key:     n.P + e.transpose,
				T:       start,
				D:       float64(n.D),
				Hit:     ts.hit[i],
				Missed:  ts.missed[i],
				InRange: e.inRange(n.P),
			})
		}
	}
	return out
}
