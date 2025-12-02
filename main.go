package main

import (
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/eiannone/keyboard"
	"github.com/faiface/beep"
	"github.com/faiface/beep/speaker"
	"golang.org/x/term"
)

// PianoNote generates a piano-like sound with harmonics and decay.
type PianoNote struct {
	freq       float64
	sampleRate beep.SampleRate
	phase      float64
	t          float64 // time in seconds
}

func (s *PianoNote) Stream(samples [][2]float64) (n int, ok bool) {
	// Angular frequency for the fundamental tone
	step := 2 * math.Pi * s.freq / float64(s.sampleRate)
	dt := 1.0 / float64(s.sampleRate)

	for i := range samples {
		// Mix harmonics for a richer tone
		// Fundamental (f) + 2nd Harmonic (2f) + 3rd Harmonic (3f)
		v := math.Sin(s.phase)*1.0 +
			math.Sin(s.phase*2)*0.5 +
			math.Sin(s.phase*3)*0.2

		// Normalize roughly
		v /= 1.7

		// Apply exponential decay envelope
		// Amplitude decreases as time (t) increases
		decay := math.Exp(-3.0 * s.t)
		v *= decay

		samples[i][0] = v * 0.3 // Left channel
		samples[i][1] = v * 0.3 // Right channel

		s.phase += step
		s.t += dt
	}
	return len(samples), true
}

func (s *PianoNote) Err() error {
	return nil
}

// Key layout definition
var (
	rowHigh = []rune{'q', 'w', 'e', 'r', 't', 'y', 'u', 'i'}
	rowMid  = []rune{'a', 's', 'd', 'f', 'g', 'h', 'j'}
	rowLow  = []rune{'z', 'x', 'c', 'v', 'b', 'n', 'm'}
	printMu sync.Mutex
)

func main() {
	sr := beep.SampleRate(44100)
	// Initialize speaker
	err := speaker.Init(sr, sr.N(time.Second/10))
	if err != nil {
		panic(err)
	}

	if err := keyboard.Open(); err != nil {
		panic(err)
	}
	defer keyboard.Close()

	// Frequencies for C Major scale (3 Octaves)
	notes := map[rune]float64{
		// Low Octave (C3 - B3)
		'z': 130.81, 'x': 146.83, 'c': 164.81, 'v': 174.61, 'b': 196.00, 'n': 220.00, 'm': 246.94,
		// Mid Octave (C4 - B4)
		'a': 261.63, 's': 293.66, 'd': 329.63, 'f': 349.23, 'g': 392.00, 'h': 440.00, 'j': 493.88,
		'k': 523.25, // Overlap
		// High Octave (C5 - C6)
		'q': 523.25, 'w': 587.33, 'e': 659.25, 'r': 698.46, 't': 783.99, 'y': 880.00, 'u': 987.77, 'i': 1046.50,
	}

	// Canon in C Major Melody Sequence
	canonKeys := []rune{
		'e', 't', 'y', 'e', 'w', 'q', 'j', 'a', // Phrase 1 (High/Mid)
		'd', 's', 'a', 'm', 'n', 'b', 'n', 'm', // Phrase 2 (Mid/Low)
		'a', 'm', 'n', 'b', 'v', 'c', 'v', 'b', // Phrase 3 (Low)
	}
	canonIdx := 0

	// Clear screen initially
	fmt.Print("\033[2J")

	// Initial render
	render(0, canonKeys[canonIdx])

	for {
		char, key, err := keyboard.GetKey()
		if err != nil {
			panic(err)
		}

		// Quit
		if key == keyboard.KeyEsc || char == 'Q' {
			break
		}

		freq, ok := notes[char]
		if ok {
			// Check if correct note for tutorial
			if char == canonKeys[canonIdx] {
				canonIdx++
				if canonIdx >= len(canonKeys) {
					canonIdx = 0 // Loop song
				}
			}

			// Visual feedback: Pressed
			render(char, canonKeys[canonIdx])

			// Play sound
			piano := &PianoNote{
				freq:       freq,
				sampleRate: sr,
			}
			speaker.Play(beep.Seq(beep.Take(sr.N(time.Millisecond*1500), piano), beep.Callback(func() {})))

			// Visual feedback: Released (after short delay)
			// We need to capture the current target to keep it displayed
			currentTarget := canonKeys[canonIdx]
			go func() {
				time.Sleep(100 * time.Millisecond)
				render(0, currentTarget)
			}()
		}
	}
	
	// Restore cursor and clear
	fmt.Print("\033[2J\033[H")
	fmt.Println("👋 再见！")
}

