# Changelog

All notable changes to this project are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project adheres to [Semantic Versioning](https://semver.org/). Release notes on GitHub are also generated from merged pull requests.

## [Unreleased]

## [1.3.2] - 2026-12-14

### Added

- **Signed MyGo Delta Auto-Updates (`mygo.json`, `.github/workflows/release.yml`)**: Enabled MyGo 1.0 signed `mygo.Updater` builds with Ed25519 verification (`update-*.json` manifests and `.delta` incremental updates), authenticated `GH_TOKEN` delta lookups in CI, and tag-only signing guards for manual `workflow_dispatch` runs.

### Fixed

- **Installer Asset Priority & `.delta` Exclusion (`internal/updater`)**: Replaced first-match asset selection in `FindAsset` with format priority scoring so Windows selects NSIS `setup.exe` over `portable.zip`, Linux selects `.deb` over `.tar.gz`, and macOS selects `.dmg` over internal update archives, while excluding `.delta` binary patches from fallback downloads.
- **Fail-Closed SHA-256 Verification & Cache Reuse (`internal/updater`, `internal/native`)**: Stopped silently skipping checksum verification when `SHA256SUMS.txt` is missing or unreachable, updated misleading verification copy, reused verified cached packages, and cleaned up stale cached version directories.
- **MyGo Version Normalization & Relaunch Safety (`internal/native`)**: Stripped the leading `v` prefix passed to `mygo.App.SetVersion` so MyGo `.delta` matching and crash-rollback checks align with `mygo.json` versions; guarded `mygo.App.Relaunch()` and Windows installers against busy tasks and unsaved edits with visible error feedback inside the update dialog.
- **System Proxy, Stall Protection & Update State Machine (`internal/updater`, `internal/native`)**: Routed update requests through `mygo/netproxy`, added HTTPS redirect checks on all endpoints, `ETag`/`If-None-Match` 304 caching, a 45s download stall timeout, 6-hour startup auto-check throttling, generation-guarded async updates, download retry controls, Show in Folder / platform install hints, and lightweight progress signal updates.

## [1.3.1] - 2026-12-13

### Fixed

- **Unified Scrollbar Clearance & Theme Styling (`internal/native`)**: Configured a sleeker global `ui.ScrollbarStyle` (`TrackWidth: 10`, `ThumbWidth: 5`, refined light/dark/high-contrast hover & active states) and consistently reserved right/bottom scrollbar gutters across every scrollable view and list (`settingsModal`, `updateModal` release notes, directory compare, sync & merge previews, 3-way merge alignment list, table & version compare views, remote file chooser, and picture scroll canvas) so overlay scrollbars never cover buttons, switches, badges, or metadata.
- **Pinned Preferences Header & Footer (`internal/native/workbench.go`)**: Moved the Preferences dialog title bar and bottom **Close** button outside the inner `ui.ScrollView` with responsive window-height clamping so they stay anchored and unobstructed while scrolling.
- **Missing Update & Media Localization Keys (`internal/i18n`, `internal/native`)**: Fixed raw/mismatched i18n keys in the Settings update section (`settings.autoCheckUpdates`, `settings.autoCheckUpdateHint`, `settings.includePrereleasesHint`, `update.lastChecked`), header update badge (`update.badgeNew`), and Media Compare equal pill (`dir.same`), and added source-scanning and UI layout regression tests (`TestAllSourceKeysExistInCatalog`, `TestSettingsModalScrollbarClearanceAndI18n`).

## [1.3.0] - 2026-12-13

### Added

- **In-App Updates (`internal/native/update_ui.go`, `internal/updater`)**: Added a dual-engine in-app updater that uses MyGo 1.0's built-in signed `mygo.Updater` (Ed25519 verification, `.delta` binary patches, `mygo.App.Relaunch()`, and rollback notices) when signing is configured, and falls back to verified in-app GitHub Releases downloads with streaming progress (`ui.ProgressBar`), `SHA256SUMS.txt` verification, Markdown release notes (`ui/markdown`), skip-version persistence, startup silent auto-check, menu/sidebar/header badges, and Settings switches (`autoCheckUpdates`, `includePrereleases`).
- **Command Palette (`Cmd+K` / `Ctrl+K`)**: Added a global native Command Palette powered by MyGo 1.0 `ui/command` for switching comparison modes, applying color palettes, toggling diff connectors, toggling the sidebar/options drawer, managing sessions, and checking for updates.
- **Diff Connectors Toggle**: Added an option in text/file comparison to toggle MyGo 1.0's native `DiffState.Connectors` curved change bands between unaligned diff panes.

### Changed

- **MyGo `v1.0.0-beta.11` Reactive UI Migration**: Upgraded `github.com/egoist/mygo` from `v0.11.1` to `v1.0.0-beta.11`, removed the legacy `onevra` dependency (extracting all used Lucide SVG icons into `internal/native/icons.go`), and migrated the entire desktop workbench to MyGo 1.0 retained reactive signals (`ui.Signal`, `ui.Memo`, `ui.Watch`, `ui.Effect`), typed `style` bundles, `s.Palette.*` / `s.LightDark` dual themes (`c.SetThemes` with system accessibility preferences), native hidden titlebar & macOS vibrancy / Windows Mica shell, collapsible resizable `ui.Split` sidebar, `ui.Sidebar`, `ui.SearchField`, reactive `ui.List`, `ui.Segmented`, `ui.Switch`, `ui.Dialog`, `ui.AlertDialog`, `ui.ToastViewport`, `ui.ContentTransition`, `DiffState.OnView` minimap repainting, GPU `s.ClipInset` image comparison slider, and `-tags mygo_nowebview` builds.
- **Controlled MyGo Patch**: Ported and refreshed the vendored editor diff patch to `patches/mygo-v1.0.0-beta.11-native.{patch,json}` with `DiffState.OnEdit` bidirectional buffer change hooks and `reactive.Untrack` center-column rendering.

## [1.2.0] - 2026-12-06

### Performance

- **Text Diffing, 3-Way Merge & Image Comparison**: Added line interning, compact triangular trace + linear-space bidirectional Myers, $O(N \log N)$ LIS patience diffing, and zero-alloc generation-stamped histogram matching in `internal/textcompare`; routed `internal/merge` through `textcompare.Myers` (~106x–167x faster on 2k–4k lines); and optimized `internal/picture` with direct `*image.RGBA` row-slice loops, scanline copies, `bytes.Equal` fast paths, and short-circuiting `Within`.
- **Directory, Table & Document Hot Paths**: Added cached visible directory row flattening in `internal/native` (`visibleDirectoryRows()`), bounded worker pool + size/`SameFile` short-circuits in `internal/compare`, pre-sized maps & stack `ColLetter` in `internal/table`, and linear-time RTF suffix scanning in `internal/doctext`.

### Fixed

- **14 Invariant & Edge-Case Bugs**: Fixed state restoration (`operations`), Turkish `İ` UTF-8 offset drift & tag injection (`htmlview`), snapshot length validation & trailing byte checks (`snapshot`), empty ZIP detection (`archive`), cross-aspect-ratio image corner handling (`picture`), unreadable subdirectory surfacing under filters (`compare`), directory merge target collision pre-validation (`dirmerge`), composite key escaping, `+Inf`/`NaN` tolerance, XLSX `<rPh>`/`inV` guards & duplicate sheet matching (`table`), unpaired UTF-16 surrogates (`document`), trailing-backslash `.reg` comments (`regfile`), strict SemVer parsing (`updater`), SSH config tab delimiters (`remote`), 16 MiB capture boundary & trailing JSON validation (`extend`), and unified PE resource lookup (`pever`). Documented in `docs/invariants.md`.

### Added

- **Property-Based Regression Suites & Benchmarks**: Added property-based test suites (`*_prop_test.go`) across 19 packages and micro-benchmarks (`bench_test.go`) across 7 packages.

### Changed

- **MyGo `v0.11.1` & Onevra `v0.2026.19` Upgrade**: Upgraded `github.com/egoist/mygo` from `v0.10.0` to `v0.11.1`, ported the controlled native patch (`patches/mygo-v0.11.1-native.{patch,json}`) with upstream `pairLastLines` and `shownLines` compatibility, and upgraded `github.com/oneo-me/onevra/source` to `v0.2026.19`.
- **Dependency Updates**: Bumped `github.com/cloudflare/circl` to `v1.6.3` (#7) and `github.com/klauspost/compress` to `v1.18.7` (#8) while keeping the vendored MyGo patch intact.
- **Codebase Consolidation**: Merged duplicate UI, i18n (`internal/i18n/native.go` folded into `i18n.go`), CLI, and comparison helpers.

## [1.1.0] - 2026-11-18

### Added

- **Interactive Diff Overview Minimap**: Added a clickable and draggable overview ruler beside split and scratch diff views powered by `DiffState.LineTop`, `ScrollY`, `SetScrollY`, and `ViewportHeight`, displaying color-coded insertion/deletion/modification markers, active hunk focus, and a theme-aware viewport lens.
- **Smoother Hunk Navigation & List UX**: Enabled `ScrollPastEnd` across file, scratch text, and ignore-blank-lines comparison views so trailing hunks scroll cleanly to the center; focused the active side editor via `DiffState.Focus()` on hunk navigation; added `ListState.MoveAnimation` (`160ms`) to directory and sync/merge preview lists; and used `TruncateStart()` for long paths in sync previews and the remote file chooser.

### Changed

- **MyGo `v0.10.0` Framework Upgrade**: Upgraded `github.com/egoist/mygo` from `v0.7.4` to `v0.10.0`, ported the controlled dual-side editing, external async comparison, center gutter, and rule-based comparison patches (`patches/mygo-v0.10.0-native.{patch,json}`), and adapted `difflayout` for upstream `eol` comparison mode.
- **Homebrew Cask Quarantine Handling**: Updated the Homebrew Cask tap script to run `xattr -dr com.apple.quarantine` in `postflight_steps` on macOS installs.

## [1.0.0] - 2026-11-04

### Added

- **Onevra Native UI Architecture & Workbench Shell**: Migrated the desktop interface to [Onevra](https://github.com/oneo-me/onevra) (`v0.2.1`) and [MyGo](https://github.com/egoist/mygo) (`v0.7.4`), adopting `sidebar.Shell` with native macOS traffic-light titlebar integration, responsive collapsible sidebar navigation, unified `components.Dialog`, `components.Tabs`, `components.Select`, `components.Slider`, and crisp Lucide vector icons across all modes.
- **5 Built-in Color Themes**: Added 5 curated workspace color schemes — **Classic Blue** (`classic`), **Emerald** (`emerald`), **Violet** (`violet`), **Graphite** (`graphite`), and **Warm Amber** (`amber`) — each adapting seamlessly to **Light**, **Dark**, or **System** appearance modes and persisted in `settings.json`.
- **Interactive Image Compare Slider**: Added a new **Slider** (`ImageCompare`) split-curtain comparison mode in Picture Compare alongside Side-by-Side, Overlay, Difference, Tolerance Map, and Replace Color, plus a smooth `components.Slider` control for 0–255 pixel tolerance adjustment.
- **Preferences Shortcut (`⌘,` / `Ctrl+,`) & Native Menu Bar**: Added global keyboard shortcut `⌘,` (`Ctrl+,`) and native macOS application menu items (**About GoCompare**, **Preferences…**, **Edit**, **Window**), plus a Keyboard Shortcuts reference card in Preferences.
- **About Dialog & Author Attribution**: Added a dedicated **About GoCompare** dialog accessible from the sidebar, Preferences, and application menu displaying version metadata, author (`jhzhang09`), MIT license badge, and quick links to the GitHub repository and issue tracker.

### Fixed

- **Badge & Pill Vertical Centering**: Fixed vertical text alignment inside `LEFT` / `RIGHT` / `BASE` side badges and status pills across all comparison views by replacing asymmetric vertical padding and explicit heights with centered flex rows (`AlignItems(ui.Center)` + `Shrink(0)`).
- **Safe Cross-Mode Switching with Editor Selection**: Cleared stale `editor.DiffState` and `editor.State` references when switching away from File Compare or Text Merge to prevent out-of-range slice bounds panics when previous editor lines were selected.

## [0.3.4] - 2026-11-02

### Added

- **One-Click Restore & Stack Reset**: Added on-demand **Restore** controls in both left/right pane headers (restoring a single side independently) and the top action toolbar (restoring both sides at once). Restoring resets the buffer back to its initial/saved baseline and clears the undo/redo stack, automatically hiding the Undo, Redo, and Restore buttons to return to a clean initial state.
- **Applied Change Highlighting & Center Badges**: Applied diff hunks and resolved modifications are now tracked against each side's baseline and visually highlighted across three linked views:
  1. Soft blue line background tint and gutter dot markers in the editor panes (`Backgrounds` & `GutterMarks`).
  2. Directional applied badges (`← ✓` for applied to left, `✓ →` for applied to right) in the center diff gutter (`LineBands`), with click-to-highlight support.
  3. Per-pane applied count pills (`N applied` / `已改 N 处`) in the pane headers, automatically cleared upon saving or restoring.

## [0.3.3] - 2026-11-02

### Added

- **Center Diff Gutter & Inline Hunk Actions**: Split views in File Compare and Text Compare now include a dedicated center diff column between the left and right editors. Each difference hunk renders an aligned visual connector band with prominent focus highlighting, click-to-focus navigation, and compact inline `←` / `→` buttons to apply any individual hunk to the left or right in place.
- **Per-Side & Cross-Side On-Demand Undo/Redo**: Added independent Undo/Redo controls in both the left and right pane headers as well as a chronological cross-side Undo/Redo stack in the top action toolbar (with `Cmd/Ctrl+Z` and `Cmd/Ctrl+Shift+Z` shortcuts). To keep the interface clean, Undo/Redo buttons appear only when modifications exist.
- **Remote Sources Across All Modes**: Extended the **Remote…** button and connection dialog to all dual-pane modes (File Compare, Directory Compare, Text Merge, Picture Compare, Table Compare, Media Tags, and Version/Registry Compare). Files can be picked directly from SFTP, SMB, FTP/FTPS, and WebDAV servers with unified authentication, host key verification, and password prompts.
- **Drag-and-Drop Auto-Fill**: All modules now support dragging and dropping files or folders from the desktop/file manager. Dropping onto either side capsule fills that path, dropping onto the empty view automatically fills empty slots, and dropping two items at once populates both left and right paths and starts comparison immediately. Drag-over visual feedback highlights drop targets in real time. Dropping a folder into File Compare automatically switches to Directory Compare, and Text Merge base and output paths also support drag-and-drop and browsing.
- **Media Tags Multi-Format & Extended Metadata**: Added tag inspection for FLAC (Vorbis Comment & Picture), M4A/MP4 (`ilst` atoms), WAV (`LIST/INFO` & embedded ID3), OGG/Opus and trailing ID3v1 tags, alongside extended fields (`Year`, `Track`, `Genre`, `Comment`, embedded cover art size and container format badge).
- **PE Metadata Inspection & Fallback Comparison**: PE version view now displays target architecture (`x86` / `amd64` / `arm64`), `ProductName`, `FileDescription`, `CompanyName`, `LegalCopyright`, file size and SHA-256 fingerprint. Valid PE binaries without an `RT_VERSION` resource (such as NSIS installer stubs or raw Go CLI executables) fall back to `ProductVersion`, `VS_FIXEDFILEINFO`, `RT_MANIFEST` or a deterministic `PE/<arch> (<sha256>)` identifier instead of failing.
- **Registry Diff Classification & Pagination**: Registry comparison now supports `REGEDIT4` exports, case-insensitive key/value matching per Windows semantics, empty/deleted key detection, `Left only` / `Right only` / `Modified` badges (without leaking values) and 50-item pagination.
- **Windows Installer Version Resource**: Configured `resources/installer.nsh` so NSIS installers (`gocompare-setup-*.exe`) embed standard Windows `RT_VERSION` metadata.

### Improved

- **Focus Preservation & Smooth Scroll on Hunk Apply**: Applying a difference hunk (`← Apply to Left` / `Apply to Right →` or via the center diff gutter) now automatically advances focus and line selection highlight to the next remaining hunk instead of clearing focus or jumping back to the top of the file, while synchronizing carets across both editors and keeping the viewport scroll stable.

## [0.3.2] - 2026-11-01

### Added

- **Table Compare Sheet Tabs & Pagination**: Multi-sheet workbooks now render an interactive sheet selector tab bar with per-sheet difference counts and an "All sheets" overview. Large diff lists support page-by-page navigation (50 diffs/page) with Previous/Next controls.
- **Side-by-Side Cell Diff Cards**: Changed cells display side-by-side in Left and Right cards with natural multiline wrapping and explicit empty indicators, replacing unreadable escaped single-line text dumps.
- **Excel Cell Coordinates**: Cell positions are reported in standard notation (e.g. `Cell B1 (Row 1, Col 2)`) rather than 0-based index strings.

### Fixed

- **Table Compare Sheet Alignment**: Multi-sheet files now match sheets by name rather than physical index, preventing cascaded misalignments and false differences when sheet ordering differs or sheets are added/deleted. Single-sheet comparisons retain flexible cross-name comparison.

## [0.3.1] - 2026-11-01

### Changed

- **Open Merge Window** now sits in the action toolbar right after **Reset**, in File Compare and Text Merge only. It no longer appears twice in Text Merge, and is gone from modes that cannot merge text (scratch text, folders, tables, pictures, media tags, versions), where it always failed.
- **Diff Options** and its drawer appear only in modes that have options (Text Compare, File Compare, Folder Compare), so the other modes no longer show an empty bar. The open/closed state is kept when switching modes.
- Text Merge shows the base file, output path and **Save output** in one row under the left/right paths, independent of the options drawer.
- File Compare shows its options (ignore whitespace, ignore blank lines, wrap, inline diff) before any files are loaded, so they can be set up front and the layout no longer jumps after comparing.

## [0.3.0] - 2026-11-01

### Added

- Remote files in File Compare: the new **Remote…** button next to each path opens a connection dialog for SFTP, SMB, FTP/FTPS and WebDAV. Type in host and user, or optionally import an SFTP host from `~/.ssh/config`; SMB shares can be picked from a list. SFTP signs in with a password, a private key (passphrase-protected keys are supported), ssh-agent or the default `~/.ssh/id_*` keys, and connection errors are explained in plain language. Host key algorithms are negotiated from the key types already in known_hosts, as OpenSSH does, so a host registered only with ed25519 no longer fails as "key mismatch" when the server also offers ECDSA, connect, then browse folders and double-click a file; with the other side filled, the comparison loads right away. Recent connections are remembered without passwords; a remembered folder is reused only for the same connection, and the dialog falls back to the start folder if it no longer exists. Remote URLs typed into the path field keep working, including S3, Dropbox, OneDrive and SVN. Passwords stay in memory only and are removed from the field, title and saved sessions. Unknown SSH host keys open a fingerprint dialog and are added to `~/.ssh/known_hosts` only after you trust them. Saving re-reads the remote file and refuses to overwrite changes made by someone else; Save As writes local files.
- Remote folders in Folder Compare: **Remote…** also appears in folder mode and picks a folder over SFTP, SMB, FTP/FTPS or WebDAV; either side, or both, can be remote. SFTP and SMB reuse one connection for the whole scan, and only same-size files are downloaded to compare contents. Opening a file from the result opens the remote file; a file present only on the local side opens an empty remote buffer that is created on save. Sync, folder merge and undo stay local-only and are disabled while a side is remote.
- Previous/Next Difference now highlight the whole change and show "2 / 7" in the toolbar and the status bar, so the jump is easy to follow.

## [0.2.0] - 2026-11-01

### Added

- Table Compare (F12): CSV, TSV, Excel (.xlsx) and HTML table comparison (`internal/table`). The CLI `table` command supports composite keys, column mapping and numeric tolerance; the Native GUI mode aligns by row number.
- Directory Merge (F10): Two-way and three-way directory merge with text conflict markers (`internal/dirmerge`, CLI `dirmerge`, GUI preview panel). Binary and delete/modify conflicts are written as `<path>.left` / `<path>.right` instead of placeholder files.
- Remote Storage Protocols (F17 & F18): FTP, FTPS (explicit TLS), SFTP, SMB2/3, WebDAV, AWS S3 SigV4, Dropbox, OneDrive and an SVN HTTP subset (`internal/remote`, CLI `remote [--timeout] [--known-hosts] [--identity]`). SFTP runs over SSH and only connects to hosts already listed in known_hosts; it authenticates with the URL password, ssh-agent or a private key. SMB uses NTLMv2 with `smb://[domain;]user:pass@host/share/path`. `webdav+https`, `s3+https` and `svn+https` select HTTPS; WebDAV and SVN accept Basic credentials.
- Archive Management (F19): Zip read/write/pack, tar.gz read-only, archive content comparison (`internal/archive`, CLI `archive`). `pack` never overwrites an existing output file.
- Contentless Directory Snapshot (F20): Fast snapshot creation and offline comparison (`internal/snapshot`, CLI `snapshot`). `create` never overwrites an existing snapshot file.
- Document Text Extraction (F21): docx, RTF and PDF text extraction (`internal/doctext`, CLI `doctext`). PDF text comes only from text-showing operators in content streams, including FlateDecode streams; font, image and other non-content streams are skipped. File comparison opens docx and PDF as read-only extracted text; RTF stays editable source, and merges reject extracted documents.
- Software Update Checker (F28): In-app and CLI update checks against GitHub Releases with SemVer precedence (pre-releases included) and whole-word platform asset matching that picks the desktop installer in the app and the CLI archive in the CLI (`internal/updater`, CLI `check-update`, Native GUI Settings). The in-app check runs alongside other work without interrupting it.
- Permission Comparison (F30): Unix mode, owner and group inspection and diffing (`internal/acl`, CLI `acl`). Windows ACLs are reported as unsupported.
- Homebrew tap: `brew install --cask jhzhang09/tap/gocompare` for the desktop app (also links a `gocompare` command) and `brew install jhzhang09/tap/gocompare-cli` for the CLI on macOS and Linux. Stable releases update the tap automatically.

### Fixed

- macOS install instructions no longer use Homebrew's removed `--no-quarantine` option or the right-click → Open bypass that macOS 15 dropped.

## [0.1.0] - 2026-11-01

First public release.

### Added

- Native desktop workspace with text, file, folder, three-way merge, picture, media tag and version/registry comparison.
- `gocompare-cli` with stable exit codes, folder sync with preview, backups, journal, rollback and undo, and Git `difftool`/`mergetool` support.
- Picture tolerance map, background color replacement and per-side flipping.
- English, Simplified Chinese and Traditional Chinese UI.
- `--version` for both executables; release builds embed the tag version.
- Release workflow that publishes installers, CLI archives, checksums and build provenance attestations.

### Fixed

- Ignoring blank lines no longer rewrites the editable buffers or loses unsaved edits.
- Undoing a sync refuses to overwrite or delete files changed after the sync.
- Case-only name collisions on case-insensitive file systems are rejected before sync.
- Merges treat a missing final newline as a change; merge output can be saved repeatedly.
- `.reg` exports in UTF-16 with continued hex lines and ID3v2.4 tags are parsed correctly.

[Unreleased]: https://github.com/jhzhang09/gocompare/compare/v1.3.2...HEAD
[1.3.2]: https://github.com/jhzhang09/gocompare/compare/v1.3.1...v1.3.2
[1.3.1]: https://github.com/jhzhang09/gocompare/compare/v1.3.0...v1.3.1
[1.3.0]: https://github.com/jhzhang09/gocompare/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/jhzhang09/gocompare/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/jhzhang09/gocompare/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/jhzhang09/gocompare/compare/v0.3.4...v1.0.0
[0.3.4]: https://github.com/jhzhang09/gocompare/compare/v0.3.3...v0.3.4
[0.3.3]: https://github.com/jhzhang09/gocompare/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/jhzhang09/gocompare/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/jhzhang09/gocompare/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/jhzhang09/gocompare/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/jhzhang09/gocompare/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/jhzhang09/gocompare/releases/tag/v0.1.0
