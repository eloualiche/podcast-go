package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"podcastdownload/internal/config"

	"github.com/bogem/id3v2"
	tea "github.com/charmbracelet/bubbletea"
)

func typeKey(t *testing.T, m model, key string) model {
	t.Helper()
	return send(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
}

// selectingModel has one M4A and one MP3 episode selected, and ffmpeg available
func selectingModel(t *testing.T) model {
	t.Helper()
	m := initialModel("query", t.TempDir(), ProviderApple)
	m.state = stateSelecting
	m.podcastInfo = PodcastInfo{Name: "Show", Artist: "Host", GUID: testGUID}
	m.episodes = []Episode{
		{Title: "One", AudioExt: ".m4a", Selected: true},
		{Title: "Two", AudioExt: ".mp3", Selected: true},
	}
	m.ffmpeg = "/usr/bin/ffmpeg"
	m.configPath = filepath.Join(t.TempDir(), "config.toml")
	m.podcastsPath = filepath.Join(t.TempDir(), "podcasts.toml")
	return m
}

const testGUID = "917393e3-1b1e-5cef-ace4-edaa54e1f810"

// savedMP3 returns the settings the podcast would have after a restart
func savedMP3(t *testing.T, m model, guid string) config.MP3 {
	t.Helper()
	cfg, err := config.Load(m.configPath)
	if err != nil {
		t.Fatal(err)
	}
	podcasts, err := config.LoadPodcasts(m.podcastsPath)
	if err != nil {
		t.Fatal(err)
	}
	return podcasts.MP3(guid, cfg.MP3)
}

func TestWhenEnterOffersConversion(t *testing.T) {
	tests := []struct {
		name        string
		change      func(*model)
		wantState   state
		wantConvert bool
	}{
		{"ask", func(m *model) {}, stateConvertPrompt, false},
		{"always", func(m *model) { m.cfg.MP3.Convert = config.ConvertAlways }, stateDownloading, true},
		{"never", func(m *model) { m.cfg.MP3.Convert = config.ConvertNever }, stateDownloading, false},
		{"--mp3 overrides never", func(m *model) {
			m.cfg.MP3.Convert = config.ConvertNever
			m.forceConvert = true
		}, stateDownloading, true},
		{"no ffmpeg", func(m *model) {
			m.cfg.MP3.Convert = config.ConvertAlways
			m.ffmpeg = ""
		}, stateDownloading, false},
		{"only MP3s", func(m *model) { m.episodes[0].Selected = false }, stateDownloading, false},
		{"only MP3s, converting all", func(m *model) {
			m.episodes[0].Selected = false
			m.cfg.MP3.Files = config.FilesAll
		}, stateConvertPrompt, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := selectingModel(t)
			tt.change(&m)
			m = press(t, m, tea.KeyEnter)
			if m.state != tt.wantState || m.convertRun != tt.wantConvert {
				t.Errorf("state = %v, convertRun = %v; want %v, %v", m.state, m.convertRun, tt.wantState, tt.wantConvert)
			}
		})
	}
}

func TestConvertPromptAnswers(t *testing.T) {
	tests := []struct {
		key         string
		wantState   state
		wantConvert bool
		wantSaved   string
	}{
		{"y", stateDownloading, true, config.ConvertAsk},
		{"n", stateDownloading, false, config.ConvertAsk},
		{"a", stateDownloading, true, config.ConvertAlways},
		{"b", stateSelecting, false, config.ConvertAsk},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			m := press(t, selectingModel(t), tea.KeyEnter)
			if !strings.Contains(m.View(), "Convert 1 of 2") {
				t.Errorf("prompt does not say what would be converted:\n%s", m.View())
			}
			m = typeKey(t, m, tt.key)
			if m.state != tt.wantState || m.convertRun != tt.wantConvert {
				t.Errorf("state = %v, convertRun = %v", m.state, m.convertRun)
			}
			if got := savedMP3(t, m, testGUID).Convert; got != tt.wantSaved {
				t.Errorf("saved convert = %q, want %q", got, tt.wantSaved)
			}
			if got := savedMP3(t, m, "another podcast").Convert; got != config.ConvertAsk {
				t.Errorf("convert for other podcasts = %q", got)
			}
		})
	}
}

