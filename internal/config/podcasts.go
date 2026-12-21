package config

import (
	"fmt"
	"regexp"
	"strings"
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// Podcasts is the content of podcasts.toml: settings that differ from the
// defaults in config.toml, by podcast UUID
type Podcasts map[string]Overrides

// Overrides holds one podcast's settings. Those left nil follow the defaults.
type Overrides struct {
	Name         string  `toml:"name"` // only there to make the file readable
	Convert      *string `toml:"convert"`
	Files        *string `toml:"files"`
	Bitrate      *int    `toml:"bitrate"`
	SampleRate   *int    `toml:"sample_rate"`
	Channels     *string `toml:"channels"`
	KeepOriginal *bool   `toml:"keep_original"`
}

// MP3 returns the settings for a podcast, given the defaults
func (p Podcasts) MP3(guid string, defaults MP3) MP3 {
	o, mp3 := p[guid], defaults
	override(&mp3.Convert, o.Convert)
	override(&mp3.Files, o.Files)
	override(&mp3.Bitrate, o.Bitrate)
	override(&mp3.SampleRate, o.SampleRate)
	override(&mp3.Channels, o.Channels)
	override(&mp3.KeepOriginal, o.KeepOriginal)
	return mp3
}

func override[T any](value *T, with *T) {
	if with != nil {
		*value = *with
	}
}

// With returns a copy in which the podcast has the given settings. Only those
// that differ from the defaults are stored; with none, the podcast is dropped.
func (p Podcasts) With(guid, name string, mp3, defaults MP3) Podcasts {
	updated := Podcasts{}
	for g, o := range p {
		updated[g] = o
	}
	if mp3 == defaults {
		delete(updated, guid)
		return updated
	}
	updated[guid] = Overrides{
		Name:         name,
		Convert:      difference(mp3.Convert, defaults.Convert),
		Files:        difference(mp3.Files, defaults.Files),
		Bitrate:      difference(mp3.Bitrate, defaults.Bitrate),
		SampleRate:   difference(mp3.SampleRate, defaults.SampleRate),
		Channels:     difference(mp3.Channels, defaults.Channels),
		KeepOriginal: difference(mp3.KeepOriginal, defaults.KeepOriginal),
	}
	return updated
}

func difference[T comparable](value, standard T) *T {
	if value == standard {
		return nil
	}
	return &value
}

// LoadPodcasts reads podcasts.toml. A missing file is an empty one.
func LoadPodcasts(path string) (Podcasts, error) {
	raw := Podcasts{}
	if err := readTOML(path, &raw); err != nil {
		return nil, err
	}
	podcasts := Podcasts{}
	for key, o := range raw {
		guid := strings.ToLower(key)
		if !uuidRe.MatchString(guid) {
			return nil, fmt.Errorf("%s: %q is not a podcast UUID", path, key)
		}
		podcasts[guid] = o
		if err := (Config{MP3: podcasts.MP3(guid, Default().MP3)}).validate(); err != nil {
			return nil, fmt.Errorf("%s: [%s] %w", path, key, err)
		}
	}
	return podcasts, nil
}

// SavePodcast stores one podcast's settings and returns the new content. The
// file is read again first, to keep changes made since it was loaded.
func SavePodcast(path, guid, name string, mp3, defaults MP3) (Podcasts, error) {
	podcasts, err := LoadPodcasts(path)
	if err != nil {
		return nil, err
	}
	podcasts = podcasts.With(guid, name, mp3, defaults)
	if err := writeTOML(path, podcasts, 0o644); err != nil {
		return nil, err
	}
	return podcasts, nil
}
