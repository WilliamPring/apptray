# Configuring apptray

apptray reads `~/.config/apptray/apptray.conf` (or `$XDG_CONFIG_HOME/apptray/apptray.conf`)
each time it opens, so changes apply the next time you open it. Every section is optional;
add only what you want to change. [apptray.conf](../apptray.conf) in the repo is a
commented example to copy from.

```ini
[settings]
tabs = bottom
unfocus = close

[keys]
pin = alt+p

[theme]
name = nord

[groups]
Work = slack; zoom; code

[actions]
Do not disturb = dunstctl set-paused toggle
Do not disturb.status = dunstctl is-paused | grep -q true

[power]
lock = i3lock -c 000000
```

If a line has a problem, apptray skips it, keeps the default, and shows a notice at the top
of the window. Run `apptray` from a terminal to see which line it was.

- [Settings](#settings)
- [Keys](#keys)
- [Themes](#themes)
- [Groups](#groups)
- [Actions](#actions)
- [Power](#power)

## Settings

| Setting | Values | Default |
|---|---|---|
| `tabs` | `bottom` or `top`: where the tab bar goes | `bottom` |
| `unfocus` | `close` closes apptray when you click away, as rofi does; `stay` keeps it open | `stay` |
| `searchmode` | how names are ranked. `fuzzy` scores where your letters land (`thb` finds Thunderbird); `prefix` puts an exact name, then names that start with what you typed, ahead of other matches | `fuzzy` |

## Keys

Pin and tag can be moved, for example off keys your window manager already grabs:

```ini
[keys]
pin = alt+p          # default ctrl+s
tag = ctrl+shift+t   # default ctrl+t
```

A binding is one or more modifiers and a key, joined with `+`.

- **Modifiers:** `ctrl`, `alt`, `super`, `shift`. i3's `mod1` (Alt) and `mod4` (Super) work
  too. You need at least one of `ctrl`, `alt` or `super`, or the key would just type into
  the search box.
- **Keys:** a letter, a digit, or `f1` to `f12`.
- Your bindings take priority over built-in ones: `pin = ctrl+p` pins instead of moving up.
- `ctrl+z`, `ctrl+y`, `ctrl+v`, `ctrl+c`, `ctrl+x` and `ctrl+a` can't be used. The search
  box needs them for undo, redo, paste, copy, cut and select all.

i3 sees every key before apptray does. If your i3 config binds a key, apptray never gets
it, so pick a combination i3 doesn't use.

## Themes

```ini
[theme]
name = nord
```

To try a theme without editing the file, run `apptray -theme dracula`. With no `[theme]` you
get `dark`. `default` is Fyne's own look, which follows your desktop's light or dark setting.

| | |
|---|---|
| <img src="themes/dark.png" alt="dark" width="400"><br>`dark` | <img src="themes/light.png" alt="light" width="400"><br>`light` |
| <img src="themes/black.png" alt="black" width="400"><br>`black` | <img src="themes/catppuccin-latte.png" alt="catppuccin-latte" width="400"><br>`catppuccin-latte` |
| <img src="themes/catppuccin-mocha.png" alt="catppuccin-mocha" width="400"><br>`catppuccin-mocha` | <img src="themes/dracula.png" alt="dracula" width="400"><br>`dracula` |
| <img src="themes/gruvbox.png" alt="gruvbox" width="400"><br>`gruvbox` | <img src="themes/nord.png" alt="nord" width="400"><br>`nord` |
| <img src="themes/one-dark.png" alt="one-dark" width="400"><br>`one-dark` | <img src="themes/rose-pine.png" alt="rose-pine" width="400"><br>`rose-pine` |
| <img src="themes/solarized-dark.png" alt="solarized-dark" width="400"><br>`solarized-dark` | <img src="themes/solarized-light.png" alt="solarized-light" width="400"><br>`solarized-light` |
| <img src="themes/tokyo-night.png" alt="tokyo-night" width="400"><br>`tokyo-night` | |

### Your own colours

Any colour you set in `[theme]` overrides the named theme. Change one colour:

```ini
[theme]
name = gruvbox
accent = #fe8019
```

Or write a whole theme. Without a `name`, any colour you leave out comes from `dark`:

```ini
[theme]
mode = dark
background = #000000
surface = #161616
text = #e6e6e6
muted = #7a7a7a
accent = #e86a33
```

| Key | Colours |
|---|---|
| `mode` | `dark`, `light`, or `system` to follow the desktop |
| `background` | the window |
| `surface` | the search box |
| `text` | app names and what you type |
| `muted` | secondary text: subtitles, inactive tabs, the key hint. If it's too faint to read on `background` (below 4.5:1), apptray moves it toward `text` until it isn't |
| `accent` | the selected row, the active tab, stars, the search box outline |

Colours are `#rrggbb`, `#rgb` or `#rrggbbaa`.

## Groups

Groups show up in the Browse tab. You can make them from the window with `Ctrl+T`, or list
them here:

```ini
[groups]
Work = slack; zoom; code
Media = vlc; spotify
```

The names on the right are app IDs: the `.desktop` file name without `.desktop`. To see
them, run:

```sh
ls /usr/share/applications ~/.local/share/applications
```

A group adds to an app's own category rather than replacing it. With `Gaming = steam;
discord`, Discord appears under both Gaming and Internet.

## Actions

Commands of your own, with names. They're listed under Quick settings on the
[System tab](usage.md#system-quick-settings-and-power) and found in Search by name.

Unlike [`[power]`](#power), where the names are a fixed list apptray already knows (`lock`,
`reboot`...), the names here are yours: whatever you write before the `=` becomes the row's
title, and the command after it is what the row runs. apptray brings no commands of its own
for these, so each one has to be a program installed on your machine; the examples say which.

```ini
[actions]
# A toggle: .status says whether it's on (exit 0 = On, anything else = Off).
# Needs gammastep. On keeps the screen at 4000K until you turn it off (gammastep
# wants a location; 0:0 with the same day and night temperature means all the
# time). Off stops gammastep, which puts the colours back.
Night light = pkill -x gammastep || { gammastep -r -l 0:0 -t 4000:4000 >/dev/null 2>&1 & }
Night light.status = pgrep -x gammastep
Night light.words = warm; blue light; gammastep

# Needs dunst.
Do not disturb = dunstctl set-paused toggle
Do not disturb.status = dunstctl is-paused | grep -q true

# A choice: .active says whether this is the one in use (exit 0 = Active).
# Needs autorandr, with profiles saved as desk and laptop.
Monitors: desk = autorandr --load desk
Monitors: desk.active = autorandr --current | grep -qx desk
Monitors: laptop = autorandr --load laptop
Monitors: laptop.active = autorandr --current | grep -qx laptop

# A plain command: no state, started and left to run. Needs flameshot.
Screenshot = flameshot gui
```

| Line | Meaning |
|---|---|
| `Name = command` | what `Enter` runs. Required: the other lines go with one of these |
| `Name.status = command` | makes it a toggle. Exit status 0 shows On, anything else Off |
| `Name.active = command` | makes it one of a set of choices. Exit status 0 shows Active, anything else nothing |
| `Name.words = a; b` | other words Search finds it by, besides those in its name |

Commands run through `sh`, so pipes and `&&` work. The lines for one action can come in any
order, and the name is matched without regard to case. Actions are listed in the order
their first line appears.

A setting (an action with `.status` or `.active`) behaves a little differently from a plain
command:

- apptray waits up to two seconds for its command to finish, saying "Running Night light…"
  meanwhile; the window stays responsive. If the command fails in that time, apptray stays
  open and shows the last line it printed to stderr, so a toggle script should print its
  reason there and exit non-zero. A program that isn't installed shows up this way as
  `command not found`. A command still running after two seconds is left to run and counts
  as done: end a long-running program with `&`, as Night light does, to close at once.
- Its `.status` or `.active` command is run each time apptray opens, in the background, and
  again after `Shift+Enter`. Keep it quick: one that takes over a second is stopped, and the
  row shows no state.

A plain command is started without waiting, as an app is.

`[commands]` is read as another name for `[actions]`.

## Power

Each power action can run your own command, or be hidden with `off`:

```ini
[power]
lock = i3lock -c 1e1e2e -e
suspend = systemctl suspend-then-hibernate
hibernate = off
```

The actions are `lock`, `suspend`, `hibernate`, `logout`, `reboot` and `shutdown`, and
these names are fixed: apptray already has each action, with a title and a default command
that suits your system, so a line here only swaps the command (or hides it). A name it
doesn't know is skipped with a notice. To add something new, use [`[actions]`](#actions).
The aliases `poweroff`, `restart`, `sleep` and `exit` also work. Commands run through `sh`, so
`a && b` is fine. Log out, Reboot and Shut down still ask for a second Enter whatever command
you give them.

The defaults are listed in the [usage guide](usage.md#power).
