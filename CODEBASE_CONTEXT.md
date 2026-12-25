# AppTray Codebase Context

## Project Overview

AppTray is a lightweight, fast, X11-based application launcher written in Go. It runs on Linux (primarily Wayland/X11) and provides:

- Fast application launch via search
- Window switching
- File/directory browsing
- Power actions (reboot, shutdown, lock, etc.)
- Clipboard history management
- Theme customization
- Configuration file support

## Architecture

```
workflow-orchestrator (binary)
├── main.go                    - Entry point, flag parsing, X11 display init
├── internal/launcher/         - Core launcher logic (single source of truth)
│   ├── launcher.go            - Rows(), FilterBoosted(), mostUsedFirst(), execRow()
│   ├── model.go               - Launcher state, theme, config, search
│   ├── list.go                - Render search results to strings
│   └── commands.go            - Power actions (>reboot, >shutdown, etc.)
├── internal/x11/              - X11 display interaction
│   ├── display.go             - XOpenDisplay, window creation, event loop
│   ├── events.go              - Key press handling, XEvent dispatch
│   ├── render.go              - XRender drawing primitives
│   ├── fonts.go               - Xft font loading and measurement
│   ├── clipboard.go           - X11 clipboard interaction
│   ├── window.go              - Window listing and switching
│   ├── switch.go              - Window switch logic
│   └── shell.go               - Shell command execution (popen)
├── internal/search/           - Search and ranking
│   ├── search.go              - Score(), ScoreLower(), FilterBoosted()
│   └── fuzzy.go               - Fuzzy matching (planned)
├── internal/config/           - Configuration management
│   ├── config.go              - Load/save ~/.config/workflow-orchestrator/config.json
│   ├── theme.go               - Theme definitions and GetTheme()
│   └── layout.go              - Layout configuration
├── internal/desktop/          - .desktop file parsing
│   ├── scan.go                - Scan /usr/share/applications and ~/.local/share
│   ├── entry.go               - Entry struct, NameLower field
│   └── parser.go              - .desktop file parser
├── internal/launcher/         - (repeated for clarity)
├── internal/history/          - Launch history (planned)
├── internal/clipboard/        - Clipboard history (planned)
├── internal/store/            - Frecency calculations
│   └── store.go               - RecordLaunch(), Frecency(), MostUsedApps()
└── internal/fs/               - Filesystem operations
    └── fs.go                  - Home directory, config path helpers
```

## Key Files and Responsibilities

### `internal/launcher/launcher.go`
**Core logic - single source of truth for all launcher behavior.**

Key functions:
- `Rows()` - Main entry point: builds the list of rows to display based on query, search results, recent apps, etc.
- `FilterBoosted(query string, entries []Entry) []Entry` - Filter and rank search results
- `mostUsedFirst()` - Sort by frecency when query is empty
- `execRow(row Row)` - Execute a selected row (launch app, run command, switch window)
- `search(query string) []Entry` - Search desktop entries
- `getRecentApps() []Entry` - Get recent apps (planned)

**Important:** `Rows()` is called on every keystroke. It must be fast. It builds the entire result set that gets displayed.

### `internal/launcher/model.go`
**Launcher state and configuration.**

Contains the `Launcher` struct with fields:
- `query string` - Current search query
- `theme Theme` - Current theme
- `config Config` - Current configuration
- `searchMode string` - "fuzzy", "prefix", etc.
- `history []string` - Search history
- `recentApps []string` - Recent apps (planned)

### `internal/launcher/list.go`
**Rendering logic - converts rows to display strings.**

Functions:
- `RenderRow(row Row) string` - Format a single row for display
- `RenderRows(rows []Row) []string` - Format all rows
- `FormatApp(app Entry) string` - Format an app entry

### `internal/launcher/commands.go`
**Power actions.**

Functions:
- `HandleCommand(cmd string) (Row, bool)` - Parse and handle `>` commands
- `PowerActions() []Command` - List of available power actions
- Command definitions for reboot, shutdown, lock, logoff, etc.

