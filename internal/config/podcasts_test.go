package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	guidA = "917393e3-1b1e-5cef-ace4-edaa54e1f810"
	guidB = "9b024349-ccf0-5f69-a609-6b82873eab3c"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "podcasts.toml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPodcastSettingsOverrideDefaults(t *testing.T) {
	path := writeFile(t, "["+strings.ToUpper(guidA)+"]\nname = \"Show\"\nfiles = \"all\"\nkeep_original = false\n")
	podcasts, err := LoadPodcasts(path)
	if err != nil {
		t.Fatal(err)
	}
	defaults := Default().MP3
	defaults.Bitrate = 192
	defaults.KeepOriginal = true

	want := defaults
	want.Files = FilesAll
	want.KeepOriginal = false
	if got := podcasts.MP3(guidA, defaults); got != want {
		t.Errorf("listed podcast: %+v, want %+v", got, want)
	}
	if got := podcasts.MP3(guidB, defaults); got != defaults {
		t.Errorf("unlisted podcast: %+v, want the defaults", got)
	}
}

func TestLoadPodcastsMissingFile(t *testing.T) {
	podcasts, err := LoadPodcasts(filepath.Join(t.TempDir(), "podcasts.toml"))
	if err != nil || len(podcasts) != 0 {
		t.Errorf("LoadPodcasts() = %v, %v", podcasts, err)
	}
}

func TestLoadPodcastsRejectsBadFiles(t *testing.T) {
	for want, content := range map[string]string{
		"bitrate": "[" + guidA + "]\nbitrate = 129\n",
		"bitrat":  "[" + guidA + "]\nbitrat = 128\n",
		"my-show": "[my-show]\nbitrate = 128\n",
	} {
		path := writeFile(t, content)
		if _, err := LoadPodcasts(path); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), path) {
			t.Errorf("error = %v, want it to name %q and the file", err, want)
		}
	}
}

func TestSavePodcastStoresOnlyDifferences(t *testing.T) {
	path := writeFile(t, "["+guidB+"]\nname = \"Other\"\nbitrate = 64\n")
	defaults := Default().MP3
	mp3 := defaults
	mp3.Files = FilesAll

	if _, err := SavePodcast(path, guidA, "Show", mp3, defaults); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	section, _, _ := strings.Cut(string(data)[strings.Index(string(data), "["+guidA+"]"):], "["+guidB)
	if !strings.Contains(section, `name = "Show"`) || !strings.Contains(section, `files = "all"`) || strings.Contains(section, "bitrate") {
		t.Errorf("file:\n%s", data)
	}

	// Back to the defaults: the entry goes, the other podcast stays
	podcasts, err := SavePodcast(path, guidA, "Show", defaults, defaults)
	if err != nil {
		t.Fatal(err)
	}
	onDisk, err := LoadPodcasts(path)
	if err != nil || len(onDisk) != 1 || len(podcasts) != 1 || onDisk.MP3(guidB, defaults).Bitrate != 64 {
		t.Errorf("on disk = %v, returned = %v, %v", onDisk, podcasts, err)
	}
}
