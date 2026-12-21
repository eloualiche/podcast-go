package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"podcastdownload/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

// setting is one row of the settings screen
type setting struct {
	label string
	value func(config.MP3) string
	step  func(mp3 *config.MP3, by int) // moves to the next or previous value
}

var settings = []setting{
	{"Convert to MP3",
		func(c config.MP3) string { return convertLabel(c.Convert) },
		func(c *config.MP3, by int) { c.Convert = cycle(config.ConvertModes, c.Convert, by) }},
	{"Files to convert",
		func(c config.MP3) string { return filesLabel(c.Files) },
		func(c *config.MP3, by int) { c.Files = cycle(config.FileChoices, c.Files, by) }},
	{"Bitrate",
		func(c config.MP3) string { return fmt.Sprintf("%d kbps", c.Bitrate) },
		func(c *config.MP3, by int) { c.Bitrate = cycle(config.Bitrates, c.Bitrate, by) }},
	{"Sample rate",
		func(c config.MP3) string { return formatRate(c.SampleRate) },
		func(c *config.MP3, by int) { c.SampleRate = cycle(config.SampleRates, c.SampleRate, by) }},
	{"Channels",
		func(c config.MP3) string { return c.Channels },
		func(c *config.MP3, by int) { c.Channels = cycle(config.ChannelModes, c.Channels, by) }},
	{"Keep original file",
		func(c config.MP3) string {
			if c.KeepOriginal {
				return "yes"
			}
			return "no"
		},
		func(c *config.MP3, by int) { c.KeepOriginal = !c.KeepOriginal }},
}

func convertLabel(mode string) string {
	switch mode {
	case config.ConvertAlways:
		return "on"
	case config.ConvertNever:
		return "off"
	}
	return "ask"
}

func filesLabel(files string) string {
	if files == config.FilesAll {
		return "all, including MP3s"
	}
	return "only non-MP3"
}

// mp3 returns the conversion settings for the current podcast
func (m model) mp3() config.MP3 {
	return m.podcasts.MP3(m.podcastInfo.GUID, m.cfg.MP3)
}

// savePodcast changes the current podcast's settings. If they can't be saved
// they still apply until the app exits, and saveError is set.
func (m model) savePodcast(mp3 config.MP3) model {
	m.saveError = ""
	guid, name := m.podcastInfo.GUID, m.podcastInfo.Name
	podcasts, err := config.SavePodcast(m.podcastsPath, guid, name, mp3, m.cfg.MP3)
	if err != nil {
		m.saveError = fmt.Sprintf("Could not save settings: %v", err)
		podcasts = m.podcasts.With(guid, name, mp3, m.cfg.MP3)
	}
	m.podcasts = podcasts
	return m
}

func (m model) toggleConvert() model {
	if m.ffmpeg == "" {
		return m // the toggles are not shown
	}
	mp3 := m.mp3()
	if m.forceConvert {
		// --mp3 shows as "on", so step on from there
		m.forceConvert = false
		mp3.Convert = config.ConvertAlways
	}
	mp3.Convert = cycle(config.ConvertModes, mp3.Convert, 1)
	return m.savePodcast(mp3)
}

func (m model) toggleFiles() model {
	if m.ffmpeg == "" {
		return m
	}
	mp3 := m.mp3()
	mp3.Files = cycle(config.FileChoices, mp3.Files, 1)
	return m.savePodcast(mp3)
}

// viewToggles is the conversion line of the episode screen
func (m model) viewToggles() string {
	if m.ffmpeg == "" {
		return dimStyle.Render("  MP3 conversion unavailable: ffmpeg not found")
	}
	mp3 := m.mp3()
	source := "same as all podcasts"
	if mp3 != m.cfg.MP3 {
		source = "custom for this podcast"
	}
	if m.forceConvert {
		mp3.Convert = config.ConvertAlways
	}
	key := func(k string) string { return checkboxStyle.Render("[" + k + "]") }
	line := "  MP3:  " + key("c") + normalStyle.Render(fmt.Sprintf(" convert ‹ %s ›   ", convertLabel(mp3.Convert))) +
		key("f") + normalStyle.Render(fmt.Sprintf(" files ‹ %s ›   ", filesLabel(mp3.Files))) +
		key("s") + normalStyle.Render(fmt.Sprintf(" %d kbps, %s, %s", mp3.Bitrate, formatRate(mp3.SampleRate), mp3.Channels)) +
		"\n" + dimStyle.Render("        "+source)
	if m.saveError != "" {
		line += "\n  " + errorStyle.Render(m.saveError)
	}
	return line
}

