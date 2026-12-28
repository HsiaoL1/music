package audio

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// 自动安装的默认音色：Debian / Ubuntu 包池中的 timgm6mb-soundfont 源包。
//
// 许可证：GNU GPL v2，作者 Tim Brechbill / David Bolton。
// 音色文件只下载到用户本机，不随本仓库分发。
const (
	// DefaultSoundFontName 是自动安装后的文件名。
	DefaultSoundFontName = "soundfont.sf2"

	// soundFontEntry 是源包内 .sf2 的路径。
	soundFontEntry = "timgm6mb-soundfont_1.3/TimGM6mb.sf2"

	// soundFontSHA256 是解压后 .sf2 的 SHA-256，用于校验下载完整性。
	soundFontSHA256 = "c5378b62028c920cb11e4803327983fee2f2cdff5dc89c708e39da417e51c854"

	soundFontLicenseNote = `本文件由终端钢琴自动下载安装，来源：
  https://deb.debian.org/debian/pool/main/t/timgm6mb-soundfont/

TimGM6mb.sf2 —— 作者 Tim Brechbill / David Bolton
许可证：GNU General Public License v2（GPL-2）
`
)

// soundFontMirrors 是下载源包用的镜像列表，按顺序尝试。
var soundFontMirrors = []string{
	"https://deb.debian.org/debian/pool/main/t/timgm6mb-soundfont/timgm6mb-soundfont_1.3.orig.tar.gz",
	"https://archive.ubuntu.com/ubuntu/pool/universe/t/timgm6mb-soundfont/timgm6mb-soundfont_1.3.orig.tar.gz",
}

// UserSoundFontPath 返回自动安装音色的存放路径。
func UserSoundFontPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("无法确定用户配置目录: %w", err)
	}
	return filepath.Join(dir, "piano", DefaultSoundFontName), nil
}

// InstallSoundFont 下载并安装默认音色，返回安装后的路径。
func InstallSoundFont(ctx context.Context, log io.Writer) (string, error) {
	target, err := UserSoundFontPath()
	if err != nil {
		return "", err
	}
	if err := install(ctx, target, soundFontMirrors, soundFontEntry, soundFontSHA256, log); err != nil {
		return "", err
	}
	return target, nil
}

// install 依次尝试各镜像，下载源包、取出 .sf2、校验 SHA-256 后原子替换目标文件。
func install(ctx context.Context, target string, mirrors []string, entry, wantSHA string, log io.Writer) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}

	var lastErr error
	for _, mirror := range mirrors {
		if err := installFrom(ctx, mirror, target, entry, wantSHA, log); err != nil {
			lastErr = err
			if log != nil {
				fmt.Fprintf(log, "  镜像失败: %v\n", err)
			}
			continue
		}
		return nil
	}

	if lastErr == nil {
		lastErr = errors.New("没有可用的镜像")
	}
	return fmt.Errorf("自动安装音色失败: %w", lastErr)
}

func installFrom(ctx context.Context, mirror, target, entry, wantSHA string, log io.Writer) error {
	if log != nil {
		fmt.Fprintf(log, "  下载 %s\n", mirror)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mirror, nil)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", resp.Status)
	}

	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		return fmt.Errorf("解压失败: %w", err)
	}
	defer gz.Close()

	// 先写到同目录的临时文件，校验通过后再原子替换，避免留下半个文件。
	tmp, err := os.CreateTemp(filepath.Dir(target), ".soundfont-*.part")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName)
	}()

	found, err := extractEntry(tar.NewReader(gz), entry, tmp)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("源包中没有找到 %s", entry)
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	if wantSHA != "" {
		sum, err := fileSHA256(tmpName)
		if err != nil {
			return err
		}
		if sum != wantSHA {
			return fmt.Errorf("校验失败：SHA-256 为 %s，期望 %s", sum, wantSHA)
		}
	}

	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("写入目标文件失败: %w", err)
	}

	// 附带一份许可证说明，方便用户了解来源与授权。
	_ = os.WriteFile(target+".LICENSE.txt", []byte(soundFontLicenseNote), 0o644)

	if log != nil {
		fmt.Fprintf(log, "  已安装到 %s\n", target)
	}
	return nil
}

// extractEntry 从 tar 流中找出指定条目并写入 w，返回是否找到。
func extractEntry(tr *tar.Reader, entry string, w io.Writer) (bool, error) {
	wantBase := filepath.Base(entry)

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("读取压缩包失败: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if hdr.Name != entry && filepath.Base(hdr.Name) != wantBase {
			continue
		}
		if _, err := io.Copy(w, tr); err != nil {
			return false, fmt.Errorf("写出音色文件失败: %w", err)
		}
		return true, nil
	}
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
