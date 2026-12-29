# Contributing

Bug reports, fixes and ideas are all welcome. For anything bigger than a small fix, open an
issue first so we can agree on the approach before you put time into it.

## Building

You need Go 1.26 or newer, a C compiler, and the X11/GL development headers that Fyne
builds against. On Arch:

```sh
sudo pacman -S --needed go gcc libxcursor libxrandr libxinerama libxi libxxf86vm mesa
go run .          # build and run
go build .        # just build
```

## Tests

```sh
go test ./...
go vet ./...
gofmt -l .        # should print nothing
```

CI runs the same on every push and pull request, plus the race detector,
[staticcheck](https://staticcheck.dev) and [govulncheck](https://go.dev/doc/security/vuln/).
To run those two locally:

```sh
go run honnef.co/go/tools/cmd/staticcheck@latest ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

Only `internal/ui` touches the GUI, and its tests use Fyne's headless driver, so the whole
suite runs without a display and on macOS too. Behaviour that depends on a real window
manager, like focus, fullscreen and key grabs, still needs checking by hand on i3 or sway.

When you fix a bug, add a test that fails without the fix. When you change what the window
shows, re-record the screenshots (see [below](#screenshots-and-gifs)).

## Performance

apptray opens on a keypress, so startup time and the cost of each keystroke matter. There are
benchmarks for both, run against a generated desktop (250 `.desktop` files, about 4,000
programs on `$PATH`, 32 windows on a fake i3 socket):

```sh
go test -run '^$' -bench . -benchmem . ./internal/launcher ./internal/ui
```

| Benchmark | What it measures |
|---|---|
| `BenchmarkStartupBeforeWindow` | config, saved state, apps and windows: everything before the window is created |
| `BenchmarkKeystroke*` | building the rows for one keystroke, in each tab |
| `BenchmarkUIType*` | one keystroke through the real widget tree, including layout |

To compare a change, save results from before and after and use
[benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat):

```sh
go test -run '^$' -bench . -count 6 ./internal/ui > old.txt
# make the change
go test -run '^$' -bench . -count 6 ./internal/ui > new.txt
benchstat old.txt new.txt
```

On a real desktop, `APPTRAY_TIMINGS=1` prints where the time to open went, once the window
is up:

```
apptray: <total> total: single instance <t> · config <t> · GUI toolkit <t> ·
  apps and windows <t> · (in the background: apps <t>, windows <t>, state <t>) · window shown <t>
```

Apps, windows and saved state load in the background while the GUI toolkit starts, so
`apps and windows` is how long the window still had to wait for them. It should be close to
zero.

## Screenshots and GIFs

The GIFs and theme screenshots in `docs/` are recorded by a test that drives the real window
with a fixed set of demo apps and windows:

```sh
APPTRAY_DOCS=docs go test ./internal/ui -run TestDocs
```

The scripts are in `internal/ui/demo_test.go`. New themes go in `internal/config/theme.go`
and are picked up automatically.

## Code layout

```
main.go               startup: flags, loading in parallel, then the window
internal/
  action/             [actions]: your quick settings, and checking their state
  config/             apptray.conf and the built-in themes
  desktop/            .desktop files: parsing, scanning, launching
  launcher/           the rows each tab shows; no GUI imports
  power/              lock, suspend, log out, reboot, shut down
  search/             fuzzy matching and ranking
  single/             one apptray at a time, over a Unix socket
  spawn/              starting programs, terminals, programs on $PATH
  store/              pins, tags, usage and command history
  ui/                 the Fyne window
  wm/                 i3/sway IPC: list, focus, move and close windows
  benchfix/           the generated desktop the benchmarks run against
```

The split that matters most: `launcher` decides *what* to show and `ui` decides *how*. Most
behaviour can be tested in `launcher` with plain values and no window.

## Pull requests

- Keep each PR to one change, with tests.
- Run `gofmt`, `go vet` and `go test ./...` before pushing.
- Update the docs in the same PR when you change behaviour, keys or config.
- Add a line under **Unreleased** in [CHANGELOG.md](CHANGELOG.md).

## Releasing

1. Move the **Unreleased** entries in `CHANGELOG.md` under the new version.
2. Bump `pkgver` in `PKGBUILD`. `main.go` needs no change: a build from git takes its
   version from the tag, and the PKGBUILD passes `pkgver` in with `-ldflags`.
3. Tag and push: `git tag v1.1.0 && git push origin v1.1.0`, then publish a GitHub release
   from the tag.
4. Update the PKGBUILD checksum: `updpkgsums`, then `makepkg -si` to test it.
