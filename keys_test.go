package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"podcastdownload/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

// keysModel is on the settings screen, with no Podcast Index keys
func keysModel(t *testing.T) model {
	t.Helper()
	t.Setenv("PODCASTINDEX_API_KEY", "")
	t.Setenv("PODCASTINDEX_API_SECRET", "")
	setPodcastIndexKeys(config.PodcastIndex{}, "")
	t.Cleanup(func() { setPodcastIndexKeys(config.PodcastIndex{}, "") })
	m := selectingModel(t)
	m.credentialsPath = filepath.Join(t.TempDir(), "credentials.toml")
	return typeKey(t, m, "s")
}

func typeText(t *testing.T, m model, text string) model {
	t.Helper()
	for _, r := range text {
		m = typeKey(t, m, string(r))
	}
	return m
}

func savedKeys(t *testing.T, m model) config.PodcastIndex {
	t.Helper()
	c, err := config.LoadCredentials(m.credentialsPath)
	if err != nil {
		t.Fatal(err)
	}
	return c.PodcastIndex
}

func TestSettingsShowWhetherKeysAreSet(t *testing.T) {
	m := keysModel(t)
	if !strings.Contains(m.View(), "Podcast Index keys: not set") {
		t.Errorf("view:\n%s", m.View())
	}
}

func TestEnterKeysHiddenAndSaved(t *testing.T) {
	m := typeKey(t, keysModel(t), "p")
	if m.state != stateKeys {
		t.Fatalf("p: state = %v", m.state)
	}
	m = typeText(t, m, "MYKEY")
	m = press(t, m, tea.KeyTab)
	m = typeText(t, m, "MY$SECRET")
	if v := m.View(); strings.Contains(v, "MYKEY") || strings.Contains(v, "MY$SECRET") {
		t.Errorf("keys shown on screen:\n%s", v)
	}
	m = press(t, m, tea.KeyEnter)
	want := config.PodcastIndex{Key: "MYKEY", Secret: "MY$SECRET"}
	if got := savedKeys(t, m); got != want {
		t.Errorf("saved %+v", got)
	}
	if got, _ := podcastIndexKeys(); got != want {
		t.Errorf("in use: %+v", got)
	}
	if m.state != stateSettings || !strings.Contains(m.View(), "Podcast Index keys: saved") {
		t.Errorf("state = %v, view:\n%s", m.state, m.View())
	}
}

func TestEnterKeysNeedsBoth(t *testing.T) {
	m := typeText(t, typeKey(t, keysModel(t), "p"), "MYKEY")
	m = press(t, m, tea.KeyEnter)
	if m.state != stateKeys || !strings.Contains(m.View(), "both") {
		t.Errorf("state = %v, view:\n%s", m.state, m.View())
	}
	if _, err := os.Stat(m.credentialsPath); !os.IsNotExist(err) {
		t.Errorf("file written: %v", err)
	}
}

func TestEnterKeysEscKeepsOldOnes(t *testing.T) {
	m := typeText(t, typeKey(t, keysModel(t), "p"), "MYKEY")
	m = press(t, m, tea.KeyEsc)
	if _, err := os.Stat(m.credentialsPath); m.state != stateSettings || !os.IsNotExist(err) {
		t.Errorf("state = %v, file: %v", m.state, err)
	}
}

func TestSaveKeysFromEnvironment(t *testing.T) {
	m := typeKey(t, keysModel(t), "p")
	if strings.Contains(m.View(), "environment") {
		t.Errorf("offered without environment keys:\n%s", m.View())
	}
	t.Setenv("PODCASTINDEX_API_KEY", "ENVKEY")
	t.Setenv("PODCASTINDEX_API_SECRET", "ENVSECRET")
	m = press(t, typeKey(t, press(t, m, tea.KeyEsc), "p"), tea.KeyCtrlE)
	if got := savedKeys(t, m); got != (config.PodcastIndex{Key: "ENVKEY", Secret: "ENVSECRET"}) {
		t.Errorf("saved %+v", got)
	}
	if strings.Contains(m.View(), "ENVKEY") || strings.Contains(m.View(), "ENVSECRET") {
		t.Errorf("keys shown:\n%s", m.View())
	}
}

