package podcast

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MP3Options are the encoding parameters for ConvertToMP3
type MP3Options struct {
	Bitrate    int // kbps, constant
	SampleRate int // Hz
	Channels   int
}

var durationRe = regexp.MustCompile(`Duration: (\d+):(\d+):(\d+\.\d+)`)

// ConvertToMP3 encodes the audio of src as an MP3 at dst using ffmpeg. Tags,
// chapters and artwork are not carried over. dst only appears once complete;
// src is left in place. Cancelling ctx stops ffmpeg.
func ConvertToMP3(ctx context.Context, ffmpeg, src, dst string, opts MP3Options, onProgress ProgressCallback) error {
	partPath := dst + ".part"
	// The file: prefix stops names with a leading dash or a colon from being
	// read as options or protocols
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-nostdin", "-nostats", "-y",
		"-i", "file:"+src,
		"-map", "0:a:0", "-map_metadata", "-1", "-map_chapters", "-1",
		"-c:a", "libmp3lame",
		"-b:a", fmt.Sprintf("%dk", opts.Bitrate),
		"-ar", strconv.Itoa(opts.SampleRate),
		"-ac", strconv.Itoa(opts.Channels),
		"-progress", "pipe:1", "-f", "mp3", "file:"+partPath)
	cmd.WaitDelay = 5 * time.Second
	log := &ffmpegLog{}
	cmd.Stderr = log
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not run ffmpeg: %w", err)
	}

	lastPercent := 0.0
	lines := bufio.NewScanner(stdout)
	for lines.Scan() {
		value, ok := strings.CutPrefix(lines.Text(), "out_time_us=")
		if !ok || onProgress == nil {
			continue
		}
		us, err := strconv.ParseFloat(value, 64)
		total := log.duration()
		if err != nil || total == 0 {
			continue
		}
		if percent := min(us/1e6/total, 1); percent-lastPercent >= 0.01 {
			lastPercent = percent
			onProgress(percent)
		}
	}

	err = cmd.Wait()
	if ctx.Err() != nil {
		os.Remove(partPath)
		return ctx.Err()
	}
	if err != nil {
		os.Remove(partPath)
		return fmt.Errorf("MP3 conversion failed: %s", log.lastLine())
	}
	if err := os.Rename(partPath, dst); err != nil {
		return err
	}
	if onProgress != nil && lastPercent < 1 {
		onProgress(1)
	}
	return nil
}

// ffmpegLog collects what ffmpeg prints. It is written by the goroutine that
// copies stderr while ConvertToMP3 reads the duration from it.
type ffmpegLog struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (l *ffmpegLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *ffmpegLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// duration returns the input's length in seconds, or 0 if not known (yet)
func (l *ffmpegLog) duration() float64 {
	m := durationRe.FindStringSubmatch(l.String())
	if m == nil {
		return 0
	}
	h, _ := strconv.ParseFloat(m[1], 64)
	min, _ := strconv.ParseFloat(m[2], 64)
	sec, _ := strconv.ParseFloat(m[3], 64)
	return h*3600 + min*60 + sec
}

// lastLine returns the end of the log, where ffmpeg explains a failure
func (l *ffmpegLog) lastLine() string {
	lines := strings.Split(strings.TrimSpace(l.String()), "\n")
	return lines[len(lines)-1]
}
