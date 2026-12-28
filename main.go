// 终端钢琴：弹奏、练习、演奏、创作。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/faiface/beep"
	"github.com/faiface/beep/speaker"

	"music/internal/audio"
	"music/internal/score"
	"music/internal/ui"
)

const sampleRate = 44100

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func run() error {
	soundFont := flag.String("soundfont", "",
		"SoundFont (.sf2) 音色文件路径；留空则自动查找，找不到时自动下载安装")
	noDownload := flag.Bool("no-download", false,
		"找不到 .sf2 时不自动下载，直接使用内置加法合成")
	octave := flag.Int("octave", 0, "初始八度偏移（0 = C4）")
	scoreName := flag.String("score", "canon", "启动时加载的内置曲目")
	listScores := flag.Bool("list-scores", false, "列出内置曲目并退出")
	flag.Parse()

	if *listScores {
		return printScores()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	synth, note, err := audio.NewSynth(ctx, audio.Options{
		Explicit:      *soundFont,
		AllowDownload: !*noDownload,
		Log:           os.Stderr,
	}, sampleRate)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, note)

	engine := audio.NewEngine(synth, 512)

	sr := beep.SampleRate(sampleRate)
	if err := speaker.Init(sr, sr.N(time.Second/40)); err != nil {
		return fmt.Errorf("初始化音频输出失败: %w", err)
	}
	defer speaker.Close()
	speaker.Play(engine)

	sc, err := score.Load(*scoreName)
	if err != nil {
		return err
	}

	model := ui.New(engine, 60+12**octave, sc, note)
	if _, err := tea.NewProgram(model, tea.WithAltScreen()).Run(); err != nil {
		return fmt.Errorf("界面运行失败: %w", err)
	}
	return nil
}

func printScores() error {
	names := score.Builtin()
	if len(names) == 0 {
		fmt.Println("没有内置曲目")
		return nil
	}

	for _, name := range names {
		sc, err := score.Load(name)
		if err != nil {
			fmt.Printf("%-16s 加载失败: %v\n", name, err)
			continue
		}
		fmt.Printf("%-16s %s · %d 声部 · %d 音符 · ♩= %d · %s\n",
			name, sc.Title, len(sc.Tracks), sc.NoteCount(), sc.BPM, sc.Time)
	}
	return nil
}
