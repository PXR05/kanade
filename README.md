# Kanade

Terminal audio player written in Go. Runs on Linux, macOS, and Windows.

![Player](assets/player.webp)

## What it does

- Plays `MP3`, `FLAC`, `WAV`, and `OGG` natively in pure Go. Falls back to `ffmpeg` for `Opus`, `M4A`, `AAC`, `ALAC`, `WavPack`, `AIFF`, `DSF`, and other formats.
- Pre-decodes the next queued track in the background for seamless transitions, supports `track` / `album` ReplayGain with peak limiting (bypassed in Bit-Perfect mode), and restores the last queue, track, and position on restart.
- Bit-perfect direct hardware output with no CGO, hardware volume control, mute at `0%`, and a confirmation prompt before turning it on:
  - Linux: PipeWire (`pw-play`) or ALSA (`aplay`), volume via `wpctl` / `amixer`
  - Windows: WASAPI Exclusive (`IAudioClient`), volume via `IAudioEndpointVolume`
  - macOS: CoreAudio HAL Hog Mode and hardware volume
- Lyrics view reading embedded tags and `.lrc` / `.txt` sidecar files. Synced lyrics follow playback (with Kitty `OSC 66` large text when supported); unsynced lyrics can be scrolled manually.
- Album art in `braille`, `halfblock`, `quadrant`, `shade`, `ascii`, or `kitty` graphics mode, with optional accent color pulled from the cover art.
- Recursive library scanning, live search (`/`), grouping by album/artist/folder (`g`), group queueing (`a` / `A`), non-consuming queue history, and `.m3u` / `.m3u8` playlists.
- Native OS media integration (Linux MPRIS2, Windows SMTC, macOS Now Playing + media keys) and `kanade update` for in-place updates from GitHub Releases.

## Screenshots

### Lyrics

![Lyrics](assets/lyrics.webp)

### Library

![Library](assets/library.webp)

## Install

Download a binary for Linux, macOS, or Windows (`amd64` / `arm64`) from [Releases](https://github.com/PXR05/kanade/releases). You can update later with `kanade update`.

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
| `M` | Cycle art mode (`halfblock`, `quadrant`, `braille`, `shade`, `ascii`, `kitty`) |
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




