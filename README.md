# apptray

A small rofi-style application launcher written in Go, for Arch Linux (X11 / i3).
Type a few letters, press Enter, and your app opens.

![apptray demo: fuzzy search, switching tabs, opening a category, pinning an app and tagging it into a new group](docs/demo.gif)

- **Fuzzy search**: `fire` finds Firefox, `low` finds LibreOffice Writer
- **Three tabs**: Search, Categories (browse apps by group) and Power
- **Pin your favorites** with `Ctrl+P`: they sit at the top, starred
- **Tag apps into your own groups** with `Ctrl+T`, from the window itself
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

# optional: open straight on the Power tab
bindsym $mod+Shift+p exec --no-startup-id ~/.local/bin/apptray -mode power
```

- If `$mod+d` already opens dmenu or rofi, comment out that line, or pick another key.
- Don't put it on `$mod+Shift+e`: by default i3 uses that key to exit i3.
- The `^…$` anchors make the rule match apptray's window only, not a browser tab with
  "apptray" in its title.
- `-mode` takes `search`, `categories` or `power`.

## Keys

| Key | What it does |
|---|---|
| type | filter the list |
| `↑` `↓` | move the selection |
| `Enter` or click | open the app, or go into the category |
| `Tab` / `Shift+Tab` | next / previous tab (`←` `→` too, when the search box is empty) |
| `Ctrl+P` | pin or unpin the selected app |
| `Ctrl+T` | tag the selected app into a group |
| `Esc` | back one step: clear the search, leave the category, back to Search, then close |

## Pins and tags

**Pin** an app with `Ctrl+P` and it moves to the top of the Search tab with a ★, so the
apps you use every day are one Enter away. Press `Ctrl+P` again to unpin.

**Tag** an app with `Ctrl+T`. The search box becomes a group picker: choose an existing
group, or type a new name and press Enter. The group appears in the Categories tab. A tag
adds a group without taking the app out of its own category, so Firefox tagged "Work"
still shows under Internet. To remove a tag, press `Ctrl+T` on the app and choose that
group again.

Pins and tags are saved as you make them, in `~/.local/state/apptray/state.json`.

### Groups in a config file (optional)

You can also define groups by hand, in `~/.config/apptray/apptray.conf`:

```ini
[settings]
tabs = bottom          # or "top"

[groups]
Work = slack; zoom; code
Media = vlc; spotify
```

The names on the right are app IDs: the `.desktop` filename without `.desktop`. To list
them, run `ls /usr/share/applications ~/.local/share/applications`. Unlike tags added in
the window, a config group *replaces* the app's own category.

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

The packages without a GUI (`desktop`, `search`, `config`, `store`, `launcher`) need nothing
but Go, so their tests also run on macOS.

The demo GIF is recorded by a test, which drives the real window headlessly. Re-record it
after changing the UI:

```bash
APPTRAY_DEMO_GIF=docs/demo.gif go test ./internal/ui -run TestDemoGIF
```

```
main.go                 wiring only
internal/desktop/       parse and scan .desktop files, launch apps
internal/search/        fuzzy matching
internal/config/        ~/.config/apptray/apptray.conf
internal/store/         pins and tags made in the window
internal/launcher/      the rows each tab shows (no GUI imports)
internal/ui/            the Fyne window
```

[PLAN.md](PLAN.md) is the learning roadmap; [GUIDE.md](GUIDE.md) walks through the step in
progress.
