# workflow-orchestrator

A window switcher, app launcher and command runner for i3, written in Go.
Press one key, type a few letters, press Enter: you're on the window you wanted, or the app
you wanted is opening.

![workflow-orchestrator demo: switching to an open window, fuzzy search, finding an app by keyword, running a command, pinning an app and tagging it into a group](docs/demo.gif)

- **Fuzzy search**: `fire` finds Firefox, and if Firefox is already open it offers to switch
  to it before opening another
- **Switch windows**: a Windows tab lists every open window, most recent first, so `Enter`
  on its own takes you back to the last one, like Alt-Tab
- **Search by what an app does**, like rofi: `patch` finds qpwgraph, `browser` finds Firefox
- **Run anything**: start with `>` to run a command, like dmenu_run; `Shift+Enter` runs it
  in a terminal
- **Learns what you use**: the apps you open most rise to the top
- **Pin and tag** apps from the window itself, into groups of your own
- **Keyboard first**, with rofi's keys (`Ctrl+N`/`Ctrl+P`), and every binding of ours can
  be moved off the keys i3 uses
- **Themes**: Nord, Dracula, Gruvbox, Catppuccin and more, or your own colours

## Install

```bash
sudo pacman -S go gcc libxcursor libxrandr libxinerama libxi libxxf86vm mesa
go build -o ~/.local/bin/workflow-orchestrator .
```

The first build takes a few minutes, because Fyne (the GUI toolkit) compiles C code. Later
builds are fast. Build on the machine you run on; the binary is not committed.

## Use with i3

The full guide, with the toggle key, urgency, games, sway and fixes for common problems, is
[docs/i3.md](docs/i3.md). The minimum is below.

Add to `~/.config/i3/config`, then reload it with `$mod+Shift+c`:

```
# workflow-orchestrator: a floating, centred popup, like rofi
for_window [class="^workflow-orchestrator$"] floating enable, border none, move position center
bindsym $mod+d exec --no-startup-id ~/.local/bin/workflow-orchestrator

# optional: open straight on windows only, or as a command runner
bindsym $mod+Tab exec --no-startup-id ~/.local/bin/workflow-orchestrator -mode windows
bindsym $mod+Shift+d exec --no-startup-id ~/.local/bin/workflow-orchestrator -mode run
```

- Only one workflow-orchestrator is ever open. Pressing an workflow-orchestrator key while it is open switches it to
  that mode (`$mod+Tab` over Search goes to Windows), or closes it if it already shows that
  mode, so `$mod+d` both opens and closes it, as with rofi.
- If `$mod+d` already opens dmenu or rofi, comment out that line, or pick another key.
- The `^…$` anchors make the rule match workflow-orchestrator's window only, not a browser tab with
  "workflow-orchestrator" in its title.
- workflow-orchestrator sizes its own window to show whole rows, so the rule doesn't resize it.
- `-mode` takes `search` (the default), `windows`, `browse`, or `run`, which is Search with
  `>` already typed.
- Window switching works under i3 and sway. Elsewhere workflow-orchestrator is an app launcher and
  command runner, and the Windows tab says why it is empty.

### Games and fullscreen windows

i3 draws nothing over a fullscreen window, so workflow-orchestrator steps in: opened from a fullscreen
window, it takes that window out of fullscreen while it is open, and puts fullscreen back
when you close it or switch to another workspace. When what you chose ends up on the
game's workspace (`Ctrl+Enter`, or starting an app), fullscreen stays off so it doesn't
cover it: press `$mod+f` when you're done. The game is resized each time, which a few games
show as a flash.

It also helps to give games a workspace of their own, in your i3 config:

```
# switching away is just changing workspace (Proton/Steam games are steam_app_<id>)
assign [class="^steam_app_"] 9
```

- With the game on workspace 9, `workflow-orchestrator -mode windows` or typing `brave` in Search takes
  you to Brave's workspace, and `$mod+9` brings you back.
- If no i3 key works at all while you play, the game has grabbed the keyboard, and nothing
  reaches i3, workflow-orchestrator included. Run it in borderless or windowed-fullscreen mode, or
  under gamescope.

## Switching windows

![the window switcher: each row shows the app, then what the window shows, and its workspace; Steam is badged "needs you"; the current window is last; Tab moves down; typing "notes" and "dota" filters](docs/windows.gif)

Bind `workflow-orchestrator -mode windows` to `$mod+Tab` and it is a window switcher:

- **One row per window, app first**: "Firefox  Release notes", with the app's own name and
  the " - Mozilla Firefox" trimmed off the title. A Steam game shows by its name.
- **Most recently used first**, the window you are in last, so **`Enter` straight away goes
  back to the previous window**, like Alt-Tab. `Tab` moves down the list.
- **"needs you"** marks a window asking for attention (a Steam message, a Slack mention).
  It doesn't jump the queue; `Ctrl+G` takes you to it from anywhere in workflow-orchestrator.
