package podcast

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var testOpts = MP3Options{Bitrate: 64, SampleRate: 44100, Channels: 1}

func requireFFmpeg(t *testing.T) string {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	return ffmpeg
}

// makeM4A writes a tone of the given length in seconds, tagged by the "publisher"
func makeM4A(t *testing.T, ffmpeg, path, seconds string) {
	t.Helper()
	out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=duration="+seconds,
		"-ar", "48000", "-ac", "2", "-c:a", "aac", "-metadata", "title=Publisher title", path).CombinedOutput()
	if err != nil {
		t.Fatalf("making test audio: %v: %s", err, out)
	}
}

// describe returns ffmpeg's description of a file
func describe(ffmpeg, path string) string {
	out, _ := exec.Command(ffmpeg, "-hide_banner", "-i", path).CombinedOutput()
	return string(out)
}

func TestConvertToMP3(t *testing.T) {
	ffmpeg := requireFFmpeg(t)
	// A leading dash and a colon must not be read as an option or a protocol
	t.Chdir(t.TempDir())
	src, dst := "-a: b.m4a", "-a: b.mp3"
	makeM4A(t, ffmpeg, "file:"+src, "5")

	var last float64
	err := ConvertToMP3(context.Background(), ffmpeg, src, dst, testOpts, func(p float64) {
		if p < last || p > 1 {
			t.Errorf("progress went from %v to %v", last, p)
		}
		last = p
	})
	if err != nil {
		t.Fatal(err)
	}
	if last != 1 {
		t.Errorf("last progress = %v, want 1", last)
	}
	info := describe(ffmpeg, "file:"+dst)
	for _, want := range []string{"Audio: mp3", "44100 Hz", "mono", "64 kb/s", "Duration: 00:00:05"} {
		if !strings.Contains(info, want) {
			t.Errorf("output lacks %q:\n%s", want, info)
		}
	}
	if strings.Contains(info, "Publisher title") {
		t.Error("publisher tags were carried over")
	}
	if _, err := os.Stat(src); err != nil {
		t.Error("the source should be left to the caller")
	}
}

func TestConvertFailureExplainsAndLeavesNoOutput(t *testing.T) {
	ffmpeg := requireFFmpeg(t)
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.m4a"), filepath.Join(dir, "a.mp3")
	if err := os.WriteFile(src, []byte("not audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := ConvertToMP3(context.Background(), ffmpeg, src, dst, testOpts, nil)
	if err == nil || !strings.Contains(err.Error(), "Invalid data") {
		t.Errorf("error = %v, want ffmpeg's explanation", err)
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("files left = %v, want only the source", files)
	}
}

func TestConvertCancelLeavesNoOutput(t *testing.T) {
	ffmpeg := requireFFmpeg(t)
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a.wav"), filepath.Join(dir, "a.mp3")
	// Quick to write, but long enough to still be converting when cancelled
	out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=duration=3600:sample_rate=8000", src).CombinedOutput()
	if err != nil {
		t.Fatalf("making test audio: %v: %s", err, out)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err = ConvertToMP3(ctx, ffmpeg, src, dst, testOpts, func(p float64) {
		if p == 1 {
			t.Error("finished before it could be cancelled")
		}
		cancel()
	})
	if err != context.Canceled {
		t.Errorf("error = %v, want context.Canceled", err)
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Errorf("files left = %v, want only the source", files)
	}
}
