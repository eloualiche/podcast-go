package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathUsesXDGConfigHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	got, err := Path()
	if err != nil || got != "/xdg/podcastdownload/config.toml" {
		t.Errorf("Path() = %q, %v", got, err)
	}
}

func TestPathFallsBackToDotConfig(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	// The XDG spec says relative values must be ignored
	for _, xdg := range []string{"", "relative"} {
		t.Setenv("XDG_CONFIG_HOME", xdg)
		got, err := Path()
		if err != nil || got != "/home/me/.config/podcastdownload/config.toml" {
			t.Errorf("XDG_CONFIG_HOME=%q: Path() = %q, %v", xdg, got, err)
		}
	}
}

func TestLoadMissingFileGivesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "config.toml"))
	if err != nil || cfg != Default() {
		t.Errorf("Load() = %+v, %v", cfg, err)
	}
}

func TestLoadKeepsDefaultsForUnsetKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[mp3]\nbitrate = 192\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := Default()
	want.MP3.Bitrate = 192
	cfg, err := Load(path)
	if err != nil || cfg != want {
		t.Errorf("Load() = %+v, %v; want %+v", cfg, err, want)
	}
}

func TestLoadRejectsBadFiles(t *testing.T) {
	tests := map[string]string{
		"bitrate":     "[mp3]\nbitrate = 129\n",
		"sample_rate": "[mp3]\nsample_rate = 1\n",
		"channels":    "[mp3]\nchannels = \"5.1\"\n",
		"convert":     "[mp3]\nconvert = \"maybe\"\n",
		"files":       "[mp3]\nfiles = \"some\"\n",
		"bitrat":      "[mp3]\nbitrat = 128\n", // misspelled key
	}
	for key, content := range tests {
		t.Run(key, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path)
			if err == nil || !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), path) {
				t.Errorf("Load() error = %v, want it to name %q and the file", err, key)
			}
		})
	}
}

func TestSaveThenLoadRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "config.toml")
	want := Config{MP3: MP3{Convert: ConvertAlways, Files: FilesAll, Bitrate: 64,
		SampleRate: 48000, Channels: "mono", KeepOriginal: true}}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || got != want {
		t.Errorf("Load() = %+v, %v; want %+v", got, err, want)
	}
}

func TestSaveKeepsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles.toml")
	link := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(target, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := Save(link, Default()); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("Save replaced the symlink with a regular file")
	}
	if data, _ := os.ReadFile(target); !strings.Contains(string(data), "bitrate") {
		t.Error("Save did not write through the symlink")
	}
}
