// Package score 定义乐谱数据模型与内置曲目加载。
package score

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
)

// TicksPerQuarter 是 tick 与时值的换算基准：四分音符 = 480 tick。
const TicksPerQuarter = 480

//go:embed scores/*.json
var builtin embed.FS

// Note 是一个音符。
type Note struct {
	// T 起始 tick。
	T int `json:"t"`
	// D 时值 tick。
	D int `json:"d"`
	// P MIDI 音高（60 = C4）。
	P int `json:"p"`
	// V 力度 0–127。
	V int `json:"v"`
}

// Track 是一个声部。
type Track struct {
	Name  string `json:"name"`
	Hand  string `json:"hand"`
	Notes []Note `json:"notes"`
}

// Score 是一首曲目。
type Score struct {
	Title   string  `json:"title"`
	BPM     int     `json:"bpm"`
	Time    string  `json:"time"`
	Key     string  `json:"key"`
	Comment string  `json:"comment,omitempty"`
	Tracks  []Track `json:"tracks"`
}

// Load 加载内置曲目。name 不带扩展名，例如 "canon"。
func Load(name string) (*Score, error) {
	data, err := builtin.ReadFile(path.Join("scores", name+".json"))
	if err != nil {
		return nil, fmt.Errorf("未找到内置曲目 %q: %w", name, err)
	}

	var s Score
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("解析曲目 %q 失败: %w", name, err)
	}
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("曲目 %q 数据不合法: %w", name, err)
	}
	return &s, nil
}

// Builtin 列出所有内置曲目名（按字母序）。
func Builtin() []string {
	entries, err := builtin.ReadDir("scores")
	if err != nil {
		return nil
	}

	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		names = append(names, strings.TrimSuffix(e.Name(), ".json"))
	}
	sort.Strings(names)
	return names
}

// Validate 检查乐谱数据是否合法。
func (s *Score) Validate() error {
	if strings.TrimSpace(s.Title) == "" {
		return errors.New("缺少 title")
	}
	if s.BPM <= 0 {
		return errors.New("bpm 必须为正数")
	}
	if len(s.Tracks) == 0 {
		return errors.New("至少需要一个声部")
	}

	for ti, tr := range s.Tracks {
		for ni, n := range tr.Notes {
			switch {
			case n.T < 0:
				return fmt.Errorf("声部 %d 音符 %d 的起始 tick 为负", ti, ni)
			case n.D <= 0:
				return fmt.Errorf("声部 %d 音符 %d 的时值必须为正", ti, ni)
			case n.P < 0 || n.P > 127:
				return fmt.Errorf("声部 %d 音符 %d 的音高 %d 越界（0–127）", ti, ni, n.P)
			case n.V < 0 || n.V > 127:
				return fmt.Errorf("声部 %d 音符 %d 的力度 %d 越界（0–127）", ti, ni, n.V)
			}
		}
	}
	return nil
}

// NoteCount 返回所有声部的音符总数。
func (s *Score) NoteCount() int {
	total := 0
	for _, tr := range s.Tracks {
		total += len(tr.Notes)
	}
	return total
}

// LengthTicks 返回全曲长度（tick）。
func (s *Score) LengthTicks() int {
	end := 0
	for _, tr := range s.Tracks {
		for _, n := range tr.Notes {
			if e := n.T + n.D; e > end {
				end = e
			}
		}
	}
	return end
}

// Duration 按 BPM 换算全曲时长。
func (s *Score) Duration() time.Duration {
	quarters := float64(s.LengthTicks()) / float64(TicksPerQuarter)
	seconds := quarters * 60 / float64(s.BPM)
	return time.Duration(seconds * float64(time.Second))
}
