<div align="center">

# Podcast Downloader
### Vibe coded Go TUI for downloading your favorites

<img src="./media/demo-podcastdownload.gif" width="800" alt="Demo of the TUI">

</div>

---

## Features

- **Search by name**: Search for any podcast by name using Apple's podcast directory
- **Podcast Index support**: Search podcasts not in Apple's index (e.g., Radio France, European podcasts)
- **Unified search**: Automatically searches both Apple and Podcast Index when credentials are configured (with deduplication)
- **Lookup by ID**: Direct lookup using Apple Podcast ID for faster access
- **Interactive selection**: Browse and select specific episodes to download
- **Preview metadata**: View detailed podcast/episode metadata before downloading
- **Back navigation**: Navigate back through screens without restarting
- **Batch downloads**: Select multiple episodes at once with visual progress tracking
- **MP3 conversion**: Optionally converts other formats (e.g. Radio France's M4A) to MP3 for simple players, using ffmpeg
- **ID3 tagging**: Automatically writes ID3v2 tags (title, artist, album)
- **Smart file naming**: Episodes are saved with their publish date, so names stay stable and sort chronologically
- **Resume support**: Skips already downloaded files

## Requirements

- Go 1.21 or later
- [just](https://github.com/casey/just) (optional, for build commands)
- [ffmpeg](https://ffmpeg.org) (optional, for MP3 conversion)

## Installation

### Clone from GitHub

```bash
git clone https://github.com/eloualiche/podcast-go.git
cd podcast-go
```

### Build

Using just (recommended):

```bash
just build
```

Or using go directly:

```bash
go build -o podcastdownload .
```

### Install globally (optional)

To use `podcastdownload` from anywhere:

```bash
go install
```

Or move the binary to your PATH:

```bash
sudo mv podcastdownload /usr/local/bin/
```

## Usage

### Basic Commands

```bash
# Open a search box
./podcastdownload

# Search for a podcast by name (uses Apple Podcasts by default)
./podcastdownload "the daily"

# Search with multiple words
./podcastdownload "new york times podcast"

# Lookup by Apple Podcast ID (faster, no search step)
./podcastdownload 1200361736

# Specify output directory
./podcastdownload -o ~/Music "the daily"

# Convert to MP3 without asking (requires ffmpeg)
./podcastdownload --mp3 "the daily"
```

### Using Podcast Index

Some podcasts (like Radio France, many European podcasts) are not indexed by Apple Podcasts. You can search these using [Podcast Index](https://podcastindex.org/), an open podcast directory with over 4 million podcasts.

#### Setup

1. Get free API credentials at https://api.podcastindex.org (instant, no approval needed)

2. Save them in the app: press `s` on a list of search results or episodes, then `p`. Paste the key, press `Tab`, paste the secret and press `Enter`. They are hidden as you type, and saved to `credentials.toml` next to the other settings (`~/.config/podcastdownload/credentials.toml` by default), readable only by you:

```toml
[podcast_index]
api_key = "your_api_key"
api_secret = "your_api_secret"
```

The keys are kept apart from `config.toml` so that file can be shared or kept in a dotfiles repository.

Or set environment variables instead (**use single quotes** to preserve special characters). If both are set, they take precedence over the saved keys, and `Ctrl+E` on the key screen saves them to `credentials.toml`:

```bash
export PODCASTINDEX_API_KEY='your_api_key'
export PODCASTINDEX_API_SECRET='your_api_secret'
```

> **Important**: Many API secrets contain `$` characters. Using double quotes will cause the shell to interpret `$` as a variable, breaking authentication. Always use single quotes.

#### Usage

When Podcast Index credentials are configured, searches automatically query **both** Apple and Podcast Index, with duplicate results removed:

```bash
# Unified search (searches both Apple + Podcast Index automatically)
./podcastdownload "france inter"

# Force search only Podcast Index
./podcastdownload --index podcastindex "france inter"
./podcastdownload --index pi "radio france"  # shorthand

# Force search only Apple
./podcastdownload --index apple "the daily"
```

### Finding a Podcast ID

The podcast ID can be found in any Apple Podcasts URL:

```
https://podcasts.apple.com/us/podcast/the-daily/id1200361736
                                                  ^^^^^^^^^^
                                                  This is the ID
```

You can also:
1. Open Apple Podcasts app or website
2. Navigate to the podcast page
3. Copy the URL - the ID is the number after `id`

## Workflow

### 1. Search or Lookup

When you run the app with a search query, you'll see matching podcasts:

```
Search Results: "the daily"
Found 25 podcasts

▸ The Daily                                         The New York Times
  The Daily Beans                                   MSW Media
  Daily Tech News Show                              Tom Merritt
  ...
```

### 2. Select Episodes

After choosing a podcast, browse the episode list:

```
The Daily
by The New York Times • 2847 episodes

▸ ○ [  1] The Sunday Read: 'The Kidnapping...       2024-01-07  45:32
  ● [  2] A Landmark satisfies Lawsuit...           2024-01-06  28:15
  ● [  3] The Fight Over the Future...              2024-01-05  31:42
  ...

  Showing 1-20 of 2847  •  2 selected

  ↑/↓ navigate • space select • a toggle all • v preview • enter download • esc/b back • q quit
```

### 3. Download

Selected episodes are downloaded with a progress bar:

```
Downloading...

  Episode 1 of 2
  2026-07-11 - A Landmark Lawsuit.mp3

  ████████████████████░░░░░░░░░░░░░░░░░░░░ 52%

  ✓ 0 completed
```

### 4. Output

Episodes are saved to a folder named after the podcast:

```
The Daily/
├── 2026-07-10 - The Fight Over the Future.mp3
├── 2026-07-11 - A Landmark Lawsuit.mp3
└── 2026-07-12 - The Sunday Read.mp3
```

Each file includes ID3 tags:
- **Title**: Episode title
- **Artist**: Podcast creator/network
- **Album**: Podcast name

## MP3 Conversion and Settings

If [ffmpeg](https://ffmpeg.org) is installed and you select episodes that aren't MP3s, you are asked whether to convert them. Once an episode is converted, the original download is removed, unless it was already there or you choose to keep it. If a conversion fails, the original is kept.

Press `s` in the search results or on an episode list to open the settings. There are two sets:

- **All podcasts**: used for every podcast.
- **This podcast**: shown next to them when you open the settings from an episode list. A setting marked `same` follows the one for all podcasts; change it to make it specific to this podcast.

`Tab` switches between the two, `r` makes this podcast follow all the others again, and `Enter` saves.

Settings for all podcasts are saved to `$XDG_CONFIG_HOME/podcastdownload/config.toml` (`~/.config/podcastdownload/config.toml` by default):

```toml
[mp3]
convert = "ask"        # "ask", "always" or "never"
files = "non-mp3"      # "non-mp3", or "all" to re-encode MP3s too
bitrate = 128          # kbps: 64, 80, 96, 112, 128, 160, 192, 224, 256 or 320
sample_rate = 44100    # Hz: 44100 or 48000
channels = "stereo"    # "stereo" or "mono"
keep_original = false
```

#### Settings for one podcast

The episode list shows the options in use for that podcast. There, `c` switches conversion between ask, on and off, and `f` chooses between converting only other formats or all files, for that podcast only. Settings for one podcast are saved to `podcasts.toml` in the same folder:

```toml
[9b024349-ccf0-5f69-a609-6b82873eab3c]
name = "Podnews Weekly"   # only a label
convert = "always"
files = "all"
```

Anything not listed follows the settings for all podcasts, and a podcast with nothing of its own is removed from the file. Podcasts are identified by their [`podcast:guid`](https://podcasting2.org/docs/podcast-namespace/tags/guid), or the UUID that standard derives from the feed URL if the feed has none.

Press `e` on the settings screen to open the file for the column you are on in your editor (`$VISUAL`, else `$EDITOR`, else `vi`). It is read again when the editor closes; if it has a mistake, the app says so and keeps the previous settings. Saving from the app rewrites these files, without comments.

Episodes whose MP3 already exists are skipped, so changed settings only apply to new downloads.

## Keyboard Controls

### Search Results Screen

| Key | Action |
|-----|--------|
| `↑` / `k` | Move cursor up |
| `↓` / `j` | Move cursor down |
| `Enter` | Select podcast |
| `v` | Preview podcast metadata |
| `/` | New search |
| `s` | Settings for all podcasts |
| `q` / `Ctrl+C` | Quit |

### Episode Selection Screen

| Key | Action |
|-----|--------|
| `↑` / `k` | Move cursor up |
| `↓` / `j` | Move cursor down |
| `Space` / `x` | Toggle episode selection |
| `a` | Select/deselect all episodes |
| `PgUp` | Page up |
| `PgDn` | Page down |
| `v` | Preview episode metadata |
| `c` | MP3 conversion for this podcast: ask, on or off |
| `f` | Files to convert for this podcast: only non-MP3, or all |
| `s` | Settings for all podcasts and for this one |
| `Enter` | Start downloading selected |
| `Esc` / `b` | Go back to search results |
| `q` / `Ctrl+C` | Quit |

### Download Screen

| Key | Action |
|-----|--------|
| `Esc` / `b` | Go back to episode selection |
| `q` / `Ctrl+C` | Cancel and quit |

### Complete/Error Screen

| Key | Action |
|-----|--------|
| `Enter` / `q` | Exit |
| `Ctrl+C` | Exit |

## Build Commands

Using `just`:

```bash
just build    # Build the binary
just run      # Build and run
just clean    # Remove build artifacts
```

Or use `just --list` to see all available commands.

## Dependencies

| Library | Purpose |
|---------|---------|
| [Bubble Tea](https://github.com/charmbracelet/bubbletea) | TUI framework |
| [Lip Gloss](https://github.com/charmbracelet/lipgloss) | Terminal styling |
| [Bubbles](https://github.com/charmbracelet/bubbles) | Progress bar, spinner components |
| [gofeed](https://github.com/mmcdole/gofeed) | RSS/Atom feed parsing |
| [id3v2](https://github.com/bogem/id3v2) | MP3 ID3 tag writing |
| [toml](https://github.com/BurntSushi/toml) | Settings file |

## How It Works

1. **Search/Lookup**: Uses Apple's iTunes Search API or Podcast Index API to find podcasts
2. **Feed Parsing**: Fetches and parses the podcast's RSS feed using gofeed
3. **Download**: Downloads audio files from the enclosure URLs in the RSS feed
4. **Conversion**: Optionally converts them to MP3 with ffmpeg
5. **Tagging**: Writes ID3v2 tags to each MP3

### Search Providers

| Provider | Flag | Coverage | Notes |
|----------|------|----------|-------|
| Apple Podcasts | `--index apple` (default) | Large, US-centric | No API key needed |
| Podcast Index | `--index podcastindex` | 4M+ podcasts, open | Free API key required |

## Troubleshooting

### "No RSS feed URL found"

Some podcasts don't expose their RSS feed publicly. This app requires access to the RSS feed to download episodes.

### "No downloadable episodes found"

The podcast's RSS feed doesn't contain audio enclosures, or uses a format not recognized as audio.

### Download seems stuck

Some podcast CDNs may be slow. The progress bar updates every 1% of download progress. For large files on slow connections, this may take a moment.

### Podcast Index: "Authorization header doesn't match"

This usually means your API secret contains special characters that got mangled. Check:

1. **Use single quotes** when setting environment variables:
   ```bash
   # Wrong - $ gets interpreted as variable
   export PODCASTINDEX_API_SECRET="secret$with$dollars"

   # Correct - single quotes preserve literal value
   export PODCASTINDEX_API_SECRET='secret$with$dollars'
   ```

2. **Verify your credentials** are set correctly:
   ```bash
   echo "Key: [$PODCASTINDEX_API_KEY]"
   echo "Secret: [$PODCASTINDEX_API_SECRET]"
   ```

3. **Check for trailing whitespace** - copy credentials carefully from the email.

### Podcast Index: "API credentials not set"

Set the environment variables before running:
```bash
export PODCASTINDEX_API_KEY='your_key'
export PODCASTINDEX_API_SECRET='your_secret'
```

Get free credentials at https://api.podcastindex.org

## License

MIT
