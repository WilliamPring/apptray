# apptray

A small rofi-style application launcher written in Go, for Arch Linux (X11 / i3).
Type to filter your installed apps.

- [PLAN.md](PLAN.md) — the learning roadmap, and **what** each step builds (signatures, behaviour)
- [GUIDE.md](GUIDE.md) — **which file to edit, in what order, and why**, for the step in progress

## Dependencies

### System packages (Arch Linux)

```bash
sudo pacman -S go gcc libxcursor libxrandr libxinerama libxi libxxf86vm mesa
```

| Package | Why |
|---|---|
| `go` | The Go toolchain (the version in `go.mod` or newer) |
| `gcc` | Fyne uses cgo, so it needs a C compiler |
| `libxcursor` `libxrandr` `libxinerama` `libxi` `libxxf86vm` | X11 libraries used by Fyne's window layer |
| `mesa` | OpenGL, which Fyne renders with |

### Go modules

- [`fyne.io/fyne/v2`](https://fyne.io) for the GUI

Fetch them once from the project root:

```bash
go get fyne.io/fyne/v2@latest
go mod tidy
```

`go mod tidy` records the dependency in `go.mod` and `go.sum`. After that, a plain
`go build` downloads anything missing.

## Build and run

```bash
go run .                  # build and run
go build -o apptray .     # build a binary
go test ./...             # run all tests
```

The first build is slow (a few minutes) because Fyne compiles C code. Later builds are fast.

Build on the machine you run on. The binary is not committed (see `.gitignore`): a binary
committed from one machine would overwrite a fresh build on the other at the next pull.

The packages without a GUI (`internal/desktop`, `internal/search`, `internal/config`,
`internal/launcher`) have no system dependencies beyond Go, so their tests also run on macOS.

## Use with i3

Add to `~/.config/i3/config`, then reload with `$mod+Shift+c`:

```
for_window [title="apptray"] floating enable, border none, move position center
bindsym $mod+d exec --no-startup-id /path/to/apptray
```

Change `$mod+d` if that key is already bound (for example to rofi or dmenu).

## Project layout

```
main.go                 wiring only
internal/desktop/       parse and scan .desktop files
internal/search/        filter entries by query
internal/config/        ~/.config/apptray/apptray.conf
internal/launcher/      the rows each mode shows (no GUI imports)
internal/ui/            Fyne window
```

## Modes

The window has three tabs — Search, Categories and Power — switched with `Tab` /
`Shift-Tab` or, when the search box is empty, `←`/`→`. `↑`/`↓` move the selection;
`Enter` or a click launches it; `Esc` backs out one level at a time and closes the window
last. `-mode` picks the tab it opens on:

```bash
apptray -mode power
```

which makes a second i3 binding worthwhile:

```
bindsym $mod+shift+e exec --no-startup-id /path/to/apptray -mode power
```
