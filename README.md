# apptray

**A launcher and window switcher for i3 and sway.**

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go 1.26+](https://img.shields.io/badge/go-1.26%2B-00ADD8.svg)](go.mod)
[![CI](https://github.com/WilliamPring/apptray/actions/workflows/ci.yml/badge.svg)](https://github.com/WilliamPring/apptray/actions/workflows/ci.yml)
[![i3 | sway](https://img.shields.io/badge/wm-i3%20%7C%20sway-555.svg)](docs/i3.md)

![apptray: switching to an open window, fuzzy search, finding an app by keyword, running a command, pinning and tagging an app](docs/demo.gif)

Press a key, type a few letters, hit Enter. If the app you typed is already open, apptray
takes you to its window. If it isn't, apptray starts it. It also covers the other things a
tiling desktop is missing: switching windows Alt-Tab style, running a command, and locking or
shutting down the machine.

It's a single binary, and nothing runs in the background. Each time you open it, it reads
your `.desktop` files and asks i3 for its windows.

## Features

- **Windows and apps in one list.** Type `fire` and you get the Firefox windows you already
  have, then Firefox itself.
- **A real window switcher.** Most recently used first, so `Enter` takes you back to the last
  window. Windows that want your attention are marked, and `Ctrl+Enter` pulls a window onto
  your workspace instead of taking you to it.
- **Fuzzy search that also reads descriptions.** `thb` finds Thunderbird; `patch` finds
  qpwgraph through its keywords.
- **A command runner.** Start with `>` for every program on your `$PATH`, like `dmenu_run`.
  `Shift+Enter` runs it in a terminal.
- **A power menu.** Lock, suspend, hibernate, log out, reboot and shut down. The ones that end
  your session ask for a second Enter.
- **Learns what you use.** Apps you open often move up, and you can pin and group the rest.
- **Plays well with games.** It gets fullscreen windows out of the way and puts them back
  when you're done.
- **Themes.** Nord, Dracula, Gruvbox, Catppuccin, Tokyo Night and more, or your own colours.

## Install

apptray is built with [Fyne](https://fyne.io), which needs a C compiler and the X11/GL
headers. On Arch:

```sh
sudo pacman -S --needed go gcc libxcursor libxrandr libxinerama libxi libxxf86vm mesa
git clone https://github.com/WilliamPring/apptray.git
cd apptray
go build -o ~/.local/bin/apptray .
```

The first build takes a few minutes while Fyne's C code compiles; after that it's quick.
Other distros need the same libraries under their own package names.

## Set up i3

Add this to `~/.config/i3/config` and reload with `$mod+Shift+c`:

```
for_window [class="^apptray$"] floating enable, border none, move position center

bindsym $mod+d       exec --no-startup-id ~/.local/bin/apptray
bindsym $mod+Tab     exec --no-startup-id ~/.local/bin/apptray -mode windows
bindsym $mod+Shift+d exec --no-startup-id ~/.local/bin/apptray -mode run
bindsym $mod+Shift+e exec --no-startup-id ~/.local/bin/apptray -mode power
```

Each key opens apptray in its mode, and pressing it again closes it. Press a different one
while apptray is open and it switches modes. sway takes the same lines.
[docs/i3.md](docs/i3.md) explains each line and covers games, urgency, several monitors and
troubleshooting.

## Usage

| Mode | Opens with | What's in it |
|---|---|---|
| Search | `apptray` | open windows, apps, your settings and commands, matched as you type |
| Windows | `apptray -mode windows` | every open window, most recent first |
| Browse | `apptray -mode browse` | apps by category, plus your own groups |
| System | `apptray -mode system` | your quick settings (night light, do not disturb...), then lock, suspend, hibernate, log out, reboot, shut down. `-mode power` opens it on Lock screen |
| Run | `apptray -mode run` | Search with `>` already typed |

`Tab` moves between tabs, and `Esc` closes apptray. Most keys you'd expect from rofi work too,
`Ctrl+N`/`Ctrl+P` included. The [usage guide](docs/usage.md) has the full key list, and a
table for anyone coming from rofi or dmenu.

## Configuration

apptray works with no config at all. To change something, create
`~/.config/apptray/apptray.conf` and add only what you need:

```ini
[theme]
name = nord

[keys]
pin = alt+p

[power]
lock = i3lock -c 1e1e2e
hibernate = off
```

Every option is described in [docs/configuration.md](docs/configuration.md), and
[apptray.conf](apptray.conf) is an annotated example.

## Themes

| | |
|---|---|
| <img src="docs/themes/nord.png" alt="nord" width="400"><br>`nord` | <img src="docs/themes/catppuccin-mocha.png" alt="catppuccin-mocha" width="400"><br>`catppuccin-mocha` |
| <img src="docs/themes/gruvbox.png" alt="gruvbox" width="400"><br>`gruvbox` | <img src="docs/themes/solarized-light.png" alt="solarized-light" width="400"><br>`solarized-light` |

Try one without touching your config: `apptray -theme dracula`. Thirteen come built in;
[see them all](docs/configuration.md#themes).

## Documentation

- [Usage](docs/usage.md): searching, switching windows, running commands, pins and groups, the
  power menu, and every key
- [Configuration](docs/configuration.md): the settings file, keys, themes, groups and power
  commands
- [i3 and sway](docs/i3.md): setup, fullscreen games, and what to do when something's off
- [Contributing](CONTRIBUTING.md): building, testing, benchmarks and the code layout
- [Changelog](CHANGELOG.md)

## License

[MIT](LICENSE) © William Pring
