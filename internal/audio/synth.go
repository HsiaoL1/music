// Package audio 提供钢琴发声能力：合成器抽象、事件队列与输出通道。
package audio

import (
	"sync"
	"time"
)

// Synth 是音频引擎需要的最小合成器接口。
//
// 实现者必须保证：所有方法只在同一个 goroutine（音频线程）里被调用。
// go-meltysynth 不是线程安全的，因此并发保护由 Engine 的事件队列承担，
// 而不是给合成器本身加锁。
type Synth interface {
	// NoteOn 触发一个音高。velocity 取值 0–127，0 等价于 NoteOff。
	NoteOn(key, velocity int)
	// NoteOff 释音（进入释音包络，不一定立刻静音）。
	NoteOff(key int)
	// SetSustain 切换延音踏板。
	SetSustain(on bool)
	// AllNotesOff 释掉所有音；immediate 为 true 时立即切断。
	AllNotesOff(immediate bool)
	// Render 渲染一段音频到左右声道缓冲区，两个切片长度必须相同。
	Render(left, right []float32)
	// Name 返回用于界面展示的引擎名。
	Name() string
}

type eventKind int

const (
	evNoteOn eventKind = iota
	evNoteOff
	evSustain
	evAllOff
)

type event struct {
	kind eventKind
	key  int
	vel  int
	flag bool
}

// Engine 把合成器包在事件队列后面。
//
// UI 线程只负责投递事件（post），音频线程在每次渲染前把队列里的事件
// 全部消费掉（drain），因此合成器始终只被音频线程访问。
// Engine 同时实现 beep.Streamer，可直接交给 speaker.Play。
type Engine struct {
	synth  Synth
	events chan event

	mu  sync.Mutex
	gen map[int]uint64 // 每个音高的自动释音代号

	bufL []float32
	bufR []float32
}

// NewEngine 创建引擎。queueSize 为事件队列容量，<=0 时取默认值。
func NewEngine(s Synth, queueSize int) *Engine {
	if queueSize <= 0 {
		queueSize = 512
	}
	return &Engine{
		synth:  s,
		events: make(chan event, queueSize),
		gen:    make(map[int]uint64),
	}
}

func (e *Engine) post(ev event) {
	select {
	case e.events <- ev:
	default:
		// 队列满时丢弃事件而不是阻塞 UI 线程。
	}
}

// NoteOn 触发一个音。
func (e *Engine) NoteOn(key, vel int) { e.post(event{kind: evNoteOn, key: key, vel: vel}) }

// NoteOff 释掉一个音。
func (e *Engine) NoteOff(key int) { e.post(event{kind: evNoteOff, key: key}) }

// SetSustain 切换延音踏板。
func (e *Engine) SetSustain(on bool) { e.post(event{kind: evSustain, flag: on}) }

// AllNotesOff 释掉所有音。
func (e *Engine) AllNotesOff(immediate bool) { e.post(event{kind: evAllOff, flag: immediate}) }

// PlayNote 触发一个音并在 d 之后自动释音。
//
// 终端拿不到松键事件，所以时值由调用方指定。
// 同一音高在旧音尚未释音时被再次按下，会取消旧的定时器，
// 避免新音被上一轮的定时器提前掐断。
func (e *Engine) PlayNote(key, vel int, d time.Duration) {
	e.mu.Lock()
	e.gen[key]++
	gen := e.gen[key]
	e.mu.Unlock()

	e.NoteOn(key, vel)

	time.AfterFunc(d, func() {
		e.mu.Lock()
		same := e.gen[key] == gen
		e.mu.Unlock()
		if same {
			e.NoteOff(key)
		}
	})
}

func (e *Engine) drain() {
	for {
		select {
		case ev := <-e.events:
			switch ev.kind {
			case evNoteOn:
				e.synth.NoteOn(ev.key, ev.vel)
			case evNoteOff:
				e.synth.NoteOff(ev.key)
			case evSustain:
				e.synth.SetSustain(ev.flag)
			case evAllOff:
				e.synth.AllNotesOff(ev.flag)
			}
		default:
			return
		}
	}
}

// Stream 实现 beep.Streamer：消费事件、渲染音频、写入 samples。
func (e *Engine) Stream(samples [][2]float64) (int, bool) {
	n := len(samples)
	if n == 0 {
		return 0, true
	}

	e.drain()

	if cap(e.bufL) < n {
		e.bufL = make([]float32, n)
		e.bufR = make([]float32, n)
	}
	left, right := e.bufL[:n], e.bufR[:n]

	e.synth.Render(left, right)

	for i := 0; i < n; i++ {
		samples[i][0] = float64(left[i])
		samples[i][1] = float64(right[i])
	}
	return n, true
}

// Err 实现 beep.Streamer。
func (e *Engine) Err() error { return nil }

// Name 返回底层合成器名称。
func (e *Engine) Name() string { return e.synth.Name() }
