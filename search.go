package main

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// newSearchInput returns the search box, focused
func newSearchInput() textinput.Model {
	in := textinput.New()
	in.Placeholder = "podcast name or Apple Podcasts ID"
	in.Prompt = "> "
	in.CharLimit = 200
	in.Width = 50
	in.Focus()
	return in
}

// openSearch shows the search box. Esc goes back to the current screen.
func (m model) openSearch() (model, tea.Cmd) {
	m.searchReturn = m.state
	m.searchInput = newSearchInput()
	m.state = stateSearchInput
	return m, textinput.Blink
}

// startSearch looks up a podcast ID or searches for a name
func (m model) startSearch(input string) (model, tea.Cmd) {
	m = m.prepareSearch(input)
	return m, tea.Batch(m.spinner.Tick, m.searchCmd())
}

func (m model) handleSearchInputKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		if m.searchReturn == stateSearchInput { // opened at startup
			return m, tea.Quit
		}
		m.state = m.searchReturn
		return m, nil
	case "enter":
		if input := strings.TrimSpace(m.searchInput.Value()); input != "" {
			return m.startSearch(input)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	return m, cmd
}

func (m model) viewSearchInput() string {
	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(titleStyle.Render("Search podcasts"))
	b.WriteString("\n")
	both := m.searchProvider == ProviderApple && hasPodcastIndexCredentials()
	b.WriteString(subtitleStyle.Render("In " + searchedWith(m.searchProvider, both)))
	b.WriteString("\n\n  ")
	b.WriteString(m.searchInput.View())
	back := "quit"
	if m.searchReturn != stateSearchInput {
		back = "back"
	}
	b.WriteString(helpStyle.Render("\n\n  enter search • esc " + back))
	return b.String()
}