func TestEnvironmentKeysTakePrecedence(t *testing.T) {
	file := config.PodcastIndex{Key: "FILEKEY", Secret: "FILESECRET"}
	t.Setenv("PODCASTINDEX_API_KEY", "")
	t.Setenv("PODCASTINDEX_API_SECRET", "")
	if keys, source := resolvePodcastIndexKeys(file); keys != file || source != keysFromFile {
		t.Errorf("without environment: %+v, %q", keys, source)
	}
	t.Setenv("PODCASTINDEX_API_KEY", "ENVKEY")
	t.Setenv("PODCASTINDEX_API_SECRET", " ENVSECRET ")
	if keys, source := resolvePodcastIndexKeys(file); keys != (config.PodcastIndex{Key: "ENVKEY", Secret: "ENVSECRET"}) || source != keysFromEnv {
		t.Errorf("with environment: %+v, %q", keys, source)
	}
	if _, source := resolvePodcastIndexKeys(config.PodcastIndex{}); source != keysFromEnv {
		t.Errorf("environment only: %q", source)
	}
	t.Setenv("PODCASTINDEX_API_SECRET", "")
	if _, source := resolvePodcastIndexKeys(config.PodcastIndex{}); source != "" {
		t.Errorf("half set: %q", source)
	}
}

// resultsModel shows two results, one from each directory, after a search
// made with the given keys
func resultsModel(t *testing.T, provider SearchProvider, keys config.PodcastIndex, source string) model {
	t.Helper()
	setPodcastIndexKeys(keys, source)
	t.Cleanup(func() { setPodcastIndexKeys(config.PodcastIndex{}, "") })
	m := initialModel("query", t.TempDir(), provider)
	m.state = stateSearchResults
	m.searchResults = []SearchResult{
		{Name: "From Apple", Source: ProviderApple},
		{Name: "From the Index", Source: ProviderPodcastIndex},
	}
	return m
}

func TestSearchResultsSayWhatWasSearched(t *testing.T) {
	keys := config.PodcastIndex{Key: "SECRETKEY", Secret: "SECRETVALUE"}
	tests := []struct {
		name     string
		provider SearchProvider
		keys     config.PodcastIndex
		source   string
		want     []string
		notWant  []string
	}{
		{"both, saved keys", ProviderApple, keys, keysFromFile,
			[]string{"Apple Podcasts + Podcast Index", "saved keys", "From Apple", "Apple", "From the Index", "Index"}, nil},
		{"both, environment", ProviderApple, keys, keysFromEnv,
			[]string{"Apple Podcasts + Podcast Index", "keys from environment"}, nil},
		{"no keys", ProviderApple, config.PodcastIndex{}, "",
			[]string{"Apple Podcasts only", "s then p"}, []string{"Podcast Index +", "saved keys"}},
		{"index only", ProviderPodcastIndex, keys, keysFromFile,
			[]string{"Podcast Index only", "saved keys"}, []string{"Apple Podcasts +"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			view := resultsModel(t, tt.provider, tt.keys, tt.source).View()
			for _, s := range tt.want {
				if !strings.Contains(view, s) {
					t.Errorf("no %q in view:\n%s", s, view)
				}
			}
			for _, s := range append(tt.notWant, "SECRETKEY", "SECRETVALUE") {
				if strings.Contains(view, s) {
					t.Errorf("%q in view:\n%s", s, view)
				}
			}
		})
	}
}

func TestSearchedDirectoriesAreKeptWhenKeysChange(t *testing.T) {
	m := resultsModel(t, ProviderApple, config.PodcastIndex{}, "")
	setPodcastIndexKeys(config.PodcastIndex{Key: "k", Secret: "s"}, keysFromFile)
	if view := m.View(); !strings.Contains(view, "Apple Podcasts only") {
		t.Errorf("view:\n%s", view)
	}
}

func TestResultRowsHaveNoTagWhenOneDirectory(t *testing.T) {
	m := resultsModel(t, ProviderApple, config.PodcastIndex{}, "")
	m.searchResults = m.searchResults[:1]
	for _, line := range strings.Split(m.View(), "\n") {
		if strings.Contains(line, "From Apple") && strings.Contains(strings.TrimPrefix(line, "▸ From Apple"), "Apple") {
			t.Errorf("tag in row %q", line)
		}
	}
}

func TestRejectedKeysSayWhatToDo(t *testing.T) {
	setPodcastIndexKeys(config.PodcastIndex{Key: "k", Secret: "s"}, keysFromFile)
	t.Cleanup(func() { setPodcastIndexKeys(config.PodcastIndex{}, "") })
	body := []byte(`{"status":"false","description":"The X-Auth-Key header contains an invalid API key. Please check your key and try again."}`)

	err := podcastIndexStatusError(401, body)
	msg := combineSearchResults([]SearchResult{{Name: "A"}}, nil, nil, err).(searchResultsMsg)
	for _, want := range []string{"rejected", "saved keys", "s, then p"} {
		if !strings.Contains(msg.warning, want) {
			t.Errorf("warning %q lacks %q", msg.warning, want)
		}
	}
	if len(msg.warning) > 95 {
		t.Errorf("warning too long for the screen: %q", msg.warning)
	}

	if err := podcastIndexStatusError(500, body); !strings.Contains(err.Error(), "500") || strings.Contains(err.Error(), "rejected") {
		t.Errorf("other errors: %v", err)
	}
}