func TestEpisodeScreenToggles(t *testing.T) {
	m := selectingModel(t)
	steps := []struct{ key, want string }{
		{"", "convert ‹ ask ›"},
		{"c", "convert ‹ on ›"},
		{"c", "convert ‹ off ›"},
		{"c", "convert ‹ ask ›"},
		{"f", "files ‹ all, including MP3s ›"},
		{"f", "files ‹ only non-MP3 ›"},
	}
	for _, step := range steps {
		if step.key != "" {
			m = typeKey(t, m, step.key)
		}
		if !strings.Contains(m.View(), step.want) {
			t.Fatalf("after %q: want %q in\n%s", step.key, step.want, m.View())
		}
		if saved := savedMP3(t, m, testGUID); saved != m.mp3() {
			t.Errorf("after %q: on disk %+v, want %+v", step.key, saved, m.mp3())
		}
		if m.cfg != config.Default() {
			t.Errorf("after %q: the defaults changed: %+v", step.key, m.cfg)
		}
	}
}

func TestToggleReplacesMP3Flag(t *testing.T) {
	m := selectingModel(t)
	m.forceConvert = true
	if !strings.Contains(m.View(), "convert ‹ on ›") {
		t.Errorf("--mp3 not shown as on:\n%s", m.View())
	}
	m = typeKey(t, m, "c")
	if !strings.Contains(m.View(), "convert ‹ off ›") {
		t.Errorf("c did not turn --mp3 off:\n%s", m.View())
	}
	if m = press(t, m, tea.KeyEnter); m.state != stateDownloading || m.convertRun {
		t.Errorf("state = %v, convertRun = %v after turning conversion off", m.state, m.convertRun)
	}
}

func TestToggleSaveFailureIsShown(t *testing.T) {
	m := selectingModel(t)
	m.podcastsPath = filepath.Join(os.DevNull, "podcasts.toml")
	if m = typeKey(t, m, "c"); !strings.Contains(m.View(), "Could not save") {
		t.Errorf("failure not shown:\n%s", m.View())
	}
}

func TestMissingFFmpegReplacesToggles(t *testing.T) {
	m := selectingModel(t)
	m.ffmpeg = ""
	before := m.mp3()
	m = typeKey(t, typeKey(t, m, "c"), "f")
	if view := m.View(); !strings.Contains(view, "ffmpeg not found") || strings.Contains(view, "convert ‹") {
		t.Errorf("view:\n%s", view)
	}
	if m.mp3() != before {
		t.Error("hidden toggles changed the settings")
	}
}

func TestEpisodeScreenFitsWindow(t *testing.T) {
	m := selectingModel(t)
	for len(m.episodes) < 100 {
		m.episodes = append(m.episodes, Episode{Title: "More"})
	}
	m = send(t, m, tea.WindowSizeMsg{Width: 130, Height: 30})
	if lines := strings.Count(m.View(), "\n") + 1; lines > 30 {
		t.Errorf("view is %d lines in a 30-line window", lines)
	}
}

func TestSettingsSaveAndDiscard(t *testing.T) {
	tests := []struct {
		name         string
		from         state
		title        string
		otherBitrate int // what another podcast gets after saving
	}{
		{"all podcasts, from the search results", stateSearchResults, "All podcasts", 160},
		{"one podcast, from its episodes", stateSelecting, "This podcast", 128},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := selectingModel(t)
			m.state = tt.from
			m.searchResults = []SearchResult{{Name: "Show"}}

			edited := typeKey(t, m, "s")
			if edited.state != stateSettings || !strings.Contains(edited.View(), tt.title) {
				t.Fatalf("s: state = %v, view:\n%s", edited.state, edited.View())
			}
			edited = press(t, edited, tea.KeyDown)
			edited = press(t, edited, tea.KeyDown)
			edited = press(t, edited, tea.KeyRight)
			if !strings.Contains(edited.View(), "160 kbps") {
				t.Errorf("new bitrate not shown:\n%s", edited.View())
			}

			discarded := press(t, edited, tea.KeyEsc)
			if discarded.state != tt.from || discarded.mp3() != config.Default().MP3 {
				t.Errorf("esc: state = %v, settings = %+v", discarded.state, discarded.mp3())
			}
			if got := savedMP3(t, m, testGUID); got != config.Default().MP3 {
				t.Errorf("esc saved %+v", got)
			}

			saved := press(t, edited, tea.KeyEnter)
			if saved.state != tt.from || saved.mp3().Bitrate != 160 || savedMP3(t, m, testGUID) != saved.mp3() {
				t.Errorf("enter: state = %v, settings = %+v, saved = %+v", saved.state, saved.mp3(), savedMP3(t, m, testGUID))
			}
			if got := savedMP3(t, m, "another podcast").Bitrate; got != tt.otherBitrate {
				t.Errorf("bitrate for other podcasts = %d, want %d", got, tt.otherBitrate)
			}
		})
	}
}

func TestEpisodeScreenSaysWhetherPodcastDiffers(t *testing.T) {
	m := selectingModel(t)
	if !strings.Contains(m.View(), "same as all podcasts") {
		t.Errorf("view:\n%s", m.View())
	}
	if m = typeKey(t, m, "f"); !strings.Contains(m.View(), "custom for this podcast") {
		t.Errorf("view after f:\n%s", m.View())
	}
}

