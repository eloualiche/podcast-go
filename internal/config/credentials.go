package config

import (
	"fmt"
	"strings"
)

// Credentials is the content of credentials.toml. It is kept apart from
// config.toml, which may be shared or kept in a dotfiles repository, and is
// readable only by its owner.
type Credentials struct {
	PodcastIndex PodcastIndex `toml:"podcast_index"`
}

// PodcastIndex holds the keys for the Podcast Index API
type PodcastIndex struct {
	Key    string `toml:"api_key"`
	Secret string `toml:"api_secret"`
}

// Complete reports whether both keys are there
func (p PodcastIndex) Complete() bool {
	return p.Key != "" && p.Secret != ""
}

// Trimmed returns the keys without surrounding spaces, as pasted keys often have
func (p PodcastIndex) Trimmed() PodcastIndex {
	return PodcastIndex{Key: strings.TrimSpace(p.Key), Secret: strings.TrimSpace(p.Secret)}
}

// LoadCredentials reads credentials.toml. A missing file has no keys.
func LoadCredentials(path string) (Credentials, error) {
	var c Credentials
	if err := readTOML(path, &c); err != nil {
		return Credentials{}, err
	}
	c.PodcastIndex = c.PodcastIndex.Trimmed()
	return c, nil
}

// SaveCredentials writes credentials.toml, readable only by its owner
func SaveCredentials(path string, c Credentials) error {
	if err := writeTOML(path, c, 0o600); err != nil {
		return fmt.Errorf("saving %s: %w", path, err)
	}
	return nil
}
