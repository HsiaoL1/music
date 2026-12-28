// Package ui 提供基于 Bubble Tea 的终端钢琴界面。
package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"music/internal/audio"
	"music/internal/score"
)

// tickInterval 是界面刷新周期，约 30fps。
const tickInterval = 33 * time.Millisecond

type mode int

const (
	modeFreePlay mode = iota
	modePractice
)

type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(tickInterval, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Model 是应用根模型，负责模式切换与全局按键。
type Model struct {
	eng  *audio.Engine
	sc   *score.Score
	note string

	width, height int
	now           time.Time

	mode mode
	free *freePlay
	prac *practice
}

// New 创建应用模型。base 是自由演奏的基准 MIDI 音高（60 = C4）。
func New(eng *audio.Engine, base int, sc *score.Score, note string) *Model {
	return &Model{
		eng:  eng,
		sc:   sc,
		note: note,
		free: newFreePlay(eng, base, sc, note),
		prac: newPractice(eng, sc),
	}
}

// Init 实现 tea.Model。
func (m *Model) Init() tea.Cmd { return tick() }

// Update 实现 tea.Model。
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.prac.setSize(msg.Height)
		return m, nil

	case tickMsg:
		m.now = time.Time(msg)
		switch m.mode {
		case modeFreePlay:
			m.free.tick(m.now)
		case modePractice:
			m.prac.tick(m.now)
		}
		return m, tick()

	case tea.KeyMsg:
		m.now = time.Now()
		s := msg.String()

		if s == "ctrl+c" || s == "q" {
			m.eng.AllNotesOff(false)
			return m, tea.Quit
		}

		switch m.mode {
		case modeFreePlay:
			if s == "tab" {
				m.free.leave()
				m.prac.enter()
				m.mode = modePractice
				return m, nil
			}
			return m, m.free.update(msg)

		case modePractice:
			if s == "esc" {
				m.prac.leave()
				m.mode = modeFreePlay
				return m, nil
			}
			return m, m.prac.update(msg)
		}
	}
	return m, nil
}

// View 实现 tea.Model。
func (m *Model) View() string {
	switch m.mode {
	case modePractice:
		return m.prac.view(m.now)
	default:
		return m.free.view()
	}
}
