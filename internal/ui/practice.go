package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"music/internal/audio"
	"music/internal/engine"
	"music/internal/keys"
	"music/internal/score"
)

const (
	defaultRows      = 10
	minRows          = 6
	maxRows          = 16
	lookahead        = 2500 * time.Millisecond
	feedbackDuration = 900 * time.Millisecond
)

var (
	noteHumanStyle = lipgloss.NewStyle().Background(lipgloss.Color("39"))
	noteHitStyle   = lipgloss.NewStyle().Background(lipgloss.Color("42"))
	noteMissStyle  = lipgloss.NewStyle().Background(lipgloss.Color("203"))
	noteAutoStyle  = lipgloss.NewStyle().Background(lipgloss.Color("36"))
	noteMuteStyle  = lipgloss.NewStyle().Background(lipgloss.Color("240"))
)

// practice 是跟弹练习模式。
type practice struct {
	eng   *audio.Engine
	clock *engine.Engine
	sc    *score.Score

	presets [][]engine.Mode
	preset  int

	loopStage    int // 0 未设置 · 1 已定起点 · 2 已启用
	loopStartBar int

	pressed  map[int]time.Time
	lastTick time.Time

	feedback      string
	feedbackGood  bool
	feedbackUntil time.Time

	rows int
}

func newPractice(eng *audio.Engine, sc *score.Score) *practice {
	p := &practice{
		eng:     eng,
		clock:   engine.New(sc, eng, 60),
		sc:      sc,
		pressed: make(map[int]time.Time),
		rows:    defaultRows,
	}
	p.presets = buildPresets(len(sc.Tracks))
	p.applyPreset(0)
	return p
}

// buildPresets 生成声部配置预设：每个声部单独跟弹、全部跟弹、全部自动。
func buildPresets(n int) [][]engine.Mode {
	var out [][]engine.Mode

	for i := 0; i < n; i++ {
		modes := make([]engine.Mode, n)
		for j := range modes {
			modes[j] = engine.ModeAuto
		}
		modes[i] = engine.ModeHuman
		out = append(out, modes)
	}

	allHuman := make([]engine.Mode, n)
	for j := range allHuman {
		allHuman[j] = engine.ModeHuman
	}
	out = append(out, allHuman)

	allAuto := make([]engine.Mode, n)
	for j := range allAuto {
		allAuto[j] = engine.ModeAuto
	}
	out = append(out, allAuto)

	return out
}

func (p *practice) applyPreset(i int) {
	if len(p.presets) == 0 {
		return
	}
	p.preset = ((i % len(p.presets)) + len(p.presets)) % len(p.presets)
	p.clock.SetModes(p.presets[p.preset])
	p.loopStage = 0
	p.loopStartBar = 0
	p.feedback = ""
}

func (p *practice) setSize(height int) {
	rows := height - 12
	if rows < minRows {
		rows = minRows
	}
	if rows > maxRows {
		rows = maxRows
	}
	p.rows = rows
}

// enter 进入练习模式。
func (p *practice) enter() {
	p.lastTick = time.Time{}
	p.clock.Restart()
}

// leave 离开练习模式，停止播放并释音。
func (p *practice) leave() {
	p.clock.Pause()
	p.clock.Restart()
	p.eng.AllNotesOff(false)
	p.pressed = make(map[int]time.Time)
}

func (p *practice) update(msg tea.KeyMsg) tea.Cmd {
	switch s := msg.String(); s {
	case " ":
		p.clock.Toggle()
		return nil
	case "left":
		p.clock.SetTempo(p.clock.Tempo() - 0.05)
		return nil
	case "right":
		p.clock.SetTempo(p.clock.Tempo() + 0.05)
		return nil
	case "tab":
		p.applyPreset(p.preset + 1)
		return nil
	case "w":
		p.clock.SetWait(!p.clock.Wait())
		return nil
	case "l":
		p.cycleLoop()
		return nil
	case "r":
		p.clock.Restart()
		p.clock.Play()
		return nil
	}

	r, mod, ok := keys.Parse(msg.String())
	if !ok {
		return nil
	}

	offset, _ := keys.Offset(r)
	midi := p.clock.Base() + offset

	hold, vel := holdAndVelocity(mod)
	p.eng.PlayNote(midi, vel, hold)
	p.pressed[midi] = time.Now().Add(hold)

	judge, delta := p.clock.Press(midi)
	switch judge {
	case engine.JudgePerfect, engine.JudgeGreat:
		p.setFeedback(fmt.Sprintf("%s · 偏差 %+dms", judge, int(math.Round(delta*1000))), true, time.Now())
	case engine.JudgeNone:
		p.setFeedback("按错", false, time.Now())
	}
	return nil
}

func (p *practice) cycleLoop() {
	bar := p.clock.Bar()

	switch p.loopStage {
	case 0:
		p.loopStartBar = bar
		p.loopStage = 1
	case 1:
		end := bar
		if end < p.loopStartBar {
			end = p.loopStartBar
		}
		p.clock.SetLoop(p.loopStartBar, end)
		p.loopStage = 2
	default:
		p.clock.ClearLoop()
		p.loopStage = 0
	}
}

func (p *practice) setFeedback(text string, good bool, now time.Time) {
	p.feedback = text
	p.feedbackGood = good
	p.feedbackUntil = now.Add(feedbackDuration)
}

// tick 推进时间引擎并清理过期状态。
func (p *practice) tick(now time.Time) {
	if !p.lastTick.IsZero() {
		p.clock.Advance(now.Sub(p.lastTick))
	}
	p.lastTick = now

	for _, ev := range p.clock.DrainEvents() {
		if ev.Judge == engine.JudgeMiss {
			p.setFeedback("Miss", false, now)
		}
	}

	for k, until := range p.pressed {
		if now.After(until) {
			delete(p.pressed, k)
		}
	}
}