func TestSettingsStayInRange(t *testing.T) {
	m := typeKey(t, selectingModel(t), "s")
	for i := 0; i < 20; i++ {
		for j := 0; j < 20; j++ {
			m = press(t, m, tea.KeyRight)
		}
		m = press(t, m, tea.KeyDown)
	}
	m = press(t, m, tea.KeyEnter)
	if _, err := config.LoadPodcasts(m.podcastsPath); err != nil {
		t.Errorf("settings screen saved an invalid file: %v", err)
	}
}

func TestSettingsSaveFailureIsShown(t *testing.T) {
	m := selectingModel(t)
	m.podcastsPath = filepath.Join(os.DevNull, "podcasts.toml")
	m = press(t, typeKey(t, m, "s"), tea.KeyRight)
	for i := 0; i < 2; i++ { // a second try must not look like it worked
		m = press(t, m, tea.KeyEnter)
		if m.state != stateSettings || !strings.Contains(m.View(), "Could not save") {
			t.Errorf("try %d: state = %v, view:\n%s", i+1, m.state, m.View())
		}
	}
}

// settingRow returns the line of the settings screen starting with label
func settingRow(t *testing.T, m model, label string) string {
	t.Helper()
	for _, line := range strings.Split(m.View(), "\n") {
		if strings.Contains(line, label) {
			return line
		}
	}
	t.Fatalf("no %q in view:\n%s", label, m.View())
	return ""
}

func TestSettingsForAllAndOnePodcastTogether(t *testing.T) {
	m := typeKey(t, selectingModel(t), "s")
	if row := settingRow(t, m, "Bitrate"); !strings.Contains(row, "128 kbps") || !strings.Contains(row, "same") {
		t.Errorf("inherited setting: %q", row)
	}

	m = press(t, m, tea.KeyRight) // this podcast: convert on
	m = press(t, m, tea.KeyTab)
	m = press(t, m, tea.KeyDown)
	m = press(t, m, tea.KeyDown)
	m = press(t, m, tea.KeyRight) // all podcasts: 160 kbps
	if row := settingRow(t, m, "Convert to MP3"); !strings.Contains(row, "ask") || !strings.Contains(row, "on") {
		t.Errorf("custom setting: %q", row)
	}
	if row := settingRow(t, m, "Bitrate"); !strings.Contains(row, "160 kbps") || !strings.Contains(row, "same") {
		t.Errorf("setting changed for all: %q", row)
	}

	m = press(t, m, tea.KeyEnter)
	one, other := savedMP3(t, m, testGUID), savedMP3(t, m, "another podcast")
	if one.Convert != config.ConvertAlways || one.Bitrate != 160 {
		t.Errorf("this podcast: %+v", one)
	}
	if other.Convert != config.ConvertAsk || other.Bitrate != 160 {
		t.Errorf("other podcasts: %+v", other)
	}
	if m.mp3() != one || m.state != stateSelecting {
		t.Errorf("state = %v, settings in use = %+v, saved = %+v", m.state, m.mp3(), one)
	}
}

func TestSettingsResetPodcast(t *testing.T) {
	m := typeKey(t, typeKey(t, selectingModel(t), "f"), "s")
	m = press(t, typeKey(t, m, "r"), tea.KeyEnter)
	if got := savedMP3(t, m, testGUID); got != config.Default().MP3 {
		t.Errorf("after reset: %+v", got)
	}
}

func TestSettingsOnlyWritesWhatChanged(t *testing.T) {
	m := press(t, typeKey(t, selectingModel(t), "s"), tea.KeyRight)
	m = press(t, m, tea.KeyEnter)
	if _, err := os.Stat(m.configPath); !os.IsNotExist(err) {
		t.Errorf("settings for all podcasts were written: %v", err)
	}
}

func TestSettingsFromSearchHaveNoPodcastColumn(t *testing.T) {
	m := selectingModel(t)
	m.state = stateSearchResults
	m.searchResults = []SearchResult{{Name: "Show"}}
	m = press(t, typeKey(t, m, "s"), tea.KeyTab)
	m = press(t, m, tea.KeyRight)
	if strings.Contains(m.View(), "This podcast") {
		t.Errorf("view:\n%s", m.View())
	}
	m = press(t, typeKey(t, m, "r"), tea.KeyEnter)
	if got := savedMP3(t, m, "another podcast").Convert; got != config.ConvertAlways {
		t.Errorf("convert for all podcasts = %q", got)
	}
}

