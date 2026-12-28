package audio

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sinshu/go-meltysynth/meltysynth"
)

// SoundFontSynth 用 go-meltysynth 驱动 SoundFont 音色。
//
// go-meltysynth 没有内置音色，必须加载 .sf2 文件；
// 它也不是线程安全的，所以只能通过 Engine 的事件队列在音频线程里调用。
type SoundFontSynth struct {
	path string
	sf   *meltysynth.SoundFont
	syn  *meltysynth.Synthesizer
}

// LoadSoundFont 从文件加载 SoundFont 并创建合成器。
func LoadSoundFont(path string, sampleRate int32) (*SoundFontSynth, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开 SoundFont 失败: %w", err)
	}
	defer f.Close()

	sf, err := meltysynth.NewSoundFont(f)
	if err != nil {
		return nil, fmt.Errorf("解析 SoundFont 失败: %w", err)
	}

	settings := meltysynth.NewSynthesizerSettings(sampleRate)
	settings.MaximumPolyphony = 64
	settings.EnableReverbAndChorus = true

	syn, err := meltysynth.NewSynthesizer(sf, settings)
	if err != nil {
		return nil, fmt.Errorf("初始化合成器失败: %w", err)
	}

	return &SoundFontSynth{path: path, sf: sf, syn: syn}, nil
}

// NoteOn 触发一个音（通道 0）。
func (s *SoundFontSynth) NoteOn(key, velocity int) {
	s.syn.NoteOn(0, int32(key), int32(velocity))
}

// NoteOff 释音（通道 0）。
func (s *SoundFontSynth) NoteOff(key int) { s.syn.NoteOff(0, int32(key)) }

// SetSustain 通过 CC 0x40（Hold Pedal）切换延音踏板。
func (s *SoundFontSynth) SetSustain(on bool) {
	value := int32(0)
	if on {
		value = 127
	}
	s.syn.ProcessMidiMessage(0, 0xB0, 0x40, value)
}

// AllNotesOff 释掉所有音。
func (s *SoundFontSynth) AllNotesOff(immediate bool) { s.syn.NoteOffAll(immediate) }

// Render 渲染音频。
func (s *SoundFontSynth) Render(left, right []float32) { s.syn.Render(left, right) }

// Name 返回引擎名（含文件名）。
func (s *SoundFontSynth) Name() string {
	return "SoundFont · " + filepath.Base(s.path)
}

// soundFontCandidates 返回按优先级排列的候选 .sf2 路径。
func soundFontCandidates(explicit string) []string {
	var candidates []string

	if explicit != "" {
		candidates = append(candidates, explicit)
	}
	if env := os.Getenv("PIANO_SF2"); env != "" {
		candidates = append(candidates, env)
	}

	candidates = append(candidates,
		"/usr/share/sounds/sf2/TimGM6mb.sf2",
		"/usr/share/sounds/sf2/FluidR3_GM.sf2",
		"/usr/share/soundfonts/TimGM6mb.sf2",
		"/usr/local/share/soundfonts/TimGM6mb.sf2",
		"/Applications/MuseScore.app/Contents/Resources/sound/TimGM6mb.sf2",
		"/Applications/MuseScore 3.app/Contents/Resources/sound/TimGM6mb.sf2",
	)

	if path, err := UserSoundFontPath(); err == nil {
		candidates = append(candidates, path)
	}

	return candidates
}

// FindSoundFont 按优先级查找可用的 .sf2 文件，找不到返回空串。
//
// 查找顺序：显式参数 → 环境变量 PIANO_SF2 → 常见系统路径 → 用户配置目录。
func FindSoundFont(explicit string) string {
	for _, candidate := range soundFontCandidates(explicit) {
		if candidate == "" {
			continue
		}
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	return ""
}

// Options 控制合成器的选择方式。
type Options struct {
	// Explicit 是显式指定的 .sf2 路径；非空时不做自动查找与下载，加载失败直接报错。
	Explicit string
	// AllowDownload 表示找不到音色时是否允许自动下载安装。
	AllowDownload bool
	// Log 用于输出查找与下载进度；nil 表示不输出。
	Log io.Writer
}

// NewSynth 选择并创建合成器。
//
// 顺序：显式路径 → 已存在的 .sf2 → 自动下载安装 → 回退到内置加法合成。
// 任何一步失败都不会让程序起不来：除了显式路径加载失败会报错之外，
// 其余情况都会回退到内置加法合成，并在返回值 note 里说明原因。
func NewSynth(ctx context.Context, opts Options, sampleRate int32) (Synth, string, error) {
	if opts.Explicit != "" {
		synth, err := LoadSoundFont(opts.Explicit, sampleRate)
		if err != nil {
			return nil, "", err
		}
		return synth, "已加载 " + opts.Explicit, nil
	}

	path := FindSoundFont("")
	if path != "" {
		synth, err := LoadSoundFont(path, sampleRate)
		if err == nil {
			return synth, "已加载 " + path, nil
		}
		if !opts.AllowDownload {
			return NewAdditiveSynth(sampleRate),
				fmt.Sprintf("加载 %s 失败（%v），已回退到内置加法合成", path, err), nil
		}
		if opts.Log != nil {
			fmt.Fprintf(opts.Log, "加载 %s 失败（%v），尝试重新下载音色\n", path, err)
		}
	} else if !opts.AllowDownload {
		return NewAdditiveSynth(sampleRate),
			"未找到 .sf2，使用内置加法合成（可用 --soundfont 或 PIANO_SF2 指定音色文件）", nil
	} else if opts.Log != nil {
		fmt.Fprintln(opts.Log, "未找到 .sf2，正在自动下载安装音色（约 5MB）…")
	}

	if opts.AllowDownload {
		installed, err := InstallSoundFont(ctx, opts.Log)
		if err == nil {
			synth, loadErr := LoadSoundFont(installed, sampleRate)
			if loadErr == nil {
				return synth, "已自动安装并加载 " + installed, nil
			}
			return NewAdditiveSynth(sampleRate),
				fmt.Sprintf("音色已安装到 %s 但加载失败（%v），已回退到内置加法合成", installed, loadErr), nil
		}
		return NewAdditiveSynth(sampleRate),
			fmt.Sprintf("%v，已回退到内置加法合成", err), nil
	}

	return NewAdditiveSynth(sampleRate), "使用内置加法合成", nil
}
