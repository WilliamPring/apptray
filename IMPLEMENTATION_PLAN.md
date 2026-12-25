# AppTray Feature Implementation Plan

Features implemented: 2, 3, 4, 5, 9, 10, 11

All 7 planned features have been implemented. The implementation plan is maintained for reference.

---

## Feature 2: Recent Apps / Frequently Used

### Goal
Track launched apps and display "Most Used" or "Recent" sections in the launcher UI.

### Architecture
- Store recent launch history in `~/.config/workflow-orchestrator/launch_history.json` (new file)
- Maintain a rolling list of the last 50 app launches (app name, executable, timestamp)
- Provide a `recent` command or tab that shows frequently/recently used apps

### Implementation
1. Create `internal/history/history.go`
   - `LaunchHistory` struct: slice of `LaunchRecord{App string, Exec string, Timestamp time.Time}`
   - `Append(app, exec string)` - add a new launch record
   - `Recent(n int) []LaunchRecord` - get most recent n entries
   - `TopUsed(n int) []LaunchRecord` - get top n most frequently used (by count)
   - `Save()` / `Load()` - persist to disk

2. Modify `internal/launcher/launcher.go` `Rows()` to:
   - On app launch success, call `history.Append()`
   - Add a "Recent Apps" section when query is empty (or via `>recent` command)

3. Update `internal/launcher/model.go` to include:
   - `history` field
   - Logic to display recent apps in results

4. Add UI rendering for recent apps section (different from search results, maybe with "Recently Used" header)

### Example UX
```
Recently Used:
Firefox                  2 minutes ago
Terminal                 1 hour ago
Code Editor              Yesterday
```

---

## Feature 3: Fuzzy Search

### Goal
Improve search matching with fuzzy logic instead of just prefix matching.

### Architecture
Replace `search.Score()` and related functions with a fuzzy matching algorithm. Use a scoring approach similar to the existing code but with fuzzy tolerance.

### Implementation
1. Update `internal/search/search.go`
   - Implement fuzzy matching using dynamic programming
   - Score based on: match quality, consecutive character bonuses, prefix bonuses, word boundary bonuses
   - Return both score and match positions (for highlighting)

2. Implement fuzzy scoring function:
   ```go
   func FuzzyScore(query, target string) (int, []int) {
       // Returns score and indices of matched characters
       // Higher score = better match
       // Penalize gaps between matched characters
       // Bonus for prefix, word boundaries
   }
   ```

3. Update `FilterBoosted()` and `Score()` to use fuzzy matching

4. Update UI to show match highlights in results

### Fuzzy Scoring Rules
- Match all query characters in order
- Bonus: query matches prefix of target
- Bonus: query matches word boundary
- Penalty: gaps between matched characters (prefer contiguous matches)
- Sort by: score (higher first), then frecency, then name

---

## Feature 4: Better Window Switching

### Goal
Improve the window switching experience with better UX, preview, and filtering.

### Architecture
Enhance the existing `windows` tab functionality in `internal/launcher/launcher.go` and the X11 window switching in `internal/x11/switch.go`.

### Implementation
1. Update `internal/x11/window.go` Window struct:
   - Add `PreviewImage` field (optional thumbnail)
   - Add `Workspace` field if available

2. Enhance window listing in `internal/launcher/launcher.go`:
   - Group windows by application
   - Show window title as primary, app name as subtitle
   - Add workspace indicator if possible

3. Add keyboard shortcuts in window mode:
   - `Ctrl+Left/Right` - switch workspace
   - `Ctrl+Up/Down` - scroll through grouped windows

4. Improve `windows` tab in UI:
   - Show window preview (if feasible on X11)
   - Better visual grouping
   - Highlight active window

5. Add `>focus_app_name` command to directly focus a running app

### Example UX
```
Windows:
[Firefox] Firefox - about:blank
[Terminal] workflow-orchestrator - bash
[Code] src/workflow-orchestrator - VS Code
```

---

## Feature 5: Clipboard History (Approach 1: Power Action)

### Goal
Track clipboard contents and provide history access via `>clipboard` command.

### Architecture
- Store clipboard history in `~/.config/workflow-orchestrator/clipboard_history.json`
- Monitor X11 clipboard using `xclip -selection clipboard -o` (or `xsel`)
- Provide history via `>clipboard` command

### Implementation
1. Create `internal/clipboard/clipboard.go`
   - `ClipboardHistory` struct: slice of `ClipEntry{Text string, Timestamp time.Time}`
   - `GetClipboard()` - fetch current X11 clipboard content
   - `Append(text string)` - add entry if different from last
   - `History(n int) []ClipEntry` - get most recent n entries
   - `Save()` / `Load()` - persist to disk

2. Add background monitoring:
   - Poll clipboard every N seconds (or use clipboard manager notification)
   - Detect changes and record new entries

3. Add `>clipboard` command handling in `internal/launcher/launcher.go`
   - Show clipboard history with entry numbers
   - Allow user to select entry with Enter
   - Write selected entry to X11 clipboard

4. Add clipboard tab or section in UI

### Example UX
```
Clipboard History:
1. http://example.com/api/users
2. sudo apt update && sudo apt upgrade -y
3. "hello world"
4. 42
```

---

## Feature 9: Better Search Results Ranking