### `internal/x11/display.go`
**X11 display management.**

Functions:
- `OpenDisplay() (*Display, error)`
- `CreateWindow(display *Display, width, height int) error`
- `ShowWindow(display *Display)`
- `RunEventLoop(display *Display)` - Main event loop

### `internal/x11/events.go`
**Input handling.**

Functions:
- `HandleKeyPress(event XKeyEvent)` - Process key events
- `OnKey(func(key string) bool)` - Register key handler
- `OnEnter(func())` - Register enter key handler
- `OnEscape(func())` - Register escape handler

### `internal/x11/render.go`
**Drawing.**

Functions:
- `ClearDisplay(display *Display, color Color)`
- `DrawText(display *Display, x, y int, text string, color Color)`
- `DrawHighlight(display *Display, x, y, w, h int, color Color)`
- `Flush(display *Display)`

### `internal/search/search.go`
**Search and scoring.**

Functions:
- `Score(query, target string) int` - Score a match (higher = better)
- `ScoreLower(query, target string) int` - Case-insensitive scoring
- `FilterBoosted(query string, entries []Entry) []Entry` - Filter and sort

### `internal/config/config.go`
**Configuration.**

Functions:
- `LoadConfig() (Config, error)` - Load from ~/.config/workflow-orchestrator/config.json
- `SaveConfig(config Config) error` - Save to disk
- `DefaultConfig() Config` - Return defaults

### `internal/config/theme.go`
**Theme definitions.**

Contains:
- Theme struct definition
- Built-in themes: default, dark, light, dracula, gruvbox, solarized-dark, nord, tokyo-night
- `GetTheme(name string) Theme`
- `ListThemes() []string`

### `internal/desktop/scan.go`
**Application discovery.**

Functions:
- `ScanDesktopFiles() ([]Entry, error)` - Scan system and user app dirs
- `ParseDesktopFile(path string) (Entry, error)`
- `GetApplications() []Entry` - Cached list of all apps

### `internal/store/store.go`
**Frecency calculations.**

Functions:
- `RecordLaunch(name string)`
- `Frecency(name string) float64`
- `MostUsedApps(n int) []string`
- `Save()` / `Load()`

## Key Patterns and Conventions

### Error Handling
- Use `if err != nil` checks, return errors up the call stack
- Use `log.Printf()` for non-fatal errors
- Use `log.Fatalf()` for fatal errors
- Don't panic in library code

### Naming Conventions
- Package names: lowercase, single word (launcher, x11, config, search)
- Function names: PascalCase for exported, camelCase for unexported
- Variables: camelCase
- Constants: PascalCase

### Configuration
- Store all config in `~/.config/workflow-orchestrator/config.json`
- Use `fs.ConfigDir()` to get the config directory path
- Validate config before saving
- Provide sensible defaults

### Search
- Query is always lowercase
- Scoring: exact match > prefix match > fuzzy match
- Within same match type: sort by frecency, then alphabetical
- `Rows()` is called on every keystroke - optimize for speed

### UI Rendering
- Use `RenderRow()` for individual row formatting
- Use `RenderRows()` for all rows
- Handle truncation for long text
- Use theme colors consistently

## Dependencies

| Package | Version | Usage |
|---------|---------|-------|
| xorg-xproto | dev | X11 protocol definitions |
| xorg-xcb-proto | dev | XCB protocol definitions |
| libxcb1-dev | dev | XCB core library |
| libx11-xcb-dev | dev | X11/XCB compatibility |
| libxft-dev | dev | Xft text rendering |
| libfreetype6-dev | dev | FreeType font rendering |
| libfontconfig1-dev | dev | Font configuration |

## Build and Testing

```bash
# Build
go build -o workflow-orchestrator .

# Run tests
go test ./...

# Run benchmarks
go test -bench=. ./...

# Test specific package
go test ./internal/search/
```

## Known Gotchas

