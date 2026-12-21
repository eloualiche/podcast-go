package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"podcastdownload/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

// update sends msg and returns the model and command
func update(t *testing.T, m model, msg tea.Msg) (model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	return next.(model), cmd
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestNoArgumentOpensSearchBox(t *testing.T) {
	m := initialModel("", t.TempDir(), ProviderApple)
	if m.state != stateSearchInput || !strings.Contains(m.View(), "Search") {
		t.Fatalf("state = %v, view:\n%s", m.state, m.View())
	}
	if m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyEnter}); m.state != stateSearchInput || cmd != nil {
		t.Errorf("empty search started: state = %v", m.state)
	}
	m = typeText(t, m, "quoi")
	if !strings.Contains(m.View(), "quoi") {
		t.Errorf("typed text not shown:\n%s", m.View())
	}
	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateLoading || m.searchQuery != "quoi" || !strings.Contains(m.View(), "Searching") || cmd == nil {
		t.Errorf("state = %v, query = %q, view:\n%s", m.state, m.searchQuery, m.View())
	}
}

func TestSearchBoxAcceptsPodcastID(t *testing.T) {
	m := typeText(t, initialModel("", t.TempDir(), ProviderApple), "1200361736")
	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateLoading || m.podcastID != "1200361736" || m.searchQuery != "" || cmd == nil {
		t.Errorf("state = %v, id = %q, query = %q", m.state, m.podcastID, m.searchQuery)
	}
}

func TestSearchBoxEscQuitsAtStart(t *testing.T) {
	if _, cmd := update(t, initialModel("", t.TempDir(), ProviderApple), tea.KeyMsg{Type: tea.KeyEsc}); !isQuit(cmd) {
		t.Error("esc did not quit")
	}
}

func TestSearchAgainFromResults(t *testing.T) {
	m := resultsModel(t, ProviderApple, config.PodcastIndex{}, "")
	m = typeKey(t, m, "/")
	if m.state != stateSearchInput || strings.Contains(m.View(), "query") {
		t.Fatalf("state = %v, view:\n%s", m.state, m.View())
	}
	if back := press(t, m, tea.KeyEsc); back.state != stateSearchResults || len(back.searchResults) != 2 {
		t.Errorf("esc: state = %v", back.state)
	}
	m, _ = update(t, typeText(t, m, "other"), tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateLoading || m.searchQuery != "other" {
		t.Errorf("state = %v, query = %q", m.state, m.searchQuery)
	}
	m = send(t, m, searchResultsMsg{results: []SearchResult{{Name: "New"}}})
	if m.state != stateSearchResults || len(m.searchResults) != 1 {
		t.Errorf("state = %v, results = %v", m.state, m.searchResults)
	}
}

func TestSearchAgainAfterNothingFound(t *testing.T) {
	m := initialModel("zzz", t.TempDir(), ProviderApple)
	m = send(t, m, searchResultsMsg{})
	if m.state != stateError || !strings.Contains(m.View(), "/") {
		t.Fatalf("state = %v, view:\n%s", m.state, m.View())
	}
	if m = typeKey(t, m, "/"); m.state != stateSearchInput {
		t.Errorf("state = %v", m.state)
	}
}

func TestEditorCommand(t *testing.T) {
	for _, tt := range []struct{ visual, editor, want string }{
		{"code --wait", "nano", "code --wait /f.toml"},
		{"", "nano", "nano /f.toml"},
		{"", "", "vi /f.toml"},
	} {
		t.Setenv("VISUAL", tt.visual)
		t.Setenv("EDITOR", tt.editor)
		cmd := editorCommand("/f.toml")
		if got := strings.Join(cmd.Args, " "); got != tt.want || filepath.Base(cmd.Path) != strings.Fields(tt.want)[0] {
			t.Errorf("VISUAL=%q EDITOR=%q: %q (%s), want %q", tt.visual, tt.editor, got, cmd.Path, tt.want)
		}
	}
}

func TestEditFileFromSettings(t *testing.T) {
	m := typeKey(t, selectingModel(t), "s")
	m, cmd := update(t, press(t, m, tea.KeyTab), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	if cmd == nil {
		t.Fatal("e did not open an editor")
	}
	// A new file is written first, so the editor shows every setting
	if cfg, err := config.Load(m.configPath); err != nil || cfg.MP3 != config.Default().MP3 {
		t.Errorf("config.toml: %+v, %v", cfg, err)
	} else if data, _ := os.ReadFile(m.configPath); !strings.Contains(string(data), "bitrate") {
		t.Errorf("config.toml:\n%s", data)
	}

	// The edited files are read again
	os.WriteFile(m.configPath, []byte("[mp3]\nbitrate = 192\n"), 0o644)
	os.WriteFile(m.podcastsPath, []byte("["+testGUID+"]\nchannels = \"mono\"\n"), 0o644)
	m = send(t, m, editorDoneMsg{})
	if m.state != stateSettings || m.cfg.MP3.Bitrate != 192 || m.settingsAll.Bitrate != 192 || m.settingsOne().Channels != "mono" || m.mp3().Channels != "mono" {
		t.Errorf("not reloaded: cfg = %+v, one = %+v", m.cfg.MP3, m.settingsOne())
	}
}

func TestEditFileForPodcastColumn(t *testing.T) {
	m := typeKey(t, selectingModel(t), "s")
	t.Setenv("VISUAL", "myeditor")
	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	if cmd == nil || !reflect.DeepEqual(m.editing, m.podcastsPath) {
		t.Errorf("editing %q, want %q", m.editing, m.podcastsPath)
	}
	if _, err := os.Stat(m.configPath); !os.IsNotExist(err) {
		t.Errorf("config.toml written for the podcast column: %v", err)
	}
}

func TestEditedFileWithMistakeIsNotApplied(t *testing.T) {
	m := typeKey(t, selectingModel(t), "s")
	m, _ = update(t, press(t, m, tea.KeyTab), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	os.WriteFile(m.configPath, []byte("[mp3]\nbitrate = 129\n"), 0o644)
	m = send(t, m, editorDoneMsg{})
	if m.cfg.MP3 != config.Default().MP3 || !strings.Contains(m.View(), "bitrate") || !strings.Contains(m.View(), "not applied") {
		t.Errorf("cfg = %+v, view:\n%s", m.cfg.MP3, m.View())
	}
}

func TestEditorThatFailsIsReported(t *testing.T) {
	m := typeKey(t, selectingModel(t), "s")
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	m = send(t, m, editorDoneMsg{err: os.ErrNotExist})
	if !strings.Contains(m.View(), "editor") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestEditNeedsSavedChanges(t *testing.T) {
	m := press(t, typeKey(t, selectingModel(t), "s"), tea.KeyRight)
	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	if cmd != nil || !strings.Contains(m.View(), "before editing") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestBackFromLookedUpPodcastOpensSearchBox(t *testing.T) {
	m := resultsModel(t, ProviderApple, config.PodcastIndex{}, "")
	m, _ = update(t, typeText(t, typeKey(t, m, "/"), "1200361736"), tea.KeyMsg{Type: tea.KeyEnter})
	m = send(t, m, podcastLoadedMsg{info: PodcastInfo{Name: "Show"}, episodes: []Episode{{Title: "One"}}})
	m, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.state != stateSearchInput || isQuit(cmd) {
		t.Errorf("state = %v, quit = %v", m.state, isQuit(cmd))
	}
}
