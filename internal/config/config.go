// Package config reads and writes the user's settings file.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"
)

// When to convert
const (
	ConvertAsk    = "ask"
	ConvertAlways = "always"
	ConvertNever  = "never"
)

// Which files to convert
const (
	FilesNonMP3 = "non-mp3"
	FilesAll    = "all"
)

// Accepted values, in the order the settings screen offers them
var (
	ConvertModes = []string{ConvertAsk, ConvertAlways, ConvertNever}
	FileChoices  = []string{FilesNonMP3, FilesAll}
	Bitrates     = []int{64, 80, 96, 112, 128, 160, 192, 224, 256, 320} // kbps
	SampleRates  = []int{44100, 48000}                                  // Hz
	ChannelModes = []string{"stereo", "mono"}
)

// Config is the content of config.toml
type Config struct {
	MP3 MP3 `toml:"mp3"`
}

// MP3 holds the settings for converting downloads to MP3
type MP3 struct {
	Convert      string `toml:"convert"`
	Files        string `toml:"files"`
	Bitrate      int    `toml:"bitrate"`
	SampleRate   int    `toml:"sample_rate"`
	Channels     string `toml:"channels"`
	KeepOriginal bool   `toml:"keep_original"`
}

// Default returns the settings used when there is no config file
func Default() Config {
	return Config{MP3: MP3{
		Convert:    ConvertAsk,
		Files:      FilesNonMP3,
		Bitrate:    128,
		SampleRate: 44100,
		Channels:   "stereo",
	}}
}

// Path returns the config file location. os.UserConfigDir is not used because
// it ignores XDG_CONFIG_HOME on macOS.
func Path() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "podcastdownload", "config.toml"), nil
}

// Load reads the config file. Settings it does not mention, or a missing
// file, give the defaults.
func Load(path string) (Config, error) {
	cfg := Default()
	if err := readTOML(path, &cfg); err != nil {
		return Config{}, err
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// readTOML decodes a file into v, which is left alone if there is no file.
// Unknown settings are an error, since they are probably misspelled.
func readTOML(path string, v any) error {
	meta, err := toml.DecodeFile(path, v)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return fmt.Errorf("%s: unknown setting %q", path, unknown[0].String())
	}
	return nil
}

func (c Config) validate() error {
	return errors.Join(
		check("convert", c.MP3.Convert, ConvertModes),
		check("files", c.MP3.Files, FileChoices),
		check("bitrate", c.MP3.Bitrate, Bitrates),
		check("sample_rate", c.MP3.SampleRate, SampleRates),
		check("channels", c.MP3.Channels, ChannelModes),
	)
}

func check[T comparable](key string, value T, allowed []T) error {
	if slices.Contains(allowed, value) {
		return nil
	}
	return fmt.Errorf("%s = %v is not one of %v", key, value, allowed)
}

// Save writes the config file, creating its folder if needed
func Save(path string, cfg Config) error {
	return writeTOML(path, cfg, 0o644)
}

// writeTOML replaces the file, which ends up with the given permissions
func writeTOML(path string, v any, perm os.FileMode) error {
	// Write through a symlink, as used by dotfile managers
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	data, err := toml.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	os.Remove(tmp) // a leftover would keep its permissions
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
