// Package ui 提供基于 Bubble Tea 的终端钢琴界面。
package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"music/internal/audio"
	"music/internal/keys"
	"music/internal/score"
)

const (
	// tickInterval 是界面刷新周期，约 30fps。
	tickInterval = 33 * time.Millisecond

	cellW  = 5 // 白键单元格宽度
	blackW = 3 // 黑键单元格宽度

	// 终端拿不到松键事件，时值由按下时的修饰键决定。
	holdNormal   = 900 * time.Millisecond
	holdSustain  = 4 * time.Second
	holdStaccato = 250 * time.Millisecond

	velNormal   = 96
	velSustain  = 104
	velStaccato = 72

	minBase = 24 // C1
	maxBase = 84 // C6
)

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(tickInterval, func(t time.Time) tea.Msg { return tickMsg(t) })
}

var (
	titleStyle = lipgloss.NewStyle().Bold(true)
	mutedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))

	whiteStyle = lipgloss.NewStyle().Width(cellW).Align(lipgloss.Center).
			Background(lipgloss.Color("255")).Foreground(lipgloss.Color("236"))
	blackStyle = lipgloss.NewStyle().Width(blackW).Align(lipgloss.Center).
			Background(lipgloss.Color("238")).Foreground(lipgloss.Color("255"))
	pressedWhiteStyle = whiteStyle.
				Background(lipgloss.Color("203")).Foreground(lipgloss.Color("255"))
	pressedBlackStyle = blackStyle.
				Background(lipgloss.Color("203")).Foreground(lipgloss.Color("255"))

	nameStyle = lipgloss.NewStyle().Width(cellW).Align(lipgloss.Center).
			Foreground(lipgloss.Color("245"))
)

// Model 是自由演奏模式的界面状态。
type Model struct {
	eng  *audio.Engine
	sc   *score.Score
	note string

	base    int
	pressed map[int]time.Time
	last    string

	width  int
	height int
}

// New 创建界面模型。base 是基准 MIDI 音高（60 = C4）。
func New(eng *audio.Engine, base int, sc *score.Score, note string) *Model {
	if base < minBase {
		base = minBase
	}
	if base > maxBase {
		base = maxBase
	}
	return &Model{
		eng:     eng,
		sc:      sc,
		note:    note,
		base:    base,
		pressed: make(map[int]time.Time),
	}
}

// Init 实现 tea.Model。
func (m *Model) Init() tea.Cmd { return tick() }

// Update 实现 tea.Model。
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tickMsg:
		m.prune(time.Time(msg))
		return m, tick()

	case tea.KeyMsg:
		return m.handleKey(msg.String())
	}
	return m, nil
}

func (m *Model) handleKey(s string) (tea.Model, tea.Cmd) {
	switch s {
	case "ctrl+c", "esc", "q":
		m.eng.AllNotesOff(false)
		return m, tea.Quit
	case "z":
		m.shiftOctave(-1)
		return m, nil
	case "x":
		m.shiftOctave(1)
		return m, nil
	}

	r, mod, ok := keys.Parse(s)
	if !ok {
		return m, nil
	}

	offset, _ := keys.Offset(r)
	midi := m.base + offset

	hold, vel := holdAndVelocity(mod)
	m.eng.PlayNote(midi, vel, hold)
	m.pressed[midi] = time.Now().Add(hold)
	m.last = fmt.Sprintf("%s · 力度 %d · 时值 %.2fs", keys.NoteName(midi), vel, hold.Seconds())

	return m, nil
}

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

func (m *Model) shiftOctave(dir int) {
	base := m.base + 12*dir
	if base < minBase || base > maxBase {
		return
	}
	m.base = base
	m.eng.AllNotesOff(false)
	m.pressed = make(map[int]time.Time)
}

func (m *Model) prune(now time.Time) {
	for k, until := range m.pressed {
		if now.After(until) {
			delete(m.pressed, k)
		}
	}
}

// View 实现 tea.Model。
func (m *Model) View() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render("终端钢琴 · 自由演奏"))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render(fmt.Sprintf("基准音 %s · 音色 %s",
		keys.NoteName(m.base), m.eng.Name())))
	b.WriteString("\n")

	if m.sc != nil {
		b.WriteString(mutedStyle.Render(fmt.Sprintf("内置曲目 %s · %d 声部 · %d 音符 · ♩= %d · %s",
			m.sc.Title, len(m.sc.Tracks), m.sc.NoteCount(), m.sc.BPM, m.sc.Time)))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(m.keyboardView())
	b.WriteString("\n")

	if m.last != "" {
		b.WriteString("最近 " + m.last)
	} else {
		b.WriteString(mutedStyle.Render("按 A S D F G H J K L ; ' 弹白键，W E T Y U O P 弹黑键"))
	}
	b.WriteString("\n")

	b.WriteString(mutedStyle.Render("Z / X 移八度 · Shift 延音 · Ctrl 短促音 · Q 或 Esc 退出"))

	return b.String()
}

// keyboardView 渲染三行键盘：黑键行、白键行、音名行。
func (m *Model) keyboardView() string {
	n := len(keys.WhiteKeys)
	total := n * cellW

	// 黑键行：黑键居中骑在两个白键的交界处。
	var blackParts []string
	cursor := 0
	for i := 0; i < n; i++ {
		r, ok := keys.BlackAfter[i]
		if !ok {
			continue
		}
		start := (i+1)*cellW - blackW/2
		if start < cursor {
			start = cursor
		}
		if start > cursor {
			blackParts = append(blackParts, strings.Repeat(" ", start-cursor))
		}

		offset, _ := keys.Offset(r)
		style := blackStyle
		if _, pressed := m.pressed[m.base+offset]; pressed {
			style = pressedBlackStyle
		}
		blackParts = append(blackParts, style.Render(string(r)))
		cursor = start + blackW
	}
	if cursor < total {
		blackParts = append(blackParts, strings.Repeat(" ", total-cursor))
	}

	var whiteParts, nameParts []string
	for _, r := range keys.WhiteKeys {
		offset, _ := keys.Offset(r)
		midi := m.base + offset

		style := whiteStyle
		if _, pressed := m.pressed[midi]; pressed {
			style = pressedWhiteStyle
		}
		whiteParts = append(whiteParts, style.Render(string(r)))
		nameParts = append(nameParts, nameStyle.Render(keys.NoteName(midi)))
	}

	return strings.Join([]string{
		strings.Join(blackParts, ""),
		strings.Join(whiteParts, ""),
		strings.Join(nameParts, ""),
	}, "\n")
}
