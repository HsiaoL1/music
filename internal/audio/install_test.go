package audio

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// makeTarGz 构造一个只含单个文件的 .tar.gz。
func makeTarGz(t *testing.T, entry string, content []byte) []byte {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	hdr := &tar.Header{
		Name:     entry,
		Mode:     0o644,
		Size:     int64(len(content)),
		Typeflag: tar.TypeReg,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatalf("写 tar 头失败: %v", err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatalf("写 tar 内容失败: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("关闭 tar 失败: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("关闭 gzip 失败: %v", err)
	}
	return buf.Bytes()
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func serveBytes(t *testing.T, status int, body []byte) string {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestInstallSuccess(t *testing.T) {
	content := []byte("RIFF....sfbkLISTfake-soundfont-bytes")
	url := serveBytes(t, http.StatusOK, makeTarGz(t, soundFontEntry, content))

	target := filepath.Join(t.TempDir(), "soundfont.sf2")
	err := install(context.Background(), target, []string{url}, soundFontEntry, sha256Hex(content), nil)
	if err != nil {
		t.Fatalf("安装应当成功: %v", err)
	}

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("读取安装结果失败: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("安装内容不对: %q", got)
	}

	note, err := os.ReadFile(target + ".LICENSE.txt")
	if err != nil {
		t.Errorf("应当写入许可证说明: %v", err)
	} else if !strings.Contains(string(note), "GPL") {
		t.Errorf("许可证说明应包含 GPL: %q", note)
	}
}

func TestInstallChecksumMismatch(t *testing.T) {
	content := []byte("tampered")
	url := serveBytes(t, http.StatusOK, makeTarGz(t, soundFontEntry, content))

	target := filepath.Join(t.TempDir(), "soundfont.sf2")
	err := install(context.Background(), target, []string{url}, soundFontEntry, "deadbeef", nil)
	if err == nil {
		t.Fatal("校验不匹配应当失败")
	}
	if !strings.Contains(err.Error(), "校验失败") {
		t.Errorf("错误信息应说明校验失败: %v", err)
	}
	if _, statErr := os.Stat(target); statErr == nil {
		t.Error("校验失败时不应留下目标文件")
	}
}

func TestInstallMissingEntry(t *testing.T) {
	url := serveBytes(t, http.StatusOK, makeTarGz(t, "other/NotTheSoundFont.sf2", []byte("x")))

	target := filepath.Join(t.TempDir(), "soundfont.sf2")
	err := install(context.Background(), target, []string{url}, soundFontEntry, "", nil)
	if err == nil {
		t.Fatal("源包里没有目标条目时应当失败")
	}
	if !strings.Contains(err.Error(), "没有找到") {
		t.Errorf("错误信息应说明缺少条目: %v", err)
	}
}

func TestInstallFallsBackToNextMirror(t *testing.T) {
	content := []byte("ok-from-second-mirror")
	bad := serveBytes(t, http.StatusInternalServerError, nil)
	good := serveBytes(t, http.StatusOK, makeTarGz(t, soundFontEntry, content))

	target := filepath.Join(t.TempDir(), "soundfont.sf2")
	err := install(context.Background(), target, []string{bad, good}, soundFontEntry, sha256Hex(content), nil)
	if err != nil {
		t.Fatalf("应当回退到第二个镜像: %v", err)
	}

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("读取安装结果失败: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("安装内容不对: %q", got)
	}
}

func TestInstallAllMirrorsFail(t *testing.T) {
	bad := serveBytes(t, http.StatusNotFound, nil)

	target := filepath.Join(t.TempDir(), "soundfont.sf2")
	err := install(context.Background(), target, []string{bad}, soundFontEntry, "", nil)
	if err == nil {
		t.Fatal("所有镜像都失败时应当报错")
	}
	if !strings.Contains(err.Error(), "自动安装音色失败") {
		t.Errorf("错误信息不对: %v", err)
	}
}

func TestInstallCorruptGzip(t *testing.T) {
	url := serveBytes(t, http.StatusOK, []byte("not-a-gzip-stream"))

	target := filepath.Join(t.TempDir(), "soundfont.sf2")
	if err := install(context.Background(), target, []string{url}, soundFontEntry, "", nil); err == nil {
		t.Fatal("损坏的压缩流应当失败")
	}
}

func TestInstallMatchesByBasename(t *testing.T) {
	content := []byte("renamed-entry")
	// 路径不同但文件名相同，仍应被识别为目标条目。
	url := serveBytes(t, http.StatusOK, makeTarGz(t, "somewhere/else/TimGM6mb.sf2", content))

	target := filepath.Join(t.TempDir(), "soundfont.sf2")
	if err := install(context.Background(), target, []string{url}, soundFontEntry, sha256Hex(content), nil); err != nil {
		t.Fatalf("应当按文件名匹配: %v", err)
	}
}

func TestInstallContextCanceled(t *testing.T) {
	content := []byte("x")
	url := serveBytes(t, http.StatusOK, makeTarGz(t, soundFontEntry, content))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	target := filepath.Join(t.TempDir(), "soundfont.sf2")
	if err := install(ctx, target, []string{url}, soundFontEntry, "", nil); err == nil {
		t.Fatal("上下文已取消时应当失败")
	}
}

func TestNewSynthExplicitPathFailure(t *testing.T) {
	_, _, err := NewSynth(context.Background(), Options{
		Explicit: filepath.Join(t.TempDir(), "missing.sf2"),
	}, 44100)
	if err == nil {
		t.Fatal("显式路径加载失败应当报错")
	}
}

func TestNewSynthNoDownloadFallback(t *testing.T) {
	synth, note, err := NewSynth(context.Background(), Options{
		Explicit:      "",
		AllowDownload: false,
	}, 44100)
	if err != nil {
		t.Fatalf("回退不应报错: %v", err)
	}
	if synth == nil {
		t.Fatal("应当返回可用合成器")
	}
	if note == "" {
		t.Error("应当给出说明")
	}
}
