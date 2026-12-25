# Changelog

Notable changes to apptray. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

### Added

- **Power menu.** A Power tab (`apptray -mode power`) with lock, suspend, hibernate, log
  out, reboot and shut down. The commands are chosen to suit the machine: systemd or
  elogind, i3 or sway, and hibernate only appears when there's swap on disk. Log out,
  Reboot and Shut down ask for a second Enter. Typing their names in Search finds them too.
- `[power]` in the config, to change an action's command or hide it with `off`.
- `APPTRAY_TIMINGS=1` prints where the time to open the window went.
- Benchmarks for startup and for each keystroke, run against a generated desktop.

### Changed

- **Much faster.** Apps, windows and saved state load in parallel while the GUI toolkit
  starts, and the `$PATH` scan waits until the window is up. Each keystroke redraws the list
  once rather than three times. In the benchmarks, the work before the window opens went
  from 37 ms to 4.5 ms, and a keystroke in Search from 4.6 ms to 0.26 ms.
- apptray talks to i3 and sway over their IPC socket, instead of starting `i3-msg` for each
  request. `i3-msg` is still the fallback.
- Fuzzy search finds the best placement of your letters: `code` matches the word Code in
  "Visual Studio Code" rather than letters scattered across it.
- `.desktop` files are read in parallel, and parsing stops at the end of the main section.

### Fixed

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
