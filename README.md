# Kanade

Terminal audio player written in Go. Runs on Linux, macOS, and Windows.

![Player](assets/player.webp)

## What it does

- Plays `MP3`, `FLAC`, `WAV`, and `OGG` natively, with `ffmpeg` fallback for other formats.
- Gapless pre-decoding, ReplayGain (`track` / `album`), and session resume.
- Bit-perfect direct hardware output on Linux, Windows, and macOS with hardware volume control.
- Synced and unsynced lyrics from embedded tags or `.lrc` / `.txt` sidecar files.
- Terminal album art (`ascii`, `halfblock`, `quadrant`, `sextant`, `braille`, `shade`, and native `image` via Kitty/iTerm2/Sixel) with cover-art accent colors.
- Library scanning, live search, album/artist/folder grouping, queue history, and `.m3u` / `.m3u8` playlists.
- Native OS media controls (MPRIS2, SMTC, macOS Now Playing) and self-updating via `kanade update`.

## Screenshots

### Lyrics

![Lyrics](assets/lyrics.webp)

### Library

![Library](assets/library.webp)

## Install

**Linux & macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/PXR05/kanade/main/install.sh | sh
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/PXR05/kanade/main/install.ps1 | iex
```

You can also grab a binary directly from [Releases](https://github.com/PXR05/kanade/releases), or update an existing install with `kanade update`.

Or build from source:

```bash
git clone https://github.com/PXR05/kanade.git
cd kanade
go build -o kanade .
```

> [!NOTE]
> `MP3`, `FLAC`, `WAV`, and `OGG` work without extra tools. Put [ffmpeg](https://ffmpeg.org) (`ffmpeg` and `ffprobe`) on `PATH` for other formats, embedded lyrics fallback, and Bit-Perfect mode.

## Usage

```bash
kanade ~/Music                        # open a directory (defaults to last library)
kanade track.flac album/ mix.m3u8     # play files, folders, or playlists
kanade --shuffle --volume 75 ~/Music  # start shuffled at 75% volume
kanade --bit-perfect ~/Music          # start with Bit-Perfect on
kanade update --check                 # check for updates
```

### Flags

| Flag | Description | Default |
| :--- | :--- | :--- |
| `-r`, `--recursive` | Scan directories recursively | `true` |
| `--shuffle` | Start with shuffle on | `false` |
| `--repeat <mode>` | Repeat mode (`off`, `all`, `one`) | `all` |
| `--volume <0-100>` | Starting volume percentage | `80` |
| `--no-art` | Hide album art | `false` |
| `--replaygain <mode>` | ReplayGain mode (`off`, `track`, `album`) | `off` |
| `--bit-perfect` | Enable Bit-Perfect hardware output | `false` |
| `--device <id>` | Output device (`auto`, `pipewire`, `hw:X,Y`, `wasapi`, `coreaudio`, or device name) | `auto` |

## Keybindings

### Playback

| Key | Action |
| :--- | :--- |
| `Space` | Play / Pause (or expand/collapse group in Library) |
| `n` / `p` | Next / Previous track (`Shift+→` / `Shift+←`) |
| `←` / `→` | Seek ±5s (`h` / `l`) |
| `0` | Restart current track |
| `+` / `-` | Volume up / down (`↑` / `↓` in Player) |
| `m` | Mute / Unmute |
| `z` / `r` | Toggle Shuffle / Cycle Repeat (`off`, `all`, `one`) |
| `b` | Toggle Bit-Perfect mode (prompts before enabling) |

### Display

| Key | Action |
| :--- | :--- |
| `y` | Toggle Lyrics view (`↑` / `↓` or `PgUp` / `PgDn` to scroll unsynced) |
| `i` | Toggle track info (codec, sample rate, bit depth, output backend) |
| `t` | Toggle album art |
| `M` | Cycle art mode (`ascii`, `halfblock`, `quadrant`, `sextant`, `image`, `braille`, `shade`) |
| `[` / `]` | Resize album art |
| `D` | Toggle accent color from album art |

### Library, Queue & Navigation

| Key | Action |
| :--- | :--- |
| `1` / `2` / `3` / `?` | Library / Player / Queue / Help |
| `Tab` | Switch between Library and Player |
| `↑` / `↓` | Move cursor (`j` / `k`) |
| `Enter` | Play track (loads its group into queue) / toggle group |
| `a` / `A` | Add to queue / Play next (track or group header) |
| `g` / `s` / `/` | Grouping / Sort / Filter (Library) |
| `J` / `K` / `d` / `C` | Move down / up / remove / clear (Queue) |
| `:` | Command bar (`:open`, `:replaygain`, `:bitperfect`, `:device`, `:art`, `:seek`, `:vol`, `:save`, `:update`, `:q`) |
| `Esc` / `q` | Back / clear filter |
| `Ctrl+C` | Quit |