- **`Ctrl+Enter` brings the window to you**: it moves onto the workspace you are on, instead
  of you going to it. Handy for pulling a browser next to your editor, or a window out of the
  scratchpad.
- **`Ctrl+1`–`Ctrl+9`** switch to the numbered row; **`Shift+Delete`** closes the selected
  window. Closing a game takes a second press, since its progress may not be saved.
- Type to filter by app or title.

**In Search**, type an app that is already open and its windows sit right above it: `Enter`
takes you to the Firefox you already have, `↓` `Enter` opens another. An empty Search is just
your apps.

workflow-orchestrator asks i3 for its windows (`i3-msg -t get_tree`, or `swaymsg` under sway) each time it
opens, so there is nothing to run in the background.

## Searching and running commands

![searching: fuzzy matching finds Thunderbird from "thb"; "patch" finds qpwgraph by its keywords; ">top" lists matching programs to run](docs/search.gif)

Typing matches app names first, letters in order (`fire`, `thb`). After those come apps
whose description contains what you typed: their generic name ("PipeWire Graph"), their
keywords ("Patchbay"), their categories ("Audio") or the program they run (`code`). This is
the information rofi searches, read from each app's `.desktop` file. When an app was found by
something its row doesn't show, the row says so: "matches Patchbay".

**Apps open where you launched them**, even if you switch workspace while a slow one
loads: under i3, workflow-orchestrator hands apps that support it (`StartupNotify=true` in their
`.desktop` file) to i3, which puts their window on the workspace you launched from. See
[docs/i3.md](docs/i3.md#apps-open-where-you-launched-them).

Apps you open often, and recently, rank higher: with an empty search they come first (after
your pins), and when two apps match what you type about equally well, the one you use wins.
A good name match always beats usage, though, so a rarely used app is never buried.

**Commands.** Start with `>` and workflow-orchestrator becomes a command runner, like dmenu_run: the
commands you ran recently first, then every program on your `$PATH`, matched as you type.
Commands run through `sh`, so pipes, quotes, `~` and `$VARS` work as in a terminal. You don't
always need the `>`: the last row of any search is `Run: what you typed`, so typing
`xrandr --auto` and pressing Enter runs it.

**`Shift+Enter`** runs a command inside a terminal: for programs that draw in one, like
`htop` or `nvim`, which would otherwise run with no window. workflow-orchestrator uses `$TERMINAL` if you
set it, otherwise the first terminal it finds (alacritty, kitty, foot, wezterm,
xfce4-terminal, gnome-terminal, konsole, xterm). Apps whose `.desktop` file says
`Terminal=true` always open in a terminal.

## Pins and tags

![pinning Code with Ctrl+S puts a star on it; Ctrl+T tags it into a new group, Work, which then shows in the Browse tab](docs/pins-tags.gif)

**Pin** an app with `Ctrl+S` (S for star) and it moves to the top of the app list with a ★,
so the apps you use every day are one Enter away. Press `Ctrl+S` again to unpin.

**Tag** an app with `Ctrl+T`. The search box becomes a group picker: choose an existing
group, or type a new name and press Enter. The group appears in the **Browse** tab, with the
apps' own categories (Internet, Graphics...). A tag adds a group without taking the app out of
its own category, so Firefox tagged "Work" still shows under Internet. To remove a tag, press
`Ctrl+T` on the app and choose that group again.

Pins, tags, the last 50 commands and when you last opened each app are saved as you go, in
`~/.local/state/workflow-orchestrator/state.json`.

## Keys

| Key | What it does |
|---|---|
| type | filter the list; start with `>` to run a command |
| `↑` `↓`, `Ctrl+N` `Ctrl+P`, `Ctrl+J` `Ctrl+K` | move the selection |
| `Page Up` `Page Down` | move a screenful |
| `Enter` or click | switch to the window, open the app, run the command, or open the group |
| `Shift+Enter` | run the command in a terminal |
| `Ctrl+Enter` | on a window: move it onto your workspace, rather than going to it |
| `Tab` / `Shift+Tab` | next / previous tab (`←` `→` too, when the search box is empty); opened with `-mode windows`, down / up the list |
| `Ctrl+S` | pin or unpin the selected app ([rebindable](#settings-file)) |
| `Ctrl+T` | tag the selected app into a group ([rebindable](#settings-file)) |
| `Ctrl+U` | clear the search box |
| `Ctrl+G` | switch to the window that needs you |
| `Ctrl+1`–`Ctrl+9` | on the Windows tab: switch to that row |
| `Shift+Delete` | on the Windows tab: close the selected window |
| `Backspace` | in an empty search box, leave the group you're in |
| `Esc` | close, in one press, as in rofi; while tagging, stop tagging |

## Coming from rofi or dmenu

| You used | In workflow-orchestrator |
|---|---|
| `rofi -show drun` | `workflow-orchestrator` |
| `rofi -show window` | `workflow-orchestrator -mode windows` |
| `rofi -show run`, `dmenu_run` | `workflow-orchestrator -mode run`, or type `>` |
| `rofi -show combi` | `workflow-orchestrator`: apps, their open windows and commands in one list |
| `-kb-row-down Control+n` | built in: `Ctrl+N`/`Ctrl+P` and `Ctrl+J`/`Ctrl+K` |
| a `.rasi` theme | `[theme] name = nord`, or your own five colours |

## Themes

Pick a theme in the [settings file](#settings-file):

```ini
[theme]
name = nord
```

To try one without editing anything, run `workflow-orchestrator -theme dracula`.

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
| `surface` | the search box |
| `text` | app names and the search text |
| `muted` | the lighter text: subtitles, the other tabs, the key hint |
| `accent` | the selected row, the bar under the active tab, stars, the search box outline |

Colours are written `#rrggbb`, `#rgb`, or `#rrggbbaa` (with transparency).

## Settings file

Everything here is optional. Create `~/.config/workflow-orchestrator/workflow-orchestrator.conf` with only the parts
you want; workflow-orchestrator reads it each time it opens.

```ini
[settings]
tabs = bottom          # or "top"
unfocus = close        # close when you click away, like rofi; "stay" keeps it open

[keys]
pin = alt+p            # default ctrl+s
tag = ctrl+shift+t     # default ctrl+t

[theme]
name = nord            # see Themes above

[groups]
Work = slack; zoom; code
Media = vlc; spotify
```

**`[keys]`** moves pin and tag off keys that i3 (or anything else) grabs first. Your
bindings win over the built-in ones: `pin = ctrl+p` pins rather than moving up. A binding
is modifiers and a key joined with `+`:

- **Modifiers:** `ctrl`, `alt`, `super` and `shift`. i3's names `mod1` (Alt) and `mod4`
  (Super) also work. At least one of ctrl, alt or super is needed, or the key would just
  type into the search box.
- **Keys:** a letter, a digit, or `f1`–`f12`.
- If your i3 `$mod` is Alt or Super, i3 takes `$mod+` keys before workflow-orchestrator sees them, so
  pick a combination i3 doesn't use.
- `ctrl+z`, `y`, `v`, `c`, `x` and `a` are not allowed: the search box uses them for undo,
  redo, copy, cut, paste and select all.

A binding workflow-orchestrator can't read is skipped, the default is kept, and the window says the config
has a problem. Run `workflow-orchestrator` in a terminal to see which line.

**`[theme]`** picks the colours: see [Themes](#themes).

**`[groups]`** defines groups by hand. The names on the right are app IDs: the `.desktop`
filename without `.desktop` (to list them, run `ls /usr/share/applications
~/.local/share/applications`). Like a tag added in the window, a group defined here adds to
the app's own category: with `Gaming = steam; discord`, Discord shows under Gaming and
still under Internet.

## When an app is missing

workflow-orchestrator lists the apps in every `applications` folder the freedesktop spec names:
`~/.local/share`, each folder in `$XDG_DATA_DIRS` (`/usr/local/share` and `/usr/share` by
default), plus the Flatpak and Snap folders, so those apps show up even if your session never
added them to `$XDG_DATA_DIRS`. Apps marked `NoDisplay` or `Hidden`, and settings panels,
are left out on purpose.

## When an app does not open

Each launch is logged, along with the app's own output, to
`~/.local/state/workflow-orchestrator/launch.log`:

```bash
tail -n 30 ~/.local/state/workflow-orchestrator/launch.log
```

## Development

```bash
go run .                  # build and run
go test ./...             # run the tests
```

The packages without a GUI (`desktop`, `search`, `config`, `store`, `spawn`, `wm`, `single`, `launcher`) need nothing
but Go, so their tests also run on macOS.

The GIFs and the theme screenshots are recorded by a test, which drives the real window
headlessly. Re-record them after changing the UI or adding a theme (themes live in
`internal/config/theme.go`):

```bash
APPTRAY_DOCS=docs go test ./internal/ui -run TestDocs
```

```
main.go                 wiring only
internal/desktop/       parse and scan .desktop files, launch apps
internal/spawn/         start programs detached or through i3, terminals, programs on $PATH
internal/search/        fuzzy matching
internal/wm/            open windows: focus, bring here, close, through i3-msg / swaymsg
internal/single/        one workflow-orchestrator at a time; a second launch closes the first
internal/config/        ~/.config/workflow-orchestrator/workflow-orchestrator.conf
internal/store/         pins, tags and run history made in the window
internal/launcher/      the rows each tab shows (no GUI imports)
internal/ui/            the Fyne window
```

[PLAN.md](PLAN.md) is the learning roadmap; [GUIDE.md](GUIDE.md) walks through the step in
progress.
