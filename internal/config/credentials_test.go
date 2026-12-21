package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCredentialsRoundTripPrivately(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "credentials.toml")
	keys := PodcastIndex{Key: "KEY", Secret: "se$cret"}
	if err := SaveCredentials(path, Credentials{PodcastIndex: keys}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
	got, err := LoadCredentials(path)
	if err != nil || got.PodcastIndex != keys {
		t.Errorf("LoadCredentials() = %+v, %v", got, err)
	}
}

func TestSaveCredentialsTightensExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.toml")
	os.WriteFile(path, nil, 0o644)
	if err := SaveCredentials(path, Credentials{}); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode().Perm())
	}
}

func TestLoadCredentials(t *testing.T) {
	dir := t.TempDir()
	if c, err := LoadCredentials(filepath.Join(dir, "missing.toml")); err != nil || c != (Credentials{}) {
		t.Errorf("missing file: %+v, %v", c, err)
	}
	path := filepath.Join(dir, "credentials.toml")
	os.WriteFile(path, []byte("[podcast_index]\napi_key = \" KEY \"\napi_secret = \"S\"\n"), 0o600)
	if c, err := LoadCredentials(path); err != nil || c.PodcastIndex != (PodcastIndex{Key: "KEY", Secret: "S"}) {
		t.Errorf("spaces not trimmed: %+v, %v", c, err)
	}
	os.WriteFile(path, []byte("[podcast_index]\napikey = \"KEY\"\n"), 0o600)
	if _, err := LoadCredentials(path); err == nil || !strings.Contains(err.Error(), "apikey") {
		t.Errorf("misspelled key: %v", err)
	}
}

func TestPodcastIndexComplete(t *testing.T) {
	for keys, want := range map[PodcastIndex]bool{{Key: "k", Secret: "s"}: true, {Key: "k"}: false, {Secret: "s"}: false} {
		if keys.Complete() != want {
			t.Errorf("%+v.Complete() = %v", keys, !want)
		}
	}
}