1. **X11 event loop blocks** - Don't do long-running work in the event loop
2. **Search performance** - `Rows()` must be fast, avoid disk I/O
3. **Clipboard monitoring** - X11 clipboard is event-driven, not polling
4. **Theme hot-reload** - Requires re-reading theme file and re-rendering
5. **Window switching** - X11 window listing can be slow with many windows
6. **Frecency calculations** - Should be O(1) amortized, not O(n)
7. **Config validation** - Invalid JSON should not crash the launcher

## Implementation Context for Each Feature

### Feature 2: Recent Apps
- **Where:** `internal/launcher/launcher.go` `Rows()` and new `getRecentApps()` function
- **Storage:** `~/.config/workflow-orchestrator/launch_history.json` (new file)
- **Integration:** Modify `Rows()` to show recent apps when query is empty
- **Pattern:** Similar to `mostUsedFirst()` but for recency
- **Note:** Need to decide: always show recent, or only via `>recent` command?

### Feature 3: Fuzzy Search
- **Where:** `internal/search/search.go` and new `internal/search/fuzzy.go`
- **Replace:** Current `Score()` function
- **Integration:** Modify `FilterBoosted()` to use fuzzy matching
- **Pattern:** Dynamic programming approach, similar to existing scoring
- **Note:** Must handle case-insensitivity and special characters

### Feature 4: Better Window Switching
- **Where:** `internal/x11/window.go`, `internal/launcher/launcher.go`, `internal/launcher/commands.go`
- **Integration:** Add `>focus_app` command, improve window listing
- **Pattern:** Extend existing window switching infrastructure
- **Note:** X11 window listing is inherently slow, may need caching

### Feature 5: Clipboard History
- **Where:** New `internal/clipboard/clipboard.go`, modify `internal/launcher/commands.go`
- **Storage:** `~/.config/workflow-orchestrator/clipboard_history.json`
- **Integration:** Add `>clipboard` command, background monitoring
- **Pattern:** Similar to launch history tracking
- **Note:** X11 clipboard is complex, consider using xclip/xsel commands

### Feature 9: Better Search Ranking
- **Where:** `internal/search/search.go`, `internal/store/store.go`
- **Integration:** Modify `Rows()` to use frecency-based ranking
- **Pattern:** Use existing `Frecency()` calculations
- **Note:** Must maintain backward compatibility with current sorting

### Feature 10: Custom Themes
- **Where:** `internal/config/theme.go`, `internal/config/config.go`
- **Integration:** Add theme switching via config and `>theme` command
- **Pattern:** Extend existing theme infrastructure
- **Note:** Hot-reload requires re-reading theme file

### Feature 11: Settings/Config
- **Where:** `internal/config/config.go`, `internal/launcher/commands.go`
- **Integration:** Add comprehensive settings, `>settings` command
- **Pattern:** Extend existing config infrastructure
- **Note:** Must validate all settings before saving

## Testing Patterns

### Unit Tests
- Test individual functions in isolation
- Use table-driven tests for input/output cases
- Mock external dependencies (X11 display, filesystem)

### Example Test
```go
func TestScore(t *testing.T) {
    tests := []struct {
        query  string
        target string
        want   int
    }{
        {"firefox", "Firefox", 10},
        {"ff", "Firefox", 5},
        {"chrome", "Firefox", 0},
    }
    for _, tt := range tests {
        if got := Score(tt.query, tt.target); got != tt.want {
            t.Errorf("Score(%q, %q) = %d, want %d", tt.query, tt.target, got, tt.want)
        }
    }
}
```

### Integration Tests
- Test launcher startup with mock X11 display
- Test search with real desktop entries
- Test config load/save round-trip

## Example Commit Style

```
feat(search): implement fuzzy matching

Add fuzzy search to improve matching for partial and
misspelled queries. Uses dynamic programming approach
with scoring for match quality.

Changes:
- Add internal/search/fuzzy.go with FuzzyMatch() function
- Update Score() to use fuzzy matching
- Update FilterBoosted() to handle fuzzy results
- Add tests for fuzzy matching edge cases

Tested with: "ff" matches Firefox, "cod" matches VS Code
```
