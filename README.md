# quranify-go

[![CI](https://github.com/upiksaleh/quranify-go/actions/workflows/ci.yaml/badge.svg)](https://github.com/upiksaleh/quranify-go/actions/workflows/ci.yaml)
[![Release](https://img.shields.io/github/v/release/upiksaleh/quranify-go)](https://github.com/upiksaleh/quranify-go/releases/latest)

A terminal Quran companion written in Go. Browse reciters, surahs and collections, stream or download recitations, read the Arabic text with translations, and do it all from a full-screen terminal interface or from scriptable commands.

quranify-go is a Go port of [quranify-rs](https://github.com/upiksaleh/quranify-rs) with every feature of the original plus the improvements listed under [Differences from quranify-rs](#differences-from-quranify-rs).

- **Full-screen interface**: Home, Reciter, Surah, Collections, Library and Settings sections, a play queue, a command palette, a reader that follows the recitation, and mouse support.
- **Streaming**: MP3Quran streams, plus Quranify streams for personal listening. Quranify audio is never written to disk.
- **Downloads**: resumable MP3Quran downloads with size checks, a free-space guard and parallel workers. Tanzil text and translations are downloaded as JSON.
- **Reading**: Arabic shaping and right-to-left layout for terminals without native RTL, in three scripts, with translations in any Tanzil language.
- **Two interface languages**: English (the default) and Indonesian.
- **Offline use**: catalogs are fetched on demand and cached, so anything opened once also works offline.

## Install

### Requirements

- [mpv](https://mpv.io) for playback. It is required for Quranify streams, background sounds, speed control and accurate positions.
  - Debian/Ubuntu: `sudo apt install mpv`
  - Fedora: `sudo dnf install mpv`
  - Arch: `sudo pacman -S mpv`
  - macOS: `brew install mpv`
  - Windows: `winget install mpv`
- If mpv is missing, MP3Quran and local audio can play through `ffplay`, `mpg123` or `vlc`, with fewer controls.

### From GitHub Releases

Each release on the [Releases page](https://github.com/upiksaleh/quranify-go/releases) has a prebuilt archive for every platform, plus `checksums.txt` (SHA-256). Replace `<version>` with the release number without the leading `v`, for example `0.1.0`.

| Platform | Archive |
| --- | --- |
| Linux x86-64 | `quranify_<version>_linux_amd64.tar.gz` |
| Linux ARM64 | `quranify_<version>_linux_arm64.tar.gz` |
| macOS Intel | `quranify_<version>_darwin_amd64.tar.gz` |
| macOS Apple silicon | `quranify_<version>_darwin_arm64.tar.gz` |
| Windows x86-64 | `quranify_<version>_windows_amd64.zip` |
| Windows ARM64 | `quranify_<version>_windows_arm64.zip` |

Linux and macOS:

```sh
VERSION=0.1.0
OS=linux     # or darwin
ARCH=amd64   # or arm64
curl -fsSLO "https://github.com/upiksaleh/quranify-go/releases/download/v${VERSION}/quranify_${VERSION}_${OS}_${ARCH}.tar.gz"
curl -fsSLO "https://github.com/upiksaleh/quranify-go/releases/download/v${VERSION}/checksums.txt"
grep "_${OS}_${ARCH}.tar.gz" checksums.txt | sha256sum -c -   # on macOS: shasum -a 256 -c -
tar -xzf "quranify_${VERSION}_${OS}_${ARCH}.tar.gz" quranify
sudo install -m 0755 quranify /usr/local/bin/quranify
quranify --version
```

Windows (PowerShell):

```powershell
$Version = "0.1.0"
$Arch = "amd64"   # or arm64
Invoke-WebRequest "https://github.com/upiksaleh/quranify-go/releases/download/v$Version/quranify_$($Version)_windows_$Arch.zip" -OutFile quranify.zip
Expand-Archive quranify.zip -DestinationPath quranify
.\quranify\quranify.exe --version
```

Move `quranify.exe` to a folder on your `PATH` to run it from anywhere. On macOS, a downloaded binary may be quarantined; clear it with `xattr -d com.apple.quarantine quranify` if Gatekeeper blocks it.

### With Go

Go 1.27 or newer is needed.

```sh
go install github.com/upiksaleh/quranify-go/cmd/quranify@latest
# or, from a checkout
go build -o quranify ./cmd/quranify
```

To stamp a version, build with `-ldflags "-X github.com/upiksaleh/quranify-go/internal/buildinfo.Version=v1.0.0"`. `Commit` and `Date` in the same package are set the same way.

## Quick start

```sh
quranify                                    # open the full-screen interface
quranify --ui-lang id                       # the same, in Indonesian
quranify list-qari alafasy                  # find MP3Quran reciters
quranify play --reciter alafasy --surah 1   # play from the command line
quranify read 36 --ayah 1-12                # read verses with a translation
```

## Commands

| Command | What it does |
| --- | --- |
| `quranify`, `quranify tui` | Open the full-screen interface. Accepts `--backend` and `--ao`. |
| `list-qari [query]` | List or search MP3Quran reciters. Flags: `--lang eng\|ar`, `--complete`, `--json`, `--refresh`. |
| `list-quranify [type]` | List Quranify catalog metadata (reciters, surahs, collections, reciter-collections, stories, languages, help, blog, stats). Flags: `--map`, `--json`, `--refresh`. `--map` shows how the catalog maps to MP3Quran. |
| `download` | Download MP3Quran audio to `<out>/audio/<reciter>_<moshaf>_<slug>/NNN.mp3` with `meta.json`. Flags: `--reciter` (repeatable), `--moshaf`, `--all-moshafs`, `--surah 1,36,67-114`, `--collection`, `--out`, `--workers`, `--min-free-gb`, `--lang`, `--text`. Rerunning resumes; Ctrl+C stops cleanly. |
| `text` | Download Tanzil Arabic text and translations to `<out>/text` as `ayahs.json`, `surahs.json`, `quran.json` and `by-surah/NNN.json`. Flags: `--out`, `--translation` (any Tanzil id, repeatable). |
| `read <surah>` | Print a surah with shaping and translations. Flags: `--ayah`, `--translation`, `--no-translation`, `--plain`, `--width`. |
| `play` | Play MP3Quran recitations. Files already downloaded under `--local` are used first. Flags: `--reciter`, `--surah`, `--moshaf`, `--local`, `--repeat`, `--backend`, `--ao`, `--ambient`, `--ambient-file`, `--ambient-volume`. |
| `play-quranify` | Stream Quranify media: `--reciter X --surah N`, `--collection SLUG` or `--story NAME` (`--lang` picks the story language). Content behind the Quranify login exits with code 3. |
| `themes [name\|path]` | List built-in and custom themes, or show one theme with its validation warnings. `--preview` shows a colour sample. |
| `cache info\|clear\|refresh` | Inspect, clear or refresh cached catalogs. `--text` and `--ambient` include text and background sounds. |
| `completion` | Shell completion scripts for bash, zsh, fish and PowerShell. |

Keys while `play` or `play-quranify` run: `space` pause, `n`/`b` next and previous, `←`/`→` seek, `+`/`-` volume, `m` mute, `x` speed, `s` shuffle, `r` repeat, `a` background sound, `[`/`]` background volume, `c` clear the screen, `q` quit.

Exit codes: `0` success, `1` error, `2` usage error, `3` content needs a Quranify login.

### Global flags

| Flag | Environment | Meaning |
| --- | --- | --- |
| `--ui-lang en\|id` | `QURANIFY_LANG` | Interface language. Defaults to English. |
| `--offline` | `QURANIFY_OFFLINE=1` | Use cached data only and never touch the network. Streams and downloads are refused, local files still play. |
| `--theme` | `QURANIFY_THEME` | Theme id, name or `.toml` path. |
| `--no-mouse` | `QURANIFY_MOUSE=0` | Leave the mouse to the terminal so text can be selected. |
| `--no-media-controls` | `QURANIFY_MEDIA_CONTROLS=0` | Do not register MPRIS media controls. |
| `--no-rtl-shaping` | `QURANIFY_RTL=0` | For terminals that already shape Arabic. |
| `--arabic-script` | `QURANIFY_ARABIC_SCRIPT` | `simple`, `simple-clean` or `uthmani`. |
| `--no-harakat` | `QURANIFY_HARAKAT=0` | Hide vowel marks. |
| `--ayah-marker` | `QURANIFY_AYAH_MARKER` | `paren` (١) or `ornament` ﴿١﴾. |

Other environment variables:

- `QURANIFY_CONFIG_DIR` and `QURANIFY_CACHE_DIR` move the config and cache folders.
- `QURANIFY_CATALOG_URL` and `QURANIFY_AMBIENT_URL` point to other catalog and background-sound sources.
- `QURANIFY_COLORS` forces a colour profile: `truecolor`, `256`, `16` or `mono`. `NO_COLOR` is respected.
- `QURANIFY_ICONS=ascii` uses ASCII icons.
- `QURANIFY_TERM_BIDI` declares that the terminal handles bidirectional text.

## The interface

Run `quranify` in a terminal of at least 40×12. The layout adapts to four width classes, and the player bar uses six, five or one row depending on the height.

| Keys | Action |
| --- | --- |
| `1`–`6`, `F1`–`F6` | Home, Reciter, Surah, Collections, Library, Settings |
| `n` | Now playing: the reader beside the queue |
| `q` | Queue drawer |
| `Ctrl+P` | Palette. Searches everything; prefix `>` for commands, `@` reciters, `#` surahs, `:` verses |
| `/` | Filter the current list |
| `Tab`, `Enter`, `Esc` | Switch pane, open, go back |
| `[` `]` | Previous or next sub-tab (Collections, Library) |
| `p` `P` `x` | Play, play all, shuffle and play |
| `a` `A` | Add the item, or everything, to the queue |
| `f` | Favourite |
| `g` `o` `w` | Filter reciters by group, country or riwayah |
| `m` | Switch moshaf |
| `t` | Read the selected surah |
| `c` | Continue the last recitation (Home) |
| `space` | Play or pause |
| `←` `→` (`Shift`: 30 s), `,` `.` | Seek |
| `<` `>` | Previous or next track |
| `+` `-` | Volume |
| `M` | Mute |
| `V` | Speed |
| `T` | Sleep timer |
| `r` | Repeat mode |
| `s` | Shuffle upcoming tracks |
| `S` | Stop |
| `B` | Background sound: rain, river, campfire or a local file |
| `L` | Switch English and Indonesian |
| `Ctrl+T` | Next theme |
| `?` | Help |
| `Q`, `Ctrl+Q`, `Ctrl+C` | Quit |

In the reader, `[` `]` jump to the previous or next verse, `{` `}` open another surah, `t` cycles the display (Arabic, Indonesian, English) and `f` toggles following.

Following the active verse is an estimate. It is based on each verse's length and labelled "≈".

**Mouse.** Click to select, and click again or double-click to open. The wheel scrolls the list under the pointer. Drag the progress bar to seek, and use the player bar buttons. Hold Shift to select text, or start with `--no-mouse`.

**Media keys.** On Linux, quranify registers as an MPRIS player, so desktop media keys, the system media panel and `playerctl` can control it: play, pause, stop, next, previous, seek, position, volume and quit.

**Collections › MP3Quran.** Search the reciters, keep only complete moshafs (`l`), mark surahs with `Space` or a range with `e`, and download with `d` (`D` downloads the whole moshaf). Progress appears under Library › Downloads.

**Settings.** Edit the interface language, theme, terminal light/dark following, mouse, media controls, Arabic rendering, script, harakat, ayah marker, MP3Quran name language, download folder, parallel downloads and minimum free space. Changes are saved immediately.

## Data, caching and offline use

Catalogs are fetched when they are needed and kept in the cache folder: `$XDG_CACHE_HOME/quranify-go`, or the platform equivalent.

| Data | Source | Refreshed |
| --- | --- | --- |
| Quranify catalog | the published quranify-rs catalog snapshot | daily |
| Quranify reciter and collection pages | quranify.pro public pages, paced at 500 ms | daily |
| MP3Quran reciters | MP3Quran API v3 | daily |
| Tanzil text, translations and metadata | tanzil.net | monthly |
| Background sounds | quranify-rs recordings | kept |

How the cache behaves:

- A fresh entry is used directly.
- An expired entry is revalidated with ETag or Last-Modified.
- When the network fails, the cached copy is used and marked as stale.
- With `--offline`, only the cache is used.

`quranify cache info` shows what is cached and how old it is.

**Audio policy.**

- Quranify media is only streamed, with mpv's cache held in memory, and is never downloaded.
- quranify never calls the private Quranify API.
- Downloads come from MP3Quran.

## Configuration

Settings live in `$XDG_CONFIG_HOME/quranify-go/settings.json`, favourites and history in `library.json`, and custom themes in `themes/*.toml`. On first run, settings, library and themes from quranify-rs (`~/.config/quranify-dl`) are imported.

**Themes.** Six themes are built in. A custom theme is a TOML file in `themes/`; its id is the file name. It extends another theme (up to four levels) and overrides colour tokens, and an invalid file never stops quranify from starting: problems become warnings in the theme picker, in a notice at start-up and in `quranify themes`, which also reports text contrast below 4.5:1.

```toml
[meta]
name = "Dawn Violet"
extends = "laut-malam"       # base theme (default: malam-madinah)
kind = "dark"                # dark or light

[colors]                     # only the tokens you change
"bg.app" = "#120f1c"
accent = "#b48cf0"
"sel.bg" = { rgb = "#2e2450", ansi256 = 54 }

[colors.bar]                 # a nested table is a "bar." prefix
border = "#7d6fa8"

[hue]                        # optional monogram colours
list = ["accent", "gold", "info", "#e88fb0", "warn"]
```

Values are `#rrggbb`, `#rgb`, the name of another token, or `{ rgb, ansi256, ansi16 }`. A theme whose id matches a built-in one gets a `-custom` suffix unless `[meta] override = true`. The palette command "Reload custom themes" picks up edited files without a restart.

## Differences from quranify-rs

- The Quranify catalog is fetched and cached instead of being compiled into the binary.
- Every network source shares one cache, with revalidation, stale fallback and an offline mode.
- The interface is in English or Indonesian, switchable at runtime with `L`.
- The new `read` and `cache` commands, plus `--refresh`, `themes --preview` and shell completion.
- MPRIS media controls for desktop media keys.
- Offline mode keeps audio off the network: streams and downloads are refused, while downloaded files still play.
- The basmala is shown apart from the first verse.
- Uthmani pause marks are kept.
- English counts read naturally ("1 track", "2 tracks").
- The command palette searches reciters, surahs, verses and commands.
- Settings are written atomically, unknown keys are preserved, and volumes are remembered.
- Bursts of keys, from fast typing or key macros, are handled one key at a time.

## Development

```sh
gofmt -l .
go vet ./...
go test ./...
```

### CI and releases

The CI workflow runs on every push to `main` and on pull requests. It checks `gofmt`, runs `go vet` and `go test` on Linux (with `-race`), macOS and Windows, and cross-builds all six targets with `CGO_ENABLED=0`.

To cut a release, add an entry to `CHANGELOG.md`, then tag and push:

```sh
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0
```

The release workflow runs the tests, then GoReleaser builds Linux, macOS and Windows binaries for amd64 and arm64, embeds the version, commit and date, packs each with `README.md`, `LICENSE` and `CHANGELOG.md`, writes `checksums.txt` and publishes the GitHub Release with generated notes. Tags with a suffix such as `v0.2.0-rc.1` are marked as pre-releases.

To try it locally without publishing, install [GoReleaser](https://goreleaser.com/install/) and run `goreleaser release --snapshot --clean`; the archives appear in `dist/`.

Code layout:

- `cmd/quranify` is the entry point.
- `internal/cli` holds the commands.
- `internal/tui` is the interface.
- `internal/player` handles playback.
- `internal/mp3quran`, `internal/quranify` and `internal/text` are the data sources.
- `internal/cache` and `internal/httpx` handle networking.
- `internal/rtl` does Arabic shaping.
- `internal/theme`, `internal/config` and `internal/library` handle themes, settings and the library.
- `internal/i18n` holds the English and Indonesian strings.

## Attribution

- Audio: [MP3Quran](https://mp3quran.net) and [Quranify](https://quranify.pro); Quranify content © Quranify.
- Text and translations: [Tanzil](https://tanzil.net), under the Tanzil terms of use.
- Background sounds: rain by alex36917 (CC BY 4.0, edited by Porrumentzio for Blanket), river by gluckose (CC0) and campfire by inchadney (CC0).

## License

MIT