func render(activeKey rune, targetKey rune) {
	printMu.Lock()
	defer printMu.Unlock()

	width, height, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		width = 80
		height = 24
	}

	// Move cursor to top-left (Home)
	fmt.Print("\033[H")

	// Helper to draw a row centered
	drawRow := func(label string, keys []rune, keyNameOffset int) {
		var lineBuilder strings.Builder
		lineBuilder.WriteString("  ") // Margin
		for _, k := range keys {
			// Logic for styling:
			// 1. Active (Pressed): Inverse Video (White BG)
			// 2. Target (Next to press): Bold/Underline or specific color (e.g. Green FG)
			// 3. Normal
			
			if k == activeKey {
				lineBuilder.WriteString(fmt.Sprintf("\033[7m [%c] \033[0m ", k)) // Inverse
			} else if k == targetKey {
				lineBuilder.WriteString(fmt.Sprintf("\033[1;32m [%c] \033[0m ", k)) // Bold Green
			} else {
				lineBuilder.WriteString(fmt.Sprintf(" [%c]  ", k))
			}
		}
		line := lineBuilder.String()
		
		// Center the line
		// Raw length calculation is tricky with ANSI, approximating based on keys count
		rawLen := len(keys) * 6 
		padding := (width - rawLen) / 2
		if padding < 0 {
			padding = 0
		}
		
		fmt.Print(strings.Repeat(" ", padding))
		fmt.Println(line)
	}

	// Vertical centering
	topPad := (height - 20) / 2 // Increased height for tutorial text
	if topPad > 0 {
		fmt.Print(strings.Repeat("\n", topPad))
	}

	// Title
	title := "🎹 Go 终端钢琴 (C大调)"
	padTitle := (width - len(title)) / 2 
	if padTitle > 0 {
		fmt.Printf("%s%s\n\n", strings.Repeat(" ", padTitle), title)
	}

	// Instructions
	info := "按 'Esc' 或 'Shift+Q' 退出"
	padInfo := (width - len(info)) / 2
	if padInfo > 0 {
		fmt.Printf("%s%s\n\n", strings.Repeat(" ", padInfo), info)
	}

	// Draw Keyboard Rows
	fmt.Printf("%s%s\n", strings.Repeat(" ", (width-20)/2), "高音 (High C5-C6)")
	drawRow("High", rowHigh, 0)
	fmt.Println()

	fmt.Printf("%s%s\n", strings.Repeat(" ", (width-20)/2), "中音 (Mid C4-B4)")
	drawRow("Mid", rowMid, 0)
	fmt.Println()

	fmt.Printf("%s%s\n", strings.Repeat(" ", (width-20)/2), "低音 (Low C3-B3)")
	drawRow("Low", rowLow, 0)
	fmt.Println()
	
	// Tutorial Section
	fmt.Println()
	songTitle := "🎵 练习曲目: 卡农 (Canon) 🎵"
	padSong := (width - len(songTitle)) / 2
	if padSong > 0 {
		fmt.Printf("%s%s\n", strings.Repeat(" ", padSong), songTitle)
	}
	
	nextStr := fmt.Sprintf("下一个键 (Next): [ \033[1;32m%c\033[0m ]", targetKey)
	// Approx len for centering (ignoring ANSI)
	padNext := (width - 18) / 2 
	if padNext > 0 {
		fmt.Printf("%s%s\n", strings.Repeat(" ", padNext), nextStr)
	}

	// Clear to bottom of screen to avoid artifacts
	fmt.Print("\033[J")
}