// cycle returns the value by steps after current, wrapping around
func cycle[T comparable](values []T, current T, by int) T {
	n := len(values)
	return values[(slices.Index(values, current)+by+n)%n]
}

func formatRate(hz int) string {
	return fmt.Sprintf("%g kHz", float64(hz)/1000)
}

// openSettings edits the settings for all podcasts and, from an episode
// screen, those of its podcast next to them
func (m model) openSettings() model {
	m.settingsReturn = m.state
	m.settingsAll = m.cfg.MP3
	m.settingsPodcasts = m.podcasts
	m.settingsForAll = m.state != stateSelecting
	m.settingsCursor = 0
	m.saveError = ""
	m.state = stateSettings
	return m
}

// settingsHasPodcast reports whether the screen was opened from a podcast
func (m model) settingsHasPodcast() bool {
	return m.settingsReturn == stateSelecting
}

// settingsOne returns the podcast's settings as edited
func (m model) settingsOne() config.MP3 {
	return m.settingsPodcasts.MP3(m.podcastInfo.GUID, m.settingsAll)
}

func (m model) setSettingsOne(mp3 config.MP3) model {
	m.settingsPodcasts = m.settingsPodcasts.With(m.podcastInfo.GUID, m.podcastInfo.Name, mp3, m.settingsAll)
	return m
}

// stepSetting changes the setting under the cursor
func (m model) stepSetting(by int) model {
	step := settings[m.settingsCursor].step
	if m.settingsForAll {
		step(&m.settingsAll, by)
		return m
	}
	mp3 := m.settingsOne()
	step(&mp3, by)
	return m.setSettingsOne(mp3)
}

// saveSettings writes what was changed on the settings screen
func (m model) saveSettings() (model, error) {
	if m.settingsAll != m.cfg.MP3 {
		cfg := config.Config{MP3: m.settingsAll}
		if err := config.Save(m.configPath, cfg); err != nil {
			return m, err
		}
		m.cfg = cfg
	}
	if mp3 := m.settingsOne(); m.settingsHasPodcast() && mp3 != m.mp3() {
		podcasts, err := config.SavePodcast(m.podcastsPath, m.podcastInfo.GUID, m.podcastInfo.Name, mp3, m.cfg.MP3)
		if err != nil {
			return m, err
		}
		m.podcasts = podcasts
	}
	return m, nil
}

func (m model) handleSettingsKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "esc", "b":
		m.state = m.settingsReturn
	case "up", "k":
		m.settingsCursor = max(m.settingsCursor-1, 0)
	case "down", "j":
		m.settingsCursor = min(m.settingsCursor+1, len(settings)-1)
	case "left", "h":
		m = m.stepSetting(-1)
	case "right", "l", " ":
		m = m.stepSetting(1)
	case "p":
		return m.openKeys()
	case "e":
		return m.editFile()
	case "tab", "shift+tab":
		if m.settingsHasPodcast() {
			m.settingsForAll = !m.settingsForAll
		}
	case "r":
		if m.settingsHasPodcast() {
			m = m.setSettingsOne(m.settingsAll)
		}
	case "enter":
		saved, err := m.saveSettings()
		if err != nil {
			saved.saveError = fmt.Sprintf("Could not save settings: %v", err)
			return saved, nil
		}
		m = saved
		m.saveError = ""
		m.state = m.settingsReturn
	}
	return m, nil
}

