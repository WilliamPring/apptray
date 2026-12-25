# AppTray Feature Testing Guide

Build first: `go build -o workflow-orchestrator .`

## Basic Features

### Version
```bash
./workflow-orchestrator -version
# Expected: "workflow-orchestrator version 1.0.0"
```

### Default Mode (Search)
```bash
./workflow-orchestrator
# Opens launcher with search box ready
```

### Run Command Mode
```bash
./workflow-orchestrator -mode run
# Opens with ">" already typed, ready for commands
```

### Windows Switching
```bash
./workflow-orchestrator -mode windows
# Shows all open windows
```

### Browse Categories
```bash
./workflow-orchestrator -mode browse
# Shows app categories
```

## Search Features

### Fuzzy Search
1. Open workflow-orchestrator: `./workflow-orchestrator`
2. Type: `ff` (should match "Firefox" even without exact prefix)
3. Type: `te` (should match "Terminal" or "Text Editor")
4. Type: `sl` (should match "Slack")

### Power Actions (Commands)
1. Open workflow-orchestrator
2. Type: `>htop`
3. Press Enter (should run htop in terminal)

## Window Switching Features

### Switch Windows
1. Open multiple apps (Firefox, Terminal, etc.)
2. Open workflow-orchestrator in windows mode: `./workflow-orchestrator -mode windows`
3. Use arrow keys to select window
4. Enter switches to that window

### Close Window
1. In windows mode, select a window
2. Press Ctrl+Enter to close it

## App Management Features

### Pin an App
1. Search for an app (e.g., "firefox")
2. Press Ctrl+S while it's selected
3. App is now pinned (shows in "Most Used" even when not searching)

### Tag an App to a Group
1. Search for an app
2. Press Ctrl+T while selected
3. Type a group name (e.g., "My Apps")
4. App is tagged and appears in that group in Browse mode

### Browse Categories
1. Tab to Browse tab (or `./workflow-orchestrator -mode browse`)
2. See all categories (Internet, Development, etc.)
3. Enter on a category to browse its apps

## Theme Features

### Switch Themes
Try different built-in themes:
```bash
./workflow-orchestrator -theme dark
./workflow-orchestrator -theme light
./workflow-orchestrator -theme tokyo-night
./workflow-orchestrator -theme gruvbox
./workflow-orchestrator -theme nord
```

### Custom Theme in Config
Edit `~/.config/workflow-orchestrator/workflow-orchestrator.conf`:
```ini
[theme]
name = tokyo-night
background = #1a1b26
surface = #24283b
text = #c0caf5
muted = #565f89
accent = #7aa2f7
```

## Configuration Features

### Config File Location
`~/.config/workflow-orchestrator/workflow-orchestrator.conf`

### Settings
```ini
[settings]
theme = tokyo-night
layout = vertical
font = monospace
fontsize = 14
windowstyle = popup
searchmode = fuzzy
historysize = 50
```

### Key Bindings
```ini
[keys]
pin = ctrl+s
tag = ctrl+t
```

### Custom Commands
```ini
[commands]
reboot = reboot
shutdown = shutdown now
```

## Clipboard History (Feature 5)

### Manual Test
1. Copy something: `echo "test123" | xclip -selection clipboard`
2. Open workflow-orchestrator
3. Tab to clipboard tab
4. See clipboard history with entries

### Clipboard Commands
```bash
# Get clipboard
xclip -selection clipboard -o

# Set clipboard
echo "test" | xclip -selection clipboard -i
```

## Recent Apps (Feature 2)

### Track Recent Apps
1. Launch some apps through workflow-orchestrator
2. Open workflow-orchestrator again
3. Recent apps appear at the top of the list

### Most Used Apps
Apps you use frequently rank higher in search results.

## Window Switching (Feature 4)

### Switch Between Windows
1. Open multiple apps
2. Open workflow-orchestrator in windows mode
3. Select window, Enter to switch

### Close Window
In windows mode, select window, Ctrl+Enter to close

## Keyboard Shortcuts

| Key | Action |
|-----|--------|
| Enter | Select/run |
| Ctrl+Enter | Run command in terminal |
| Esc | Close |
| Up/Down | Navigate |
| Tab | Switch tabs |
| Ctrl+S | Pin app |
| Ctrl+T | Tag app to group |
| Ctrl+G | Go to workspace |
