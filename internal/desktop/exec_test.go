package desktop

import (
	"reflect"
	"testing"
)

func TestCommand(t *testing.T) {
	tests := []struct {
		name string
		exec string
		want []string
	}{
		{
			"a field code is dropped, not passed along",
			"firefox %u",
			[]string{"firefox"},
		},
		{
			"flags are kept, the field code is not",
			"code --new-window %F",
			[]string{"code", "--new-window"},
		},
		{
			"a quoted path may contain spaces",
			`"/opt/my app/run" --flag`,
			[]string{"/opt/my app/run", "--flag"},
		},
		{
			"backslash escapes a quote inside quotes",
			`sh -c "echo \"hi\""`,
			[]string{"sh", "-c", `echo "hi"`},
		},
		{
			"a wrapper command is just argv[0]",
			"env GDK_BACKEND=x11 inkscape %F",
			[]string{"env", "GDK_BACKEND=x11", "inkscape"},
		},
		{
			"%% is a literal percent sign",
			"print 100%%",
			[]string{"print", "100%"},
		},
		{
			"runs of spaces do not produce empty arguments",
			"vlc   --fullscreen",
			[]string{"vlc", "--fullscreen"},
		},
		{
			"single quotes group an argument, literally",
			`sh -c 'cd ~/game && ./run.sh "$1"'`,
			[]string{"sh", "-c", `cd ~/game && ./run.sh "$1"`},
		},
		{
			"Wine's four backslashes are one: the string escape, then the quoting",
			`env WINEPREFIX="/home/u/.wine" wine C:\\\\windows\\\\start.exe /Unix x.lnk`,
			[]string{"env", "WINEPREFIX=/home/u/.wine", "wine", `C:\windows\start.exe`, "/Unix", "x.lnk"},
		},
		{
			"\\s is a space, and a backslash outside quotes keeps one",
			`/opt/My\sGame/run /opt/My\ Game/data`,
			[]string{"/opt/My", "Game/run", "/opt/My Game/data"},
		},
		{
			"inside double quotes, \\$ is a dollar sign",
			`sh -c "echo \\$HOME"`,
			[]string{"sh", "-c", "echo $HOME"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Command(tt.exec)
			if err != nil {
				t.Fatalf("Command(%q) returned error: %v", tt.exec, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Command(%q) = %q, want %q", tt.exec, got, tt.want)
			}
		})
	}
}

func TestCommandErrors(t *testing.T) {
	tests := []struct {
		name string
		exec string
	}{
		{"empty", ""},
		{"nothing but a field code", "%U"},
		{"unterminated quote", `foo "bar`},
		{"unterminated single quote", `foo 'bar`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Better a logged error than exec'ing something half-parsed.
			if _, err := Command(tt.exec); err == nil {
				t.Errorf("Command(%q) returned no error", tt.exec)
			}
		})
	}
}

func TestWindowMatch(t *testing.T) {
	tests := []struct {
		e     Entry
		class string
		want  Match
	}{
		{Entry{ID: "brave-browser", Name: "Brave", Exec: "/usr/bin/brave %U"}, "Brave-browser", ByID},
		{Entry{ID: "org.mozilla.firefox", Name: "Firefox", Exec: "firefox"}, "firefox", ByIDTail},
		{Entry{ID: "valve-steam", Name: "Steam", Exec: "/usr/bin/steam-runtime %U"}, "steam", ByName},
		{Entry{ID: "code-oss", Name: "Code - OSS", Exec: "/usr/bin/code %F"}, "Code", ByProgram},
		{Entry{ID: "steam", Name: "Steam", Exec: "steam %U"}, "steam_app_570", NoMatch},   // a game is not Steam
		{Entry{ID: "x", Name: "X", Exec: "x", StartupWMClass: "Xapp"}, "xapp", ByWMClass}, // StartupWMClass decides...
		{Entry{ID: "x", Name: "X", Exec: "x", StartupWMClass: "Xapp"}, "x", NoMatch},      // ...alone
		{Entry{ID: "firefox", Name: "Firefox", Exec: "firefox"}, "", NoMatch},
	}
	for _, tt := range tests {
		if got := tt.e.WindowMatch(tt.class); got != tt.want {
			t.Errorf("%s.WindowMatch(%q) = %d, want %d", tt.e.ID, tt.class, got, tt.want)
		}
	}
	// The order is what decides between apps that both match.
	if !(ByWMClass > ByID && ByID > ByIDTail && ByIDTail > ByName && ByName > ByProgram && ByProgram > NoMatch) {
		t.Error("matches must rank WMClass > ID > ID tail > name > program > none")
	}
}
