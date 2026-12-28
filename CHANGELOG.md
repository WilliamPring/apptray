# Changelog

Notable changes to apptray. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

### Added

- **Quick settings.** `[actions]` in the config gives your own commands names: night light,
  do not disturb, a monitor layout, a screenshot. They're listed on the System tab and found
  in Search by name. One with `.status` is a toggle and shows On or Off; one with `.active`
  is a choice and shows Active when in use. States are checked in the background once the
  window is up. `Shift+Enter` runs a setting and keeps apptray open. A setting whose command
  fails at once keeps apptray open with the reason.
- `-mode system` opens the System tab on its first row.

- **Power menu.** A Power tab (`apptray -mode power`) with lock, suspend, hibernate, log
  out, reboot and shut down. The commands are chosen to suit the machine: systemd or
  elogind, i3 or sway, and hibernate only appears when there's swap on disk. Log out,
  Reboot and Shut down ask for a second Enter. Typing their names in Search finds them too.
- `[power]` in the config, to change an action's command or hide it with `off`.
- `APPTRAY_TIMINGS=1` prints where the time to open the window went.
- Benchmarks for startup and for each keystroke, run against a generated desktop.

### Changed

- Needs Go 1.26 or newer to build. Fyne is updated to 2.8.5 and the `golang.org/x` libraries
  to current versions, which clears every advisory govulncheck reported against them.
- `apptray -version` reports the version it was really built from: the git tag, or for a
  build between tags the commit, marked `+dirty` with uncommitted changes. It said 1.0.0
  whatever you built.
- Every push and pull request is checked on GitHub Actions: gofmt, vet, the tests with the
  race detector, staticcheck and govulncheck.
- The Power tab is now **System**: Quick settings, then Session (the power actions), with
  headings only when both have rows. `-mode power` still works, and opens it on Lock screen.
- Secondary text (counts, subtitles, the key hint) is brightened where a theme's `muted`
  colour was too faint to read: Tokyo Night's was 2.7:1 against its background, now 4.5:1.
- An error from a failed launch keeps the row you tried selected.

- **Much faster.** Apps, windows and saved state load in parallel while the GUI toolkit
  starts, and the `$PATH` scan waits until the window is up. Each keystroke redraws the list
  once rather than three times. In the benchmarks, the work before the window opens went
  from 37 ms to 4.5 ms, and a keystroke in Search from 4.6 ms to 0.26 ms.
- apptray talks to i3 and sway over their IPC socket, instead of starting `i3-msg` for each
  request. `i3-msg` is still the fallback.
- Fuzzy search finds the best placement of your letters: `code` matches the word Code in
  "Visual Studio Code" rather than letters scattered across it.
- `.desktop` files are read in parallel, and parsing stops at the end of the main section.

### Removed

- Settings that were read but never did anything: `layout`, `font`, `fontsize`, `width`,
  `height`, `position`, `windowstyle`, `closeonselect`, `historysize`, and `[plugins]`. A
  config that still has them loads as before. `[commands]` is now read as `[actions]`.
- `>clipboard`. It listed a clipboard history that nothing ever recorded, so it was always
  empty; recording one would have kept every password copied from a password manager.
  `clipsize` goes with it, and `~/.config/apptray/clipboard_history.json`, if you have one,
  can be deleted.

### Fixed

- Running a quick setting froze the window for up to two seconds while apptray waited to
  see whether it failed. The wait is now in the background, with "Running …" in the window.
- A power action that was refused (hibernate not configured, polkit saying no) closed the
  window as if it had worked. apptray now waits briefly, hidden, and comes back with the
  reason.
- `searchmode = prefix` could rank an app found by a keyword above one whose name matched:
  `fox` put an app with the keyword "fox" above Firefox. Name matches come first again, as
  in fuzzy mode, and a trailing space no longer counts.
- `Exec=` lines are read as GNOME and rofi read them: single quotes group an argument
  (`sh -c 'cd ~/game && ./run.sh'`), and the spec's escapes are undone first, so the
  shortcuts Wine creates get their paths' backslashes right.
- A damaged `state.json` (a crash mid-save, a bad hand edit) or an applications folder it
  couldn't read stopped apptray from opening at all, silently when started from an i3 key, and
  a fullscreen game it had already taken out of fullscreen stayed that way. Now apptray opens
  and says what happened at the top of the window: the damaged file is kept as
  `state.json.bad-<date>-<time>` and a fresh one takes its place; an unreadable folder is
  skipped. The state file is flushed to disk before it replaces the old one.
- The Steam client's window was labelled with the name of a game, when that game's name
  sorts before "Steam" (its shortcut runs `steam` too), and showed up beside that game in
  Search. Windows now go to the app that matches them most surely, and a program that
  several apps run no longer counts.
- `~/.local/state/apptray/launch.log` grew forever. Past 1 MiB, the next launch now starts
  it afresh, keeping the most recent part in `launch.log.1`.
- Fuzzy search matched any query whose last letter started a word in the name, so `xyzf`
  offered Firefox.
- A `[Desktop Action]` section with `=` in its header could overwrite the app's own name
  and command.
- An empty search listed recent launches twice, along with a "Recent Apps" row that did
  nothing. The separate launch history (`~/.config/apptray/launch_history.json`) is gone;
  usage is tracked in `state.json` as before.
- `[theme] name = default` was ignored.
- The "press again" message for closing a game or rebooting stayed on screen after you
  moved to another row.

## 1.0.0

The first version: fuzzy app search, a window switcher for i3 and sway, a `>` command
runner, pins, tags and groups, usage-based ranking, fullscreen game handling, and 13 built-in
themes.
