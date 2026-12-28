# Using apptray

- [Search](#search)
- [Switching windows](#switching-windows)
- [Running commands](#running-commands)
- [Pins and groups](#pins-and-groups)
- [System: quick settings and power](#system-quick-settings-and-power)
- [Keys](#keys)
- [Coming from rofi or dmenu](#coming-from-rofi-or-dmenu)
- [When an app is missing or won't open](#when-an-app-is-missing-or-wont-open)

## Search

![Fuzzy matching finds Thunderbird from "thb", "patch" finds qpwgraph by its keywords, and ">top" lists programs to run](search.gif)

Search is where apptray opens. Type part of an app's name and the matches come up in order:

1. **Windows you already have open** for the apps that match, so `fire` then `Enter` goes
   to your existing Firefox window rather than starting a second one. `↓` `Enter` opens a
   new one.
2. **Apps**, matched by name. The letters only have to appear in order, so `thb` finds
   Thunderbird.
3. **Apps matched by description.** apptray also searches each app's generic name,
   keywords, categories and the program it runs (the same fields rofi uses), so `browser`
   finds Firefox and `patch` finds qpwgraph. When the match came from something the row
   doesn't show, the row says so: "matches Patchbay".
4. **Your quick settings and the power actions**, when you type a word of their name:
   `night`, `lock`, `reboot`, `sleep`, `power`. See [System](#system-quick-settings-and-power).
5. **`Run: what you typed`**, always last, so anything that isn't an app can still run as a
   command.

With an empty search box you get your pinned apps, then the rest by how often and how
recently you've used them. When you type, usage settles close calls: if two apps match about
equally well, the one you open more wins. A clearly better match still comes first, so an app
you rarely open never gets buried.

If you'd rather see names that start with what you typed first, set `searchmode = prefix` in
the [settings file](configuration.md#settings).

**Apps open on the workspace you launched them from**, even if you switch away while a slow
one is starting. Under i3, apptray passes apps that support startup notification to i3,
which keeps track of where each one belongs.
[docs/i3.md](i3.md#apps-open-where-you-launched-them) has the details.

## Switching windows

![The window switcher: app, title and workspace on each row, a "needs you" badge on Steam, Tab moving down the list, and typing to filter](windows.gif)

`apptray -mode windows` (bound to `$mod+Tab` in the [i3 setup](i3.md#the-config)) is a
window switcher:

- **One row per window**: the app, then the title with the app's name trimmed off the end,
  then the workspace. Steam games show their game name.
- **Most recently used first**, with the window you're in at the bottom, so pressing `Enter`
  straight away takes you back to the previous window. `Tab` moves down the list.
- **"needs you"** marks a window that set the urgent hint, such as a chat mention. It keeps its
  place in the list; `Ctrl+G` jumps to it from any tab.
- **`Ctrl+Enter` brings the window to you**, onto your current workspace. It's useful for
  putting a browser next to your editor, or getting a window out of the scratchpad.
- **`Ctrl+1` to `Ctrl+9`** jump to that row. **`Shift+Delete`** closes the selected window;
  for a game it asks twice, since closing one can lose progress.
- Type to filter by app name or window title.

Window switching needs i3 or sway. On any other window manager apptray still works as a
launcher and command runner, and the Windows tab explains why it's empty.

## Running commands

Start with `>` and apptray becomes a command runner, like `dmenu_run`. Your recent commands
come first, then every program on your `$PATH`. Commands go through `sh`, so pipes, quotes,
`~` and `$VARIABLES` work the way they do in a terminal.

You don't strictly need the `>`. The last row of every search is `Run: what you typed`, so
`xrandr --auto` then `Enter` works from a plain search.

**`Shift+Enter`** runs the command in a terminal, for programs like `htop` or `nvim` that
would otherwise run with no window. apptray uses `$TERMINAL` if it's set, otherwise the first
it finds of alacritty, kitty, foot, wezterm, xfce4-terminal, gnome-terminal, konsole and
xterm. Apps whose `.desktop` file has `Terminal=true` always get a terminal.

## Pins and groups

![Ctrl+S pins Code, Ctrl+T tags it into a new Work group, which then shows up in Browse](pins-tags.gif)

**Pin** an app with `Ctrl+S` and it stays at the top of the empty search, marked ★. Press
`Ctrl+S` again to unpin it.

**Tag** an app with `Ctrl+T` to put it in a group. Pick an existing group, or type a new
name and press `Enter`. Groups appear in the **Browse** tab next to the standard categories
(Internet, Graphics and so on). Tagging doesn't move the app out of its own category:
Firefox tagged "Work" is still under Internet too. To remove a tag, press `Ctrl+T` on the
app and pick the group again.

You can also define groups in the [settings file](configuration.md#groups).

Pins, tags, your last 50 commands and when you last opened each app are saved to
`~/.local/state/apptray/state.json`. If that file is ever damaged, apptray still opens: it
keeps the damaged copy as `state.json.bad-<date>-<time>`, starts a fresh one, and says so at
the top of the window.

## System: quick settings and power

The last tab, System, has two sections:

```
Quick settings
  Night light                              On
  Do not disturb                           Off
› Screenshot
Session
  Lock screen                  i3lock
  Suspend                      systemctl suspend
! Reboot                       systemctl reboot
```

**Quick settings** are commands of your own, from [`[actions]`](configuration.md#actions)
in the config: toggles like night light or do not disturb, choices like a monitor layout,
or anything you run often enough to want a name for. There are none until you add some.
With none, System is just the power actions, with no headings.

- A setting that can tell its state shows it on the right: **On** or **Off** for a toggle,
  **Active** for the choice in use. apptray asks once the window is up, so the state can
  appear a moment after the row does, and a setting that doesn't answer within a second
  shows nothing rather than a guess.
- `Enter` runs it and closes apptray. `Shift+Enter` runs it and **stays open**, so you can
  watch it change, or change another. The breadcrumb then says what it is now: "Night light
  is off".
- If the command fails straight away, apptray stays open and says why, using the last line
  the command printed: "Night light failed: gammastep: command not found".
- The line under the list shows the selected action's command.
- A plain command (one with no state, marked `›`) is started and left to run, like an app.
  apptray hides itself first, so a screenshot tool doesn't capture it.

**Session** is the power actions. `apptray -mode power` (bound to `$mod+Shift+e` in the
[i3 setup](i3.md#the-config)) opens System with Lock screen selected, so the power key still
locks with one `Enter`. `apptray -mode system` opens it on the first row.

![The System tab: night light on and do not disturb off under Quick settings, then the power actions under Session; the selection steps over the headings, and one Enter on Reboot asks for a second](system.gif)

| Action | Runs by default |
|---|---|
| Lock screen | `i3lock`, or `swaylock -f` under sway; `loginctl lock-session` if neither is installed |
| Suspend | `systemctl suspend` |
| Hibernate | `systemctl hibernate`, only listed when you have swap on disk |
| Log out | `i3-msg exit`, or `swaymsg exit` under sway |
| Reboot | `systemctl reboot` |
| Shut down | `systemctl poweroff` |

On distros without systemd, `loginctl` from elogind is used instead of `systemctl`. Each row
shows the command it'll run.

apptray hides itself before running a power action. If the action is refused straight away
(hibernate not set up, say), it comes back and shows the reason, the way a quick setting
does.

**Log out, Reboot and Shut down ask first.** They're marked `!`. The first `Enter` tells you
what the second will do; moving to another row, typing or pressing `Esc` cancels it.

You don't have to open the tab. Typing `reboot`, `lock`, `sleep`, `shut` or `power` in Search
lists the matching actions under any apps, and the same goes for your quick settings: `night`
finds Night light. A word of the name has to start with what you typed, so `ig` doesn't.

To use a different locker, or hide actions you never use, see
[Power in the configuration guide](configuration.md#power).

## Keys

| Key | Action |
|---|---|
| type | filter the list; start with `>` to run a command |
| `↑` `↓`, `Ctrl+N` `Ctrl+P`, `Ctrl+J` `Ctrl+K` | move the selection |
| `Page Up` `Page Down` | move a page at a time |
| `Enter`, or click | switch to the window, open the app, run the command or open the group |
| `Shift+Enter` | run the command in a terminal; on a quick setting, run it and stay open |
| `Ctrl+Enter` | on a window: bring it to your workspace |
| `Tab` / `Shift+Tab` | next / previous tab (`←` `→` also work when the search box is empty); when opened with `-mode windows`, move down / up instead |
| `Ctrl+S` | pin or unpin the selected app ([configurable](configuration.md#keys)) |
| `Ctrl+T` | tag the selected app into a group ([configurable](configuration.md#keys)) |
| `Ctrl+U` | clear the search box |
| `Ctrl+G` | go to the window that needs you |
| `Ctrl+1` to `Ctrl+9` | Windows tab: go to that row |
| `Shift+Delete` | Windows tab: close the selected window |
| `Enter`, twice | Log out, Reboot, Shut down: the first press asks, the second does it |
| `Backspace` | in an empty search box, leave the group you're in |
| `Esc` | close apptray; while tagging, stop tagging |

## Coming from rofi or dmenu

| You used | In apptray |
|---|---|
| `rofi -show drun` | `apptray` |
| `rofi -show window` | `apptray -mode windows` |
| `rofi -show run`, `dmenu_run` | `apptray -mode run`, or type `>` |
| `rofi -show combi` | `apptray`, since windows, apps and commands share one list |
| `-kb-row-down Control+n` | built in: `Ctrl+N`/`Ctrl+P` and `Ctrl+J`/`Ctrl+K` |
| a `.rasi` theme | `[theme] name = nord`, or five colours of your own |
| `rofi -show power-menu` (a script) | `apptray -mode power` |
| a rofi script of toggles | [`[actions]`](configuration.md#actions), on the System tab and in Search |

## When an app is missing or won't open

**Missing.** apptray reads the `applications` folder in `~/.local/share` and in each
directory of `$XDG_DATA_DIRS` (`/usr/local/share` and `/usr/share` by default), plus the
Flatpak and Snap locations, so those apps appear even if your session doesn't add them to
`$XDG_DATA_DIRS`. Apps marked `NoDisplay` or `Hidden`, and settings panels, are left out on
purpose.

**Won't open.** Every launch is logged, with the app's own output, to
`~/.local/state/apptray/launch.log`:

```sh
tail -n 30 ~/.local/state/apptray/launch.log
```

Once the log passes 1 MiB, the next launch starts it afresh and keeps the most recent part
in `launch.log.1`.