func (p *practice) isPressed(midi int) bool {
	_, ok := p.pressed[midi]
	return ok
}

func noteStyle(n engine.NoteView) lipgloss.Style {
	switch {
	case n.Mode == engine.ModeMute:
		return noteMuteStyle
	case n.Hit:
		return noteHitStyle
	case n.Missed:
		return noteMissStyle
	case n.Mode == engine.ModeAuto:
		return noteAutoStyle
	default:
		return noteHumanStyle
	}
}

// waterfall 渲染下落音符区域。音符块与键盘共用同一套列换算，保证对齐。
func (p *practice) waterfall() string {
	c := p.clock
	rows := p.rows
	total := keyboardWidth()

	span := lookahead.Seconds() * c.TicksPerSecond()
	if span <= 0 {
		return strings.TrimRight(strings.Repeat("\n", rows), "\n")
	}

	grid := make([][]block, rows)
	pos := c.Pos()

	for _, n := range c.Visible(lookahead) {
		if !n.InRange {
			continue
		}
		whiteIndex, black, ok := keys.Locate(n.Key - c.Base())
		if !ok {
			continue
		}
		start, width := columnSpan(whiteIndex, black)
		style := noteStyle(n)

		// head 是起音边（更靠近命中线），tail 是结束边（更高）。
		head := (n.T - pos) / span * float64(rows)
		tail := (n.T + n.D - pos) / span * float64(rows)

		for k := 0; k < rows; k++ {
			if float64(k+1) <= head || float64(k) >= tail {
				continue
			}
			row := rows - 1 - k
			grid[row] = append(grid[row], block{start: start, width: width, style: style})
		}
	}

	lines := make([]string, rows)
	for r := 0; r < rows; r++ {
		lines[r] = renderBlocks(grid[r], total)
	}
	return strings.Join(lines, "\n")
}

func onOff(on bool) string {
	if on {
		return "开"
	}
	return "关"
}

func (p *practice) configLine() string {
	names := p.clock.TrackNames()
	modes := p.clock.Modes()

	parts := make([]string, 0, len(names))
	for i, name := range names {
		parts = append(parts, fmt.Sprintf("%s %s", name, modes[i]))
	}
	return strings.Join(parts, " · ")
}

func (p *practice) loopLine() string {
	if start, end, ok := p.clock.Loop(); ok {
		return fmt.Sprintf("循环 %d–%d 小节", start+1, end+1)
	}
	if p.loopStage == 1 {
		return fmt.Sprintf("循环起点 第 %d 小节（再按 L 定终点）", p.loopStartBar+1)
	}
	return "循环 关"
}

func (p *practice) beatLine() string {
	beats := p.clock.BeatsPerBar()
	if beats <= 0 {
		return ""
	}

	current := p.clock.Beat()
	var b strings.Builder
	for i := 0; i < beats; i++ {
		if i == current {
			b.WriteString("●")
		} else {
			b.WriteString("○")
		}
	}
	return b.String()
}

func (p *practice) feedbackText(now time.Time) string {
	if p.clock.Waiting() {
		return accentStyle.Render("等待弹奏…")
	}
	if now.After(p.feedbackUntil) || p.feedback == "" {
		return ""
	}
	if p.feedbackGood {
		return goodStyle.Render(p.feedback)
	}
	return badStyle.Render(p.feedback)
}

func (p *practice) view(now time.Time) string {
	c := p.clock
	var b strings.Builder

	b.WriteString(titleStyle.Render(p.sc.Title + " · 跟弹练习"))
	b.WriteString("\n")

	transpose := ""
	if c.Transpose() != 0 {
		transpose = fmt.Sprintf(" · 移调 %+d", c.Transpose())
	}
	b.WriteString(mutedStyle.Render(fmt.Sprintf("♩= %d · %s · 速度 %d%% · 小节 %d/%d%s",
		p.sc.BPM, p.sc.Time, int(math.Round(c.Tempo()*100)), c.Bar()+1, c.Bars(), transpose)))
	b.WriteString("\n")

	b.WriteString(mutedStyle.Render(fmt.Sprintf("%s · %s · 等弹 %s · %s",
		p.configLine(), p.loopLine(), onOff(c.Wait()), p.beatLine())))
	b.WriteString("\n")

	st := c.Stats()
	b.WriteString(fmt.Sprintf("命中 %d%% · 连击 ×%d · Perfect %d · Great %d · Miss %d · 按错 %d",
		int(math.Round(st.Accuracy())), st.Combo, st.Perfect, st.Great, st.Miss, st.Wrong))

	if out := c.OutOfRange(); out > 0 {
		b.WriteString(badStyle.Render(fmt.Sprintf("  ⚠ %d 个音符超出键盘音域（按 Tab 换声部）", out)))
	}
	b.WriteString("\n\n")

	b.WriteString(p.waterfall())
	b.WriteString("\n")
	b.WriteString(strings.Repeat("═", keyboardWidth()))
	if fb := p.feedbackText(now); fb != "" {
		b.WriteString("  " + fb)
	}
	b.WriteString("\n")

	targets := map[int]bool{}
	for _, k := range c.Targets() {
		targets[k] = true
	}
	b.WriteString(renderKeyboard(c.Base(), p.isPressed, func(midi int) bool { return targets[midi] }))
	b.WriteString("\n\n")

	b.WriteString(mutedStyle.Render("空格 播放/暂停 · ← → 速度 · Tab 换声部 · W 等弹 · L 循环 · R 重来 · Esc 自由演奏"))

	return b.String()
}
