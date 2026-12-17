# apptray

A small rofi-style application launcher written in Go, for Arch Linux (X11 / i3).
Type a few letters, press Enter, and your app opens.

![apptray demo: fuzzy search, a search by keyword, the Run tab, switching tabs, opening a category, pinning an app and tagging it into a new group](docs/demo.gif)

- **Fuzzy search**: `fire` finds Firefox, `low` finds LibreOffice Writer
- **Learns what you use**: the apps you open most rise to the top
- **Search by what an app does**, like rofi: `patch` finds qpwgraph, `browser` finds Firefox
- **Four tabs**: Search, Run (any command, like dmenu_run), Categories and Power
- **Run anything**: type a command and press Enter; `Shift+Enter` opens it in a terminal
- **Pin your favorites** with `Ctrl+P`: they sit at the top, starred
- **Tag apps into your own groups** with `Ctrl+T`, from the window itself
- **Rebind the keys** in a config file if they clash with i3
- **Themes**: Nord, Dracula, Gruvbox, Catppuccin and more, or your own colours
- **Keyboard first**, and `Esc` always backs out one step

## Install

```bash
sudo pacman -S go gcc libxcursor libxrandr libxinerama libxi libxxf86vm mesa
go build -o ~/.local/bin/apptray .
```

The first build takes a few minutes, because Fyne (the GUI toolkit) compiles C code. Later
builds are fast. Build on the machine you run on; the binary is not committed.

## Use with i3

Add to `~/.config/i3/config`, then reload it with `$mod+Shift+c`:

```
# apptray: a floating, centred popup, like rofi
for_window [title="^apptray$"] floating enable, border none, resize set 600 400, move position center
bindsym $mod+d exec --no-startup-id ~/.local/bin/apptray

# optional: open straight on another tab
bindsym $mod+Shift+d exec --no-startup-id ~/.local/bin/apptray -mode run
bindsym $mod+Shift+p exec --no-startup-id ~/.local/bin/apptray -mode power
```

- If `$mod+d` already opens dmenu or rofi, comment out that line, or pick another key.
- Don't put it on `$mod+Shift+e`: by default i3 uses that key to exit i3.
- The `^…$` anchors make the rule match apptray's window only, not a browser tab with
  "apptray" in its title.
- `-mode` takes `search`, `run`, `categories` or `power`.

## Keys

