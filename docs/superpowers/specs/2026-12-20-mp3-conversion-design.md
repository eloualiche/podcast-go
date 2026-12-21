# MP3 conversion in the TUI

**Why.** Some publishers (e.g. Radio France) serve `.m4a`. Files should play on
simple players, such as swimming headphones, without a separate conversion step.

**Approach.** Run the user's `ffmpeg` after each download. Rejected: a pure-Go
route (no solid AAC decoder and MP3 encoder) and a wrapper script (not in the TUI).

**Behaviour**
- `ffmpeg` is looked up on `PATH` at startup. Without it, files keep their
  original format; `--mp3` refuses to start.
- `convert = "ask"` (default) prompts when selected episodes need converting:
  yes, no, or always (saved). `--mp3` converts for one run without asking.
- `files = "non-mp3"` (default) leaves MP3s alone; `"all"` re-encodes them too.
  An episode whose MP3 already exists is skipped, as for any download.
- Default output is 128 kbps, 44.1 kHz, stereo, constant bitrate.
- The MP3 is written as `.part` and renamed when complete. The downloaded
  original is then removed unless `keep_original` is set or it was already there.
  It is kept if conversion fails or is cancelled, and reused next time.
- Publisher tags and chapters are dropped from converted files; the usual title,
  artist and album tags are written.
- The episode screen shows the options, with `c` (ask/on/off) and `f` (which
  files) as saved toggles for that podcast. Without `ffmpeg` it says why they are missing.
- `podcasts.toml` holds settings by podcast UUID, storing only differences from
  the defaults. The UUID is the feed's `podcast:guid`, else the UUIDv5 of the
  feed URL defined by that standard, so it does not depend on the directory. A
  feed without the tag gets a new UUID if its URL changes.
- `s` opens a settings screen with the settings for all podcasts and, from an
  episode screen, those of that podcast in a second column, where `same` means
  inherited. Settings for all podcasts are saved to
  `$XDG_CONFIG_HOME/podcastdownload/config.toml` (default `~/.config`).
  An invalid file is reported at startup and never overwritten. Saving rewrites
  the file, so hand-written comments are lost.

**Podcast Index keys.** Saved from the settings screen (`p`, input hidden) to
`credentials.toml`, mode 0600, apart from `config.toml`, which may be shared.
`PODCASTINDEX_API_KEY` and `_SECRET`, if both are set, come first, and
`Ctrl+E` saves them. The keys are never shown.

**Small additions.** Without a query, the app opens a search box; `/` searches
again from the results, the error and the done screens. `e` on the settings
screen opens the active column's file in `$VISUAL`, `$EDITOR` or `vi`, then
reloads it, keeping the settings in use if the file has a mistake.

**Out of scope.** The GUI, and tag clean-up of MP3s that are not converted
(pending a test on the headphones).
