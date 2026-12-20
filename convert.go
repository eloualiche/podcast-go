package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"podcastdownload/internal/config"
	"podcastdownload/internal/podcast"

	tea "github.com/charmbracelet/bubbletea"
)

type convertProgressMsg float64

// episodeJob is everything needed to fetch one episode
type episodeJob struct {
	ep      Episode
	info    PodcastInfo
	dir     string
	convert bool // whether the user wants MP3 conversion for this run
	mp3     config.MP3
	ffmpeg  string
}

func (m model) job(ep Episode) episodeJob {
	return episodeJob{
		ep:      ep,
		info:    m.podcastInfo,
		dir:     m.outputDir,
		convert: m.convertRun,
		mp3:     m.mp3(),
		ffmpeg:  m.ffmpeg,
	}
}

// needsConversion reports whether the settings call for converting ep
func needsConversion(ep Episode, mp3 config.MP3) bool {
	return mp3.Files == config.FilesAll || episodeExt(ep) != ".mp3"
}

// filename is the name the finished episode will have
func (j episodeJob) filename() string {
	ext := episodeExt(j.ep)
	if j.convert && needsConversion(j.ep, j.mp3) {
		ext = ".mp3"
	}
	return podcast.EpisodeFilename(j.ep.PubDate, j.ep.Title, ext)
}

// run downloads the episode, converts it if wanted, and returns its path
func (j episodeJob) run(ctx context.Context, onDownload, onConvert podcast.ProgressCallback) (string, error) {
	path := filepath.Join(j.dir, j.filename())
	ep := j.ep

	if !j.convert || !needsConversion(ep, j.mp3) {
		if err := podcast.DownloadFile(ctx, path, ep.AudioURL, onDownload); err != nil {
			return "", err
		}
		addID3Tags(path, ep, j.info)
		return path, nil
	}

	if exists(path) {
		return path, nil
	}

	// An MP3 being re-encoded needs another name for its original
	srcExt, isMP3 := episodeExt(ep), episodeExt(ep) == ".mp3"
	if isMP3 {
		srcExt = ".original.mp3"
	}
	src := filepath.Join(j.dir, podcast.EpisodeFilename(ep.PubDate, ep.Title, srcExt))
	// A file that was already there is the user's, except for an .original.mp3,
	// which only an earlier interrupted run leaves behind
	keep := j.mp3.KeepOriginal || (exists(src) && !isMP3)

	if err := podcast.DownloadFile(ctx, src, ep.AudioURL, onDownload); err != nil {
		return "", err
	}
	channels := 2
	if j.mp3.Channels == "mono" {
		channels = 1
	}
	opts := podcast.MP3Options{Bitrate: j.mp3.Bitrate, SampleRate: j.mp3.SampleRate, Channels: channels}
	if err := podcast.ConvertToMP3(ctx, j.ffmpeg, src, path, opts, onConvert); err != nil {
		return "", fmt.Errorf("%w\n\n  The download was kept: %s", err, src)
	}
	ep.AudioExt = ".mp3"
	addID3Tags(path, ep, j.info)
	if !keep {
		os.Remove(src)
	}
	return path, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// conversionCount is how many selected episodes the settings call for converting
func (m model) conversionCount() int {
	n := 0
	for _, ep := range m.getSelectedEpisodes() {
		if needsConversion(ep, m.mp3()) {
			n++
		}
	}
	return n
}

// confirmDownload starts downloading, first asking about conversion if needed
func (m model) confirmDownload() (tea.Model, tea.Cmd) {
	if m.ffmpeg == "" || m.conversionCount() == 0 {
		return m.startDownloads(false)
	}
	switch {
	case m.forceConvert, m.mp3().Convert == config.ConvertAlways:
		return m.startDownloads(true)
	case m.mp3().Convert == config.ConvertNever:
		return m.startDownloads(false)
	}
	m.saveError = ""
	m.state = stateConvertPrompt
	return m, nil
}

func (m model) startDownloads(convert bool) (tea.Model, tea.Cmd) {
	m.convertRun = convert
	m.converting = false
	m.state = stateDownloading
	m.downloadTotal = len(m.getSelectedEpisodes())
	m.downloadIndex = 0
	m.downloadCtx, m.cancelDownload = context.WithCancel(context.Background())
	m.outputDir = filepath.Join(m.baseDir, podcast.SanitizeFilename(m.podcastInfo.Name))
	if err := os.MkdirAll(m.outputDir, 0755); err != nil {
		m.cancelDownload()
		m.state = stateError
		m.errorMsg = fmt.Sprintf("Could not create output folder: %v", err)
		return m, nil
	}
	return m, func() tea.Msg { return startDownloadMsg{} }
}

func (m model) handleConvertPromptKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "esc", "b":
		m.state = stateSelecting
	case "y", "enter":
		return m.startDownloads(true)
	case "n":
		return m.startDownloads(false)
	case "a":
		mp3 := m.mp3()
		mp3.Convert = config.ConvertAlways
		if m = m.savePodcast(mp3); m.saveError != "" {
			return m, nil
		}
		return m.startDownloads(true)
	}
	return m, nil
}

func (m model) viewConvertPrompt() string {
	var b strings.Builder
	mp3 := m.mp3()
	b.WriteString("\n")
	b.WriteString(titleStyle.Render(fmt.Sprintf("Convert %d of %d episode(s) to MP3?", m.conversionCount(), len(m.getSelectedEpisodes()))))
	b.WriteString("\n\n")
	if mp3.Files == config.FilesNonMP3 {
		b.WriteString("  These are in another format, which some players can't play.\n")
	}
	b.WriteString(dimStyle.Render(fmt.Sprintf("  Output: %d kbps, %s, %s", mp3.Bitrate, formatRate(mp3.SampleRate), mp3.Channels)))
	if m.saveError != "" {
		b.WriteString("\n\n  " + errorStyle.Render(m.saveError))
	}
	b.WriteString(helpStyle.Render("\n\n  y/enter convert • n keep format • a always for this podcast • esc/b back • q quit"))
	return b.String()
}
