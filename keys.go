package main

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"podcastdownload/internal/config"
	"podcastdownload/internal/podcast"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// Where the Podcast Index keys in use come from
const (
	keysFromEnv  = "environment"
	keysFromFile = "saved"
)

// The Podcast Index keys in use. Searches read them from their own goroutines.
var piKeys struct {
	sync.Mutex
	keys   config.PodcastIndex
	source string
}

func podcastIndexKeys() (config.PodcastIndex, string) {
	piKeys.Lock()
	defer piKeys.Unlock()
	return piKeys.keys, piKeys.source
}

func setPodcastIndexKeys(keys config.PodcastIndex, source string) {
	piKeys.Lock()
	defer piKeys.Unlock()
	piKeys.keys, piKeys.source = keys, source
}

// hasPodcastIndexCredentials reports whether Podcast Index can be searched
func hasPodcastIndexCredentials() bool {
	keys, _ := podcastIndexKeys()
	return keys.Complete()
}

// environmentKeys returns the keys from PODCASTINDEX_API_KEY and _SECRET
func environmentKeys() config.PodcastIndex {
	return config.PodcastIndex{
		Key:    os.Getenv("PODCASTINDEX_API_KEY"),
		Secret: os.Getenv("PODCASTINDEX_API_SECRET"),
	}.Trimmed()
}

// resolvePodcastIndexKeys picks the environment variables if both are set,
// else the saved keys
func resolvePodcastIndexKeys(saved config.PodcastIndex) (config.PodcastIndex, string) {
	if env := environmentKeys(); env.Complete() {
		return env, keysFromEnv
	}
	if saved.Complete() {
		return saved, keysFromFile
	}
	return config.PodcastIndex{}, ""
}

// searchedWith describes which directories a search uses, and with which keys
func searchedWith(provider SearchProvider, both bool) string {
	keys := ""
	switch _, source := podcastIndexKeys(); source {
	case keysFromEnv:
		keys = " (keys from environment)"
	case keysFromFile:
		keys = " (saved keys)"
	}
	switch {
	case both:
		return "Apple Podcasts + Podcast Index" + keys
	case provider == ProviderPodcastIndex:
		return "Podcast Index only" + keys
	}
	return "Apple Podcasts only (press s then p to add Podcast Index keys)"
}

// keysRejectedError is returned when Podcast Index refuses the keys
type keysRejectedError struct{ source string }

func (e keysRejectedError) Error() string {
	which := "keys"
	switch e.source {
	case keysFromEnv:
		which = "keys from environment variables"
	case keysFromFile:
		which = "saved keys"
	}
	return fmt.Sprintf("Podcast Index rejected the %s: check them with s, then p", which)
}

// podcastIndexStatusError describes a failed Podcast Index request
func podcastIndexStatusError(status int, body []byte) error {
	if status == 401 || status == 403 {
		_, source := podcastIndexKeys()
		return keysRejectedError{source}
	}
	return fmt.Errorf("Podcast Index API error (%d): %s", status, podcast.Truncate(strings.TrimSpace(string(body)), 80))
}

// keysStatus is the line of the settings screen about the keys
func keysStatus() string {
	switch _, source := podcastIndexKeys(); source {
	case keysFromEnv:
		return "Podcast Index keys: from environment variables  •  p save or change"
	case keysFromFile:
		return "Podcast Index keys: saved  •  p change"
	}
	return "Podcast Index keys: not set  •  p set up"
}

func (m model) openKeys() (model, tea.Cmd) {
	m.keysReturn = m.state
	m.keysError = ""
	for i, placeholder := range []string{"API key", "API secret"} {
		in := textinput.New()
		in.Placeholder = placeholder
		in.EchoMode = textinput.EchoPassword
		in.EchoCharacter = '•'
		in.Prompt = ""
		in.CharLimit = 200
		in.Width = 40
		m.keyInputs[i] = in
	}
	m.keyFocus = 0
	m.state = stateKeys
	return m, m.keyInputs[0].Focus()
}

func (m model) focusKey(i int) (model, tea.Cmd) {
	m.keyInputs[m.keyFocus].Blur()
	m.keyFocus = i
	return m, m.keyInputs[i].Focus()
}

// saveKeys writes the keys to credentials.toml and starts using them
func (m model) saveKeys(keys config.PodcastIndex) model {
	if err := config.SaveCredentials(m.credentialsPath, config.Credentials{PodcastIndex: keys}); err != nil {
		m.keysError = fmt.Sprintf("Could not save the keys: %v", err)
		return m
	}
	setPodcastIndexKeys(keys, keysFromFile)
	m.state = m.keysReturn
	return m
}

func (m model) handleKeysKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.state = m.keysReturn
		return m, nil
	case "tab", "shift+tab", "up", "down":
		return m.focusKey(1 - m.keyFocus)
	case "ctrl+e":
		if env := environmentKeys(); env.Complete() {
			return m.saveKeys(env), nil
		}
		return m, nil
	case "enter":
		keys := config.PodcastIndex{Key: m.keyInputs[0].Value(), Secret: m.keyInputs[1].Value()}.Trimmed()
		if !keys.Complete() {
			m.keysError = "Enter both the API key and the API secret"
			if keys.Key != "" {
				return m.focusKey(1)
			}
			return m.focusKey(0)
		}
		return m.saveKeys(keys), nil
	}
	var cmd tea.Cmd
	m.keyInputs[m.keyFocus], cmd = m.keyInputs[m.keyFocus].Update(msg)
	return m, cmd
}

func (m model) viewKeys() string {
	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(titleStyle.Render("Podcast Index API keys"))
	b.WriteString("\n")
	b.WriteString(subtitleStyle.Render("Free keys at https://api.podcastindex.org"))
	b.WriteString("\n\n")

	for i, label := range []string{"API key", "API secret"} {
		line := fmt.Sprintf("%-12s %s", label, m.keyInputs[i].View())
		if i == m.keyFocus {
			b.WriteString(selectedStyle.Render("▸ ") + line)
		} else {
			b.WriteString("  " + line)
		}
		b.WriteString("\n")
	}

	switch _, source := podcastIndexKeys(); source {
	case keysFromEnv:
		b.WriteString(dimStyle.Render("\n  Now using keys from environment variables, which come first"))
	case keysFromFile:
		b.WriteString(dimStyle.Render("\n  Keys are saved; entering new ones replaces them"))
	}
	if m.keysError != "" {
		b.WriteString("\n\n  " + errorStyle.Render(m.keysError))
	}
	b.WriteString(dimStyle.Render("\n\n  Saved, readable only by you, to\n  " + m.credentialsPath))

	help := "tab next field • enter save • "
	if environmentKeys().Complete() {
		help += "ctrl+e save the keys from environment variables • "
	}
	b.WriteString(helpStyle.Render("\n\n  " + help + "esc back"))
	return b.String()
}
