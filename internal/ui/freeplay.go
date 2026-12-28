package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"music/internal/audio"
	"music/internal/keys"
	"music/internal/score"
)

// 终端拿不到松键事件，时值由按下时的修饰键决定。
const (
	holdNormal   = 900 * time.Millisecond
	holdSustain  = 4 * time.Second
	holdStaccato = 250 * time.Millisecond

	velNormal   = 96
	velSustain  = 104
	velStaccato = 72

	minBase = 24 // C1
	maxBase = 84 // C6
)

// holdAndVelocity 把修饰键映射成时值与力度。
func holdAndVelocity(mod keys.Modifier) (time.Duration, int) {
	switch mod {
	case keys.ModShift:
		return holdSustain, velSustain
	case keys.ModCtrl:
		return holdStaccato, velStaccato
	default:
		return holdNormal, velNormal
	}
}

// freePlay 是自由演奏模式。
type freePlay struct {
	eng     *audio.Engine
	sc      *score.Score
	note    string
	base    int
	pressed map[int]time.Time
	last    string
}

func newFreePlay(eng *audio.Engine, base int, sc *score.Score, note string) *freePlay {
	if base < minBase {
		base = minBase
	}
	if base > maxBase {
		base = maxBase
	}
	return &freePlay{
		eng:     eng,
		sc:      sc,
		note:    note,
		base:    base,
		pressed: make(map[int]time.Time),
	}
}

// update 处理按键，返回需要执行的命令。
func (f *freePlay) update(msg tea.KeyMsg) tea.Cmd {
	switch s := msg.String(); s {
	case "z":
		f.shiftOctave(-1)
		return nil
	case "x":
		f.shiftOctave(1)
		return nil
	default:
		r, mod, ok := keys.Parse(s)
		if !ok {
			return nil
		}

		offset, _ := keys.Offset(r)
		midi := f.base + offset

		hold, vel := holdAndVelocity(mod)
		f.eng.PlayNote(midi, vel, hold)
		f.pressed[midi] = time.Now().Add(hold)
		f.last = fmt.Sprintf("%s · 力度 %d · 时值 %.2fs", keys.NoteName(midi), vel, hold.Seconds())
		return nil
	}
}

func (f *freePlay) shiftOctave(dir int) {
	base := f.base + 12*dir
	if base < minBase || base > maxBase {
		return
	}
	f.base = base
	f.eng.AllNotesOff(false)
	f.pressed = make(map[int]time.Time)
}

// tick 清理过期的按下状态。
func (f *freePlay) tick(now time.Time) {
	for k, until := range f.pressed {
		if now.After(until) {
			delete(f.pressed, k)
		}
	}
}

func (f *freePlay) isPressed(midi int) bool {
	_, ok := f.pressed[midi]
	return ok
}

// leave 离开该模式时释掉所有音。
func (f *freePlay) leave() {
	f.eng.AllNotesOff(false)
	f.pressed = make(map[int]time.Time)
}

func (f *freePlay) view() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("终端钢琴 · 自由演奏"))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render(fmt.Sprintf("基准音 %s · 音色 %s", keys.NoteName(f.base), f.eng.Name())))
	b.WriteString("\n")

	if f.sc != nil {
		b.WriteString(mutedStyle.Render(fmt.Sprintf("内置曲目 %s · %d 声部 · %d 音符 · ♩= %d · %s",
			f.sc.Title, len(f.sc.Tracks), f.sc.NoteCount(), f.sc.BPM, f.sc.Time)))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(renderKeyboard(f.base, f.isPressed, nil))
	b.WriteString("\n")

	if f.last != "" {
		b.WriteString("最近 " + f.last)
	} else {
		b.WriteString(mutedStyle.Render("按 A S D F G H J K L ; ' 弹白键，W E T Y U O P 弹黑键"))
	}
	b.WriteString("\n")

	b.WriteString(mutedStyle.Render("Tab 跟弹练习 · Z / X 移八度 · Shift 延音 · Ctrl 短促音 · Q 退出"))

	return b.String()
}