func (m model) viewSettings() string {
	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(titleStyle.Render("MP3 settings"))
	b.WriteString("\n")
	if m.ffmpeg == "" {
		b.WriteString(subtitleStyle.Render("ffmpeg not found: install it to convert to MP3"))
	} else {
		b.WriteString(subtitleStyle.Render("ffmpeg: " + m.ffmpeg))
	}
	b.WriteString("\n\n")

	// cell pads before styling, and marks what the arrow keys act on
	cell := func(text string, column, active bool) string {
		text = fmt.Sprintf("%-24s", text)
		switch {
		case active:
			return selectedStyle.Render(text)
		case column:
			return normalStyle.Render(text)
		}
		return dimStyle.Render(text)
	}

	b.WriteString(strings.Repeat(" ", 22) + cell("  All podcasts", m.settingsForAll, m.settingsForAll))
	if m.settingsHasPodcast() {
		b.WriteString("  " + cell("  This podcast", !m.settingsForAll, !m.settingsForAll))
	}
	b.WriteString("\n")

	for i, s := range settings {
		current := i == m.settingsCursor
		marker, show := "  ", func(value string, column bool) string {
			if current && column {
				value = "‹ " + value + " ›"
			} else {
				value = "  " + value
			}
			return cell(value, column, current && column)
		}
		if current {
			marker = "▸ "
		}
		all := s.value(m.settingsAll)
		b.WriteString(normalStyle.Render(fmt.Sprintf("%s%-20s", marker, s.label)) + show(all, m.settingsForAll))
		if m.settingsHasPodcast() {
			one := s.value(m.settingsOne())
			if one == all {
				one = "same"
			}
			b.WriteString("  " + show(one, !m.settingsForAll))
		}
		b.WriteString("\n")
	}

	if m.settingsHasPodcast() {
		b.WriteString(dimStyle.Render("\n  This podcast: " + m.podcastInfo.Name))
	} else {
		b.WriteString(dimStyle.Render("\n  To change one podcast only, open it and press s"))
	}
	path := m.configPath
	if !m.settingsForAll {
		path = m.podcastsPath
	}
	b.WriteString(dimStyle.Render("\n  Saved to " + path))
	if m.saveError != "" {
		b.WriteString("\n\n  " + errorStyle.Render(m.saveError))
	}
	b.WriteString("\n\n  " + normalStyle.Render(keysStatus()))

	help := "↑/↓ navigate • ←/→ change • "
	if m.settingsHasPodcast() {
		help += "tab all/this podcast • r reset this podcast\n  "
	}
	b.WriteString(helpStyle.Render("\n\n  " + help + "e edit file • enter save • esc/b discard • q quit"))
	return b.String()
}

// editorDoneMsg is sent when the editor exits
type editorDoneMsg struct{ err error }

// editorCommand opens path in $VISUAL or $EDITOR, else vi
func editorCommand(path string) *exec.Cmd {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	args := strings.Fields(editor)
	if len(args) == 0 {
		args = []string{"vi"}
	}
	return exec.Command(args[0], append(args[1:], path)...)
}

// editFile opens the file of the column being edited in the user's editor
func (m model) editFile() (tea.Model, tea.Cmd) {
	if m.settingsAll != m.cfg.MP3 || (m.settingsHasPodcast() && m.settingsOne() != m.mp3()) {
		m.saveError = "Save (enter) or discard (esc) your changes before editing the file"
		return m, nil
	}
	path := m.configPath
	if !m.settingsForAll {
		path = m.podcastsPath
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		// Start the file with something to edit
		if path == m.configPath {
			err = config.Save(path, m.cfg)
		} else {
			err = writeNewFile(path, podcastsTemplate(m.podcastInfo.GUID, m.podcastInfo.Name))
		}
		if err != nil {
			m.saveError = fmt.Sprintf("Could not create %s: %v", path, err)
			return m, nil
		}
	}
	m.editing, m.saveError = path, ""
	return m, tea.ExecProcess(editorCommand(path), func(err error) tea.Msg { return editorDoneMsg{err} })
}

// podcastsTemplate starts a podcasts.toml, with the current podcast commented out
func podcastsTemplate(guid, name string) string {
	return fmt.Sprintf(`# Settings for single podcasts, by podcast UUID. Anything not listed follows
# config.toml. Settings: convert, files, bitrate, sample_rate, channels,
# keep_original. Saving from the app removes these comments.
#
# [%s]
# name = %q
# convert = "always"
`, guid, name)
}

func writeNewFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// reloadAfterEditing reads the settings files again. If they have a mistake,
// the settings in use stay as they were.
func (m model) reloadAfterEditing(editorErr error) model {
	if editorErr != nil {
		m.saveError = fmt.Sprintf("Could not run the editor (set $VISUAL or $EDITOR): %v", editorErr)
		return m
	}
	cfg, err := config.Load(m.configPath)
	podcasts, err2 := config.LoadPodcasts(m.podcastsPath)
	if err = errors.Join(err, err2); err != nil {
		m.saveError = fmt.Sprintf("%v\nnot applied: press e to fix it, or the app won't start next time", err)
		return m
	}
	m.cfg, m.podcasts, m.saveError = cfg, podcasts, ""
	m.settingsAll, m.settingsPodcasts = cfg.MP3, podcasts
	return m
}