| Key | What it does |
|---|---|
| type | filter the list |
| `↑` `↓` | move the selection |
| `Enter` or click | open the app, run the command, or go into the category |
| `Shift+Enter` | run the command in a terminal |
| `Tab` / `Shift+Tab` | next / previous tab (`←` `→` too, when the search box is empty) |
| `Ctrl+P` | pin or unpin the selected app ([rebindable](#settings-file)) |
| `Ctrl+T` | tag the selected app into a group ([rebindable](#settings-file)) |
| `Esc` | back one step: clear the search, leave the category, back to Search, then close |

Apps you open often, and recently, rank higher: with an empty search they come first (after
your pins), and when two apps match what you type about equally well, the one you use wins.
A good name match always beats usage, though, so a rarely used app is never buried.

Typing matches app names first, letters in order (`fire`, `lw`). After those come apps
whose description contains what you typed: their generic name ("PipeWire Graph"), their
keywords ("Patchbay"), their categories ("Audio") or the program they run (`code`). This is
the information rofi searches, read from each app's `.desktop` file.

## Running commands

Anything you type in Search can also be run as a command: the last row is always
`Run: what you typed`. When no app matches, it's the only row, so typing `xrandr --auto`
and pressing Enter runs it, as in dmenu.

The **Run** tab is for commands. It lists the ones you ran recently first, then every program
on your `$PATH`, matched as you type. Commands run through `sh`, so pipes, quotes, `~` and
`$VARS` work as in a terminal.

**`Shift+Enter`** runs the command inside a terminal: for programs that draw in one, like
`htop` or `nvim`, which would otherwise run with no window. apptray uses `$TERMINAL` if you
set it, otherwise the first terminal it finds (alacritty, kitty, foot, wezterm,
xfce4-terminal, gnome-terminal, konsole, xterm). Apps whose `.desktop` file says
`Terminal=true` always open in a terminal.

The 50 most recent commands are kept in `~/.local/state/apptray/state.json`, with pins and
tags.

## Pins and tags

**Pin** an app with `Ctrl+P` and it moves to the top of the Search tab with a ★, so the
apps you use every day are one Enter away. Press `Ctrl+P` again to unpin.

**Tag** an app with `Ctrl+T`. The search box becomes a group picker: choose an existing
group, or type a new name and press Enter. The group appears in the Categories tab. A tag
adds a group without taking the app out of its own category, so Firefox tagged "Work"
still shows under Internet. To remove a tag, press `Ctrl+T` on the app and choose that
group again.

Pins, tags and when you last opened each app are saved as you go, in
`~/.local/state/apptray/state.json`.

## Themes

Pick a theme in the [settings file](#settings-file):

```ini
[theme]
name = nord
```

To try one without editing anything, run `apptray -theme dracula`.

| | |
|---|---|
| <img src="docs/themes/dark.png" alt="the dark theme" width="400"><br>`dark` | <img src="docs/themes/light.png" alt="the light theme" width="400"><br>`light` |
| <img src="docs/themes/black.png" alt="the black theme" width="400"><br>`black` | <img src="docs/themes/catppuccin-latte.png" alt="the catppuccin-latte theme" width="400"><br>`catppuccin-latte` |
| <img src="docs/themes/catppuccin-mocha.png" alt="the catppuccin-mocha theme" width="400"><br>`catppuccin-mocha` | <img src="docs/themes/dracula.png" alt="the dracula theme" width="400"><br>`dracula` |
| <img src="docs/themes/gruvbox.png" alt="the gruvbox theme" width="400"><br>`gruvbox` | <img src="docs/themes/nord.png" alt="the nord theme" width="400"><br>`nord` |
| <img src="docs/themes/one-dark.png" alt="the one-dark theme" width="400"><br>`one-dark` | <img src="docs/themes/rose-pine.png" alt="the rose-pine theme" width="400"><br>`rose-pine` |
| <img src="docs/themes/solarized-dark.png" alt="the solarized-dark theme" width="400"><br>`solarized-dark` | <img src="docs/themes/solarized-light.png" alt="the solarized-light theme" width="400"><br>`solarized-light` |
| <img src="docs/themes/tokyo-night.png" alt="the tokyo-night theme" width="400"><br>`tokyo-night` |  |

`default` (not shown) is Fyne's own look and follows your desktop's light or dark setting.
It's what you get with no `[theme]` at all.

### Your own theme

Any colour line in `[theme]` overrides the theme you named, so you can tweak one colour or
write a whole theme yourself:

```ini
[theme]
name = gruvbox
accent = #fe8019       # gruvbox, but with an orange accent
```

```ini
[theme]
name = custom          # optional: no name means you start from the default look
mode = dark
background = #000000
surface = #161616
text = #e6e6e6
muted = #7a7a7a
accent = #e86a33
```

| Setting | What it colours |
|---|---|
| `mode` | `dark` or `light` overall; `system` follows your desktop |
| `background` | the window |
| `surface` | the search box, the tab buttons, the lines between rows |
| `text` | app names and the search text |
| `muted` | the lighter text: counts, subtitles, the key hint |
| `accent` | the selected row, the active tab and the search box outline |

Colours are written `#rrggbb`, `#rgb`, or `#rrggbbaa` (with transparency). Text on the
active tab turns black or white by itself, whichever reads better on your accent.

## Settings file

Everything here is optional. Create `~/.config/apptray/apptray.conf` with only the parts
you want; apptray reads it each time it opens.

```ini
[settings]
tabs = bottom          # or "top"
unfocus = close        # close when you click away, like rofi; "stay" keeps it open

[keys]
pin = alt+p            # default ctrl+p
tag = ctrl+shift+t     # default ctrl+t

[theme]
name = nord            # see Themes above

[groups]
Work = slack; zoom; code
Media = vlc; spotify
```

**`[keys]`** moves pin and tag off keys that i3 (or anything else) grabs first. A binding
is modifiers and a key joined with `+`:

- **Modifiers:** `ctrl`, `alt`, `super` and `shift`. i3's names `mod1` (Alt) and `mod4`
  (Super) also work. At least one of ctrl, alt or super is needed, or the key would just
  type into the search box.
- **Keys:** a letter, a digit, or `f1`–`f12`.
- If your i3 `$mod` is Alt or Super, i3 takes `$mod+` keys before apptray sees them, so
  pick a combination i3 doesn't use.
- `ctrl+z`, `y`, `v`, `c`, `x` and `a` are not allowed: the search box uses them for undo,
  redo, copy, cut, paste and select all.

A binding apptray can't read is skipped, the default is kept, and the window says the config
has a problem. Run `apptray` in a terminal to see which line.

**`[theme]`** picks the colours: see [Themes](#themes).

**`[groups]`** defines groups by hand. The names on the right are app IDs: the `.desktop`
filename without `.desktop` (to list them, run `ls /usr/share/applications
~/.local/share/applications`). Unlike tags added in the window, a group defined here
*replaces* the app's own category.

## When an app is missing

apptray lists the apps in every `applications` folder the freedesktop spec names:
`~/.local/share`, each folder in `$XDG_DATA_DIRS` (`/usr/local/share` and `/usr/share` by
default), plus the Flatpak and Snap folders, so those apps show up even if your session never
added them to `$XDG_DATA_DIRS`. Apps marked `NoDisplay` or `Hidden`, and settings panels,
are left out on purpose.

## When an app does not open

Each launch is logged, along with the app's own output, to
`~/.local/state/apptray/launch.log`:

```bash
tail -n 30 ~/.local/state/apptray/launch.log
```

## Development

```bash
go run .                  # build and run
go test ./...             # run the tests
```

The packages without a GUI (`desktop`, `search`, `config`, `store`, `spawn`, `launcher`) need nothing
but Go, so their tests also run on macOS.

The demo GIF and the theme screenshots are recorded by a test, which drives the real window
headlessly. Re-record them after changing the UI or adding a theme (themes live in
`internal/config/theme.go`):

```bash
APPTRAY_DOCS=docs go test ./internal/ui -run TestDocs
```

```
main.go                 wiring only
internal/desktop/       parse and scan .desktop files, launch apps
internal/spawn/         start programs detached, terminals, programs on $PATH
internal/search/        fuzzy matching
internal/config/        ~/.config/apptray/apptray.conf
internal/store/         pins, tags and run history made in the window
internal/launcher/      the rows each tab shows (no GUI imports)
internal/ui/            the Fyne window
```

[PLAN.md](PLAN.md) is the learning roadmap; [GUIDE.md](GUIDE.md) walks through the step in
progress.
