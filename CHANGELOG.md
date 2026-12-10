# Changelog

## Unreleased

- GitHub Actions run formatting, vet and tests on Linux, macOS and Windows for every push and pull request, and cross-build all targets.
- Pushing a `v*` tag publishes a GitHub Release with archives for Linux, macOS and Windows on amd64 and arm64, and a SHA-256 checksums file.
- `quranify --version` also shows the commit and build date of release builds.
- The module is now `github.com/upiksaleh/quranify-go`, the command is `quranify`, and environment variables use the `QURANIFY_*` prefix.
- Configuration and cache live in the `quranify-go` folders, separate from the `quranify-dl` folders of quranify-rs.

First release of quranify-go, a Go port of quranify-rs.

### Added

- Full-screen interface:
  - Home, Reciter, Surah, Collections (collections, groups, stories, MP3Quran, catalog browser), Library (library, queue, downloads) and Settings.
  - Now Playing with a reader that follows the recitation approximately.
  - Queue drawer, command palette, help, theme picker with live preview and background-sound picker.
  - Mouse support and a responsive layout down to 40×12.
  - Screens, colors, keys and mouse behavior match quranify-rs at every size; the top bar reads quranify.
- MPRIS media controls on Linux.
- Commands: `list-qari`, `list-quranify`, `download`, `text`, `read`, `play`, `play-quranify`, `themes`, `cache`, `completion`.
- English and Indonesian interface, chosen with `--ui-lang`, `QURANIFY_LANG` or the settings, and switchable at runtime with `L`.
- The Quranify catalog is fetched on demand instead of being bundled.
- A shared cache for catalogs, pages, text and background sounds, with ETag and Last-Modified revalidation, stale fallback and `--offline`.
- Settings, library and custom themes from quranify-rs are imported on first run.

### Changed compared with quranify-rs

- Offline mode never uses the network for audio. Streams and downloads are refused, and downloaded files still play.
- The basmala is shown separately from the first verse, and Uthmani pause marks are kept.
- English counts use singular forms.
- Settings files are written atomically, and unknown keys are preserved.
- Keys that arrive together, from fast typing or macros, are handled one by one.