### Goal
Improve ranking of search results using frecency (frequency + recency) and type-ahead intelligence.

### Architecture
Build on existing `store.RecordLaunch()` and `store.Frecency()` to provide smarter default sorting.

### Implementation
1. Update `internal/store/store.go`:
   - `LaunchStats` struct: `{LaunchCount int, LastLaunched time.Time}`
   - `RecordLaunch(name string)` - increment count, update timestamp
   - `Frecency(name string) float64` - calculate frecency score
   - `MostUsedApps(n int) []string` - get top apps

2. Update `internal/launcher/launcher.go` `Rows()`:
   - When query is empty, show top apps by frecency
   - When query has text, use frecency as tiebreaker in ranking
   - Implement type-ahead: when user types, show exact/prefix matches first, then fuzzy

3. Implement ranking algorithm:
   ```go
   func RankResults(query string, matches []Entry) []Entry {
       // Sort by: exact match > prefix match > fuzzy match
       // Within same match type: sort by frecency (higher = more recent/frequent)
       // Within same frecency: alphabetical
   }
   ```

4. Add frecency calculation:
   ```go
   func Frecency(stats LaunchStats, now time.Time) float64 {
       // Frequency component: log(launch_count)
       // Recency component: exp(-days_since_last / decay_constant)
       // Return frequency * recency
   }
   ```

---

## Feature 10: Custom Themes (Runtime Switching)

### Goal
Allow users to switch between themes at runtime using configuration.

### Architecture
Extend existing theme system to support loading from config file and runtime switching.

### Implementation
1. Update `internal/config/config.go`:
   - Add `Theme` field to `Config` struct
   - Load/save theme name to `~/.config/workflow-orchestrator/config.json`

2. Update `internal/config/theme.go`:
   - Add `GetTheme(name string) Theme` - load theme by name
   - Add `ListThemes()` - return available theme names
   - Add built-in themes: `default`, `dark`, `light`, `dracula`, `gruvbox`, `solarized-dark`, `nord`

3. Add `>theme` command in launcher:
   - Shows available themes
   - Allows switching at runtime
   - Persists selection to config

4. Implement theme hot-reload:
   - On config change, reload theme and redraw
   - Handle `SIGUSR1` to force reload

5. Theme file format:
   ```json
   {
     "name": "my-theme",
     "bg": "#282C34",
     "fg": "#ABB2BF",
     "accent": "#61AFEF",
     "selected_bg": "#3E4451",
     "selected_fg": "#FFFFFF",
     "border": "#565C64",
     "font": "monospace",
     "fontsize": 14
   }
   ```

---

## Feature 11: Settings/Config File Support

### Goal
Add comprehensive settings file support for all launcher configuration.

### Architecture
Centralize configuration in `~/.config/workflow-orchestrator/config.json` with sensible defaults.

### Implementation
1. Update `internal/config/config.go` - add all settings:
   ```go
   type Config struct {
       Theme        string        `json:"theme"`
       Layout       string        `json:"layout"`          // "horizontal" | "vertical"
       Font         string        `json:"font"`
       FontSize     int           `json:"fontsize"`
       Width        int           `json:"width"`
       Height       int           `json:"height"`
       Position     string        `json:"position"`        // "top" | "bottom" | "left" | "right"
       WindowStyle  string        `json:"windowstyle"`     // "popup" | "dock" | "panel"
       CloseOnSelect bool         `json:"closeonselect"`
       SearchMode   string        `json:"searchmode"`      // "fuzzy" | "prefix"
       HistorySize  int           `json:"historysize"`
       ClipSize     int           `json:"clipsize"`
       Plugins      []string      `json:"plugins"`
       Commands     map[string]string `json:"commands"`    // custom power actions
   }
   ```

2. Add `>settings` command:
   - Shows current settings
   - Allows editing at runtime
   - Validates before saving

3. Implement hot-reload for config changes

4. Default values:
   - Theme: "dark"
   - Layout: "vertical"
   - Font: "monospace"
   - FontSize: 14
   - WindowStyle: "popup"

5. Config validation and error handling
6. Migration from old config format if needed

---

## Implementation Order (Recommended)

1. **Feature 11 (Config)** - Foundation for other features
2. **Feature 2 (Recent Apps)** - Builds on config and launch tracking
3. **Feature 5 (Clipboard History)** - New data structure and monitoring
4. **Feature 9 (Better Ranking)** - Uses config and history data
5. **Feature 3 (Fuzzy Search)** - Core search improvement
6. **Feature 4 (Window Switching)** - UI/UX improvements
7. **Feature 10 (Custom Themes)** - Polish and user preference

---

## Testing Strategy

- Unit tests for new structs and functions
- Integration tests for search ranking and sorting
- Manual testing for UI changes and window switching
- Test config load/save and validation

---

## Backward Compatibility

- Old config format should still load
- New features should be opt-in where possible
- Default behavior should remain unchanged

---

## Open Questions

1. Should recent apps be shown by default or only via `>recent` command?
2. What's the optimal fuzzy search algorithm for this use case?
3. How detailed should window preview be (thumbnail vs text-only)?
4. Should clipboard monitoring be background goroutine or event-driven?
5. Should theme switching require restart or be hot-reloadable?