func TestConvertProgressIsShownAndReset(t *testing.T) {
	m := selectingModel(t)
	m.cfg.MP3.Convert = config.ConvertAlways
	m = press(t, m, tea.KeyEnter)
	if !strings.Contains(m.View(), "One.mp3") {
		t.Errorf("view does not show the MP3 name:\n%s", m.View())
	}
	m = send(t, m, convertProgressMsg(0.5))
	if !strings.Contains(m.View(), "Converting") {
		t.Errorf("view does not say it is converting:\n%s", m.View())
	}
	m = send(t, m, downloadCompleteMsg{filename: "One.mp3", gen: m.downloadGen})
	if strings.Contains(m.View(), "Converting") {
		t.Error("still converting after the episode finished")
	}
}

// fetchSetup serves a short M4A, counting requests
func fetchSetup(t *testing.T) (job episodeJob, requests *int) {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	audio := filepath.Join(t.TempDir(), "source.m4a")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=duration=1", audio).CombinedOutput(); err != nil {
		t.Fatalf("making test audio: %v: %s", err, out)
	}
	requests = new(int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests++
		http.ServeFile(w, r, audio)
	}))
	t.Cleanup(server.Close)
	return episodeJob{
		ep:      Episode{Title: "One", AudioURL: server.URL, AudioExt: ".m4a"},
		info:    PodcastInfo{Name: "Show", Artist: "Host"},
		dir:     t.TempDir(),
		convert: true,
		mp3:     config.Default().MP3,
		ffmpeg:  ffmpeg,
	}, requests
}

func runJob(t *testing.T, job episodeJob) (string, error) {
	t.Helper()
	return job.run(context.Background(), func(float64) {}, func(float64) {})
}

func dirNames(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return strings.Join(names, ",")
}

func TestJobConvertsAndTags(t *testing.T) {
	job, requests := fetchSetup(t)
	path, err := runJob(t, job)
	if err != nil {
		t.Fatal(err)
	}
	if got := dirNames(t, job.dir); got != "One.mp3" || filepath.Base(path) != "One.mp3" {
		t.Errorf("files = %s, path = %s", got, path)
	}
	tag, err := id3v2.Open(path, id3v2.Options{Parse: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tag.Close()
	if tag.Title() != "One" || tag.Artist() != "Host" || tag.Album() != "Show" {
		t.Errorf("tags = %q, %q, %q", tag.Title(), tag.Artist(), tag.Album())
	}

	if _, err := runJob(t, job); err != nil || *requests != 1 {
		t.Errorf("second run: err = %v, requests = %d, want it skipped", err, *requests)
	}
}

func TestJobWithoutConversionKeepsFormat(t *testing.T) {
	job, _ := fetchSetup(t)
	job.convert = false
	if _, err := runJob(t, job); err != nil {
		t.Fatal(err)
	}
	if got := dirNames(t, job.dir); got != "One.m4a" {
		t.Errorf("files = %s, want One.m4a", got)
	}
}

func TestJobKeepOriginal(t *testing.T) {
	job, _ := fetchSetup(t)
	job.mp3.KeepOriginal = true
	if _, err := runJob(t, job); err != nil {
		t.Fatal(err)
	}
	if got := dirNames(t, job.dir); got != "One.m4a,One.mp3" {
		t.Errorf("files = %s", got)
	}
}

func TestJobReusesAndKeepsExistingOriginal(t *testing.T) {
	job, requests := fetchSetup(t)
	job.convert = false
	if _, err := runJob(t, job); err != nil {
		t.Fatal(err)
	}
	job.convert = true
	if _, err := runJob(t, job); err != nil {
		t.Fatal(err)
	}
	if got := dirNames(t, job.dir); got != "One.m4a,One.mp3" || *requests != 1 {
		t.Errorf("files = %s, requests = %d", got, *requests)
	}
}

func TestJobReencodesMP3sWhenConvertingAll(t *testing.T) {
	job, _ := fetchSetup(t)
	job.ep.AudioExt = ".mp3" // ffmpeg goes by content, so the M4A will do
	job.mp3.Files = config.FilesAll
	if _, err := runJob(t, job); err != nil {
		t.Fatal(err)
	}
	if got := dirNames(t, job.dir); got != "One.mp3" {
		t.Errorf("files = %s, want only One.mp3", got)
	}
}

func TestJobFailedConversionKeepsDownload(t *testing.T) {
	job, _ := fetchSetup(t)
	job.ffmpeg = filepath.Join(t.TempDir(), "missing")
	if _, err := runJob(t, job); err == nil {
		t.Error("want an error")
	}
	if got := dirNames(t, job.dir); got != "One.m4a" {
		t.Errorf("files = %s, want One.m4a", got)
	}
}
