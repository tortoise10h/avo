package history

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseFish(t *testing.T) {
	raw := strings.Join([]string{
		`- cmd: docker run --name mysql -e MYSQL_ROOT_PASSWORD=$DB_PASS -d -p 3306:3306 mysql:latest`,
		`  when: 1700000001`,
		`  paths:`,
		`    - /var/lib/mysql`,
		`- cmd: curl -H "Authorization: Bearer $API_TOKEN" -d '{"msg":"hello '\''world'\''"}' https://api.example.com`,
		`  when: 1700000002`,
		`- cmd: printf "line1\\nline2" && echo "multi\nline" && echo "bs\\\nnext" && echo "\\\\"`,
		`  when: 1700000003`,
		`- cmd: echo "café 🚀"`,
		`  when: 1700000004`,
		`- cmd:    `,
		`  when: 1700000005`,
		``,
	}, "\n")

	got := ParseFish([]byte(raw))
	want := []string{
		`docker run --name mysql -e MYSQL_ROOT_PASSWORD=$DB_PASS -d -p 3306:3306 mysql:latest`,
		`curl -H "Authorization: Bearer $API_TOKEN" -d '{"msg":"hello '\''world'\''"}' https://api.example.com`,
		"printf \"line1\\nline2\" && echo \"multi\nline\" && echo \"bs\\\nnext\" && echo \"\\\\\"",
		`echo "café 🚀"`,
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseFish() mismatch:\ngot:  %#v\nwant: %#v", got, want)
	}
}

func TestParseFishCRLFAndLargeLine(t *testing.T) {
	bigArg := strings.Repeat("a", 100*1024) // > 64KB bufio.Scanner default limit
	raw := "- cmd: echo " + bigArg + "\r\n  when: 1700000010\r\n"

	got := ParseFish([]byte(raw))
	want := []string{"echo " + bigArg}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseFish() large line mismatch: got %d entries (len=%d)", len(got), len(got[0]))
	}
}

func TestParseZshExtendedPlainMultilineAndMetafy(t *testing.T) {
	// Zsh metafies UTF-8 bytes in the meta range:
	// "🚀" is UTF-8 0xf0 0x9f 0x9a 0x80 -> Zsh writes 0xf0 0x83 0xbf 0x83 0xba 0x80.
	metafiedRocket := []byte{0xf0, 0x83, 0xbf, 0x83, 0xba, 0x80}

	var data []byte
	data = append(data, []byte(": 1700000001:0;docker run --name mysql -e PASS=$DB_PASS \"hello 'world'\"\n")...)
	data = append(data, []byte("plain-cmd --flag=\"$TOKEN\"\n")...)
	data = append(data, []byte(": not-a-timestamp; echo keep-colon\n")...)
	// Multiline with literal backslash continuation (Zsh doubles "\" before "\n").
	data = append(data, []byte(": 1700000002:0;curl -X POST \\\\\n  -H \"Auth: $TOKEN\" \\\\\n  https://example.com\n")...)
	// Multiline with embedded newline inside quotes (Zsh inserts single "\" before "\n").
	data = append(data, []byte(": 1700000003:12;echo \"multi\\\nline\"\n")...)
	// Command ending with literal backslash (Zsh appends trailing space so it doesn't continue).
	data = append(data, []byte(": 1700000004:0;echo foo\\ \n")...)
	// Metafied UTF-8 command.
	data = append(data, []byte(": 1700000005:0;echo \"café ")...)
	data = append(data, metafiedRocket...)
	data = append(data, []byte("\"\n")...)

	got := ParseZsh(data)
	want := []string{
		`docker run --name mysql -e PASS=$DB_PASS "hello 'world'"`,
		`plain-cmd --flag="$TOKEN"`,
		`: not-a-timestamp; echo keep-colon`,
		"curl -X POST \\\n  -H \"Auth: $TOKEN\" \\\n  https://example.com",
		"echo \"multi\nline\"",
		`echo foo\ `,
		`echo "café 🚀"`,
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseZsh() mismatch:\ngot:  %#v\nwant: %#v", got, want)
	}
}

func TestParseBashPlainTimestampedAndMixed(t *testing.T) {
	raw := strings.Join([]string{
		`docker ps -a`,
		`curl -X POST \`,
		`  -H "Authorization: Bearer $API_TOKEN" \`,
		`  https://api.example.com`,
		`echo "even trailing backslashes \\"`,
		`#42`,
		`#1700000001`,
		`pg_dump -U "$PGUSER" mydb > backup.sql`,
		`#1700000002`,
		`echo "multi`,
		`line"`,
		`#1700000099`,
		``,
	}, "\n")

	got := ParseBash([]byte(raw))
	want := []string{
		`docker ps -a`,
		"curl -X POST \\\n  -H \"Authorization: Bearer $API_TOKEN\" \\\n  https://api.example.com",
		`echo "even trailing backslashes \\"`,
		`#42`,
		`pg_dump -U "$PGUSER" mydb > backup.sql`,
		"echo \"multi\nline\"",
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseBash() mismatch:\ngot:  %#v\nwant: %#v", got, want)
	}
}

func TestResolveShell(t *testing.T) {
	t.Run("configured overrides SHELL", func(t *testing.T) {
		t.Setenv("SHELL", "/bin/zsh")
		got, err := ResolveShell("/opt/homebrew/bin/fish")
		if err != nil {
			t.Fatalf("ResolveShell() unexpected error: %v", err)
		}
		if got != "fish" {
			t.Fatalf("ResolveShell() = %q, want %q", got, "fish")
		}
	})

	t.Run("auto-detects from SHELL", func(t *testing.T) {
		t.Setenv("SHELL", "/bin/bash")
		got, err := ResolveShell("")
		if err != nil {
			t.Fatalf("ResolveShell() unexpected error: %v", err)
		}
		if got != "bash" {
			t.Fatalf("ResolveShell() = %q, want %q", got, "bash")
		}
	})

	t.Run("rejects unsupported configured shell", func(t *testing.T) {
		t.Setenv("SHELL", "/bin/zsh")
		_, err := ResolveShell("/bin/sh")
		if !errors.Is(err, ErrUnsupportedShell) {
			t.Fatalf("ResolveShell(/bin/sh) err = %v, want ErrUnsupportedShell", err)
		}
	})

	t.Run("errors when SHELL unset and no config", func(t *testing.T) {
		t.Setenv("SHELL", "")
		_, err := ResolveShell("")
		if !errors.Is(err, ErrUnsupportedShell) {
			t.Fatalf("ResolveShell('') err = %v, want ErrUnsupportedShell", err)
		}
	})
}

func TestResolveHistoryFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("fish_history", "")
	t.Setenv("HISTFILE", "")
	t.Setenv("ZDOTDIR", "")
	t.Setenv("SHELL", "")

	t.Run("explicit path expands tilde", func(t *testing.T) {
		got, err := ResolveHistoryFile("zsh", "~/custom_hist")
		if err != nil {
			t.Fatalf("ResolveHistoryFile() unexpected error: %v", err)
		}
		want := filepath.Join(home, "custom_hist")
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("fish default and XDG_DATA_HOME and custom session", func(t *testing.T) {
		got, err := ResolveHistoryFile("fish", "")
		if err != nil {
			t.Fatalf("ResolveHistoryFile(fish) unexpected error: %v", err)
		}
		want := filepath.Join(home, ".local", "share", "fish", "fish_history")
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}

		xdg := filepath.Join(home, "xdg-data")
		t.Setenv("XDG_DATA_HOME", xdg)
		t.Setenv("fish_history", "work")
		got, err = ResolveHistoryFile("fish", "")
		if err != nil {
			t.Fatalf("ResolveHistoryFile(fish, work) unexpected error: %v", err)
		}
		want = filepath.Join(xdg, "fish", "work_history")
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}

		t.Setenv("fish_history", "none")
		_, err = ResolveHistoryFile("fish", "")
		if !errors.Is(err, ErrHistoryNotFound) {
			t.Fatalf("fish_history=none err = %v, want ErrHistoryNotFound", err)
		}
	})

	t.Run("fish legacy fallback under ~/.config/fish", func(t *testing.T) {
		t.Setenv("XDG_DATA_HOME", "")
		t.Setenv("fish_history", "")
		legacy := filepath.Join(home, ".config", "fish", "fish_history")
		if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(legacy, []byte("- cmd: echo legacy\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := ResolveHistoryFile("fish", "")
		if err != nil {
			t.Fatalf("ResolveHistoryFile(fish legacy) unexpected error: %v", err)
		}
		if got != legacy {
			t.Fatalf("got %q, want %q", got, legacy)
		}
	})

	t.Run("zsh uses HISTFILE only when SHELL matches and supports ZDOTDIR/.zhistory", func(t *testing.T) {
		zshHist := filepath.Join(home, "my_zsh_hist")
		t.Setenv("HISTFILE", zshHist)
		t.Setenv("SHELL", "/bin/zsh")
		got, err := ResolveHistoryFile("zsh", "")
		if err != nil {
			t.Fatalf("ResolveHistoryFile(zsh) unexpected error: %v", err)
		}
		if got != zshHist {
			t.Fatalf("got %q, want %q", got, zshHist)
		}

		// When running in bash ($SHELL=/bin/bash) with bash's $HISTFILE set,
		// asking explicitly for zsh history should NOT read bash's $HISTFILE.
		t.Setenv("SHELL", "/bin/bash")
		zdot := filepath.Join(home, "zdot")
		altHist := filepath.Join(zdot, ".zhistory")
		if err := os.MkdirAll(zdot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(altHist, []byte("echo hi\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("ZDOTDIR", zdot)
		got, err = ResolveHistoryFile("zsh", "")
		if err != nil {
			t.Fatalf("ResolveHistoryFile(zsh via ZDOTDIR) unexpected error: %v", err)
		}
		if got != altHist {
			t.Fatalf("got %q, want %q", got, altHist)
		}
	})

	t.Run("bash uses HISTFILE when SHELL matches and falls back to ~/.bash_history", func(t *testing.T) {
		bashHist := filepath.Join(home, "my_bash_hist")
		t.Setenv("HISTFILE", bashHist)
		t.Setenv("SHELL", "/bin/bash")
		got, err := ResolveHistoryFile("bash", "")
		if err != nil {
			t.Fatalf("ResolveHistoryFile(bash) unexpected error: %v", err)
		}
		if got != bashHist {
			t.Fatalf("got %q, want %q", got, bashHist)
		}

		// When $SHELL is zsh, explicitly requesting bash ignores zsh's $HISTFILE.
		t.Setenv("SHELL", "/bin/zsh")
		got, err = ResolveHistoryFile("bash", "")
		if err != nil {
			t.Fatalf("ResolveHistoryFile(bash from zsh) unexpected error: %v", err)
		}
		want := filepath.Join(home, ".bash_history")
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestLastShellCommandSkipsSelfInvocations(t *testing.T) {
	dir := t.TempDir()
	histPath := filepath.Join(dir, "fish_history")
	content := strings.Join([]string{
		`- cmd: ssh -i ~/.ssh/prod.pem deploy@$PROD_HOST "tail -f /var/log/app.log"`,
		`  when: 1700000001`,
		`- cmd: avo`,
		`  when: 1700000002`,
		`- cmd: ./avo save`,
		`  when: 1700000003`,
		`- cmd: /opt/homebrew/bin/avo save --last`,
		`  when: 1700000004`,
		`- cmd: AVO_SHELL=fish avo save`,
		`  when: 1700000005`,
		`- cmd: env -i AVO_CONFIG_DIR="/tmp/my dir" avo save`,
		`  when: 1700000006`,
		`- cmd: command avo save`,
		`  when: 1700000007`,
		``,
	}, "\n")
	if err := os.WriteFile(histPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := LastShellCommand(Options{
		Shell:       "fish",
		HistoryFile: histPath,
	})
	if err != nil {
		t.Fatalf("LastShellCommand() unexpected error: %v", err)
	}
	want := `ssh -i ~/.ssh/prod.pem deploy@$PROD_HOST "tail -f /var/log/app.log"`
	if got.Command != want {
		t.Fatalf("Command = %q, want %q", got.Command, want)
	}
	if got.Shell != "fish" || got.Path != histPath {
		t.Fatalf("metadata mismatch: shell=%q path=%q", got.Shell, got.Path)
	}

	// IncludeSelf: true returns the raw last entry without skipping avo.
	gotSelf, err := LastShellCommand(Options{
		Shell:       "fish",
		HistoryFile: histPath,
		IncludeSelf: true,
	})
	if err != nil {
		t.Fatalf("LastShellCommand(IncludeSelf=true) unexpected error: %v", err)
	}
	if gotSelf.Command != "command avo save" {
		t.Fatalf("IncludeSelf Command = %q, want %q", gotSelf.Command, "command avo save")
	}
}

func TestIsSelfInvocationNoFalsePositives(t *testing.T) {
	cases := []struct {
		cmd  string
		want bool
	}{
		{cmd: "avo", want: true},
		{cmd: "avo save", want: true},
		{cmd: "  ./avo save --last", want: true},
		{cmd: `AVO_SHELL=zsh "/usr/local/bin/avo" save`, want: true},
		{cmd: `env FOO=bar avo last 5`, want: true},
		{cmd: `exec avo`, want: true},
		{cmd: `docker run --name avo mysql:latest`, want: false},
		{cmd: `kubectl logs -n avo deploy/api`, want: false},
		{cmd: `curl https://example.com | grep avo`, want: false},
		{cmd: `avo-helper run`, want: false},
		{cmd: `echo avo`, want: false},
	}

	for _, tc := range cases {
		if got := isSelfInvocation(tc.cmd); got != tc.want {
			t.Errorf("isSelfInvocation(%q) = %v, want %v", tc.cmd, got, tc.want)
		}
	}
}

func TestLastShellCommandErrors(t *testing.T) {
	dir := t.TempDir()

	t.Run("missing file returns ErrHistoryNotFound", func(t *testing.T) {
		_, err := LastShellCommand(Options{
			Shell:       "zsh",
			HistoryFile: filepath.Join(dir, "does-not-exist"),
		})
		if !errors.Is(err, ErrHistoryNotFound) {
			t.Fatalf("err = %v, want ErrHistoryNotFound", err)
		}
	})

	t.Run("only self invocations returns ErrNoCommand", func(t *testing.T) {
		p := filepath.Join(dir, "only_self")
		if err := os.WriteFile(p, []byte("avo save\navo last\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := LastShellCommand(Options{
			Shell:       "bash",
			HistoryFile: p,
		})
		if !errors.Is(err, ErrNoCommand) {
			t.Fatalf("err = %v, want ErrNoCommand", err)
		}
	})
}

func TestRealZshHistoryRoundTrip(t *testing.T) {
	zshPath, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh not installed")
	}

	dir := t.TempDir()
	histFile := filepath.Join(dir, "zsh_history")
	script := `
HISTFILE="` + histFile + `"
HISTSIZE=100
SAVEHIST=100
setopt EXTENDED_HISTORY
print -s 'docker run --name mysql -e PASS=$DB_PASS "café 🚀"'
print -s 'avo save'
fc -W
`
	cmd := exec.Command(zshPath, "-f", "-i", "-c", script)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"ZDOTDIR=" + dir,
		"TERM=xterm-256color",
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("zsh failed: %v\noutput: %s", err, out)
	}

	got, err := LastShellCommand(Options{
		Shell:       "zsh",
		HistoryFile: histFile,
	})
	if err != nil {
		t.Fatalf("LastShellCommand(zsh) unexpected error: %v", err)
	}
	want := `docker run --name mysql -e PASS=$DB_PASS "café 🚀"`
	if got.Command != want {
		t.Fatalf("real zsh round-trip = %q, want %q", got.Command, want)
	}
}

func TestRealBashHistoryRoundTrip(t *testing.T) {
	bashPath, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not installed")
	}

	dir := t.TempDir()
	histFile := filepath.Join(dir, "bash_history")
	script := `
HISTFILE="` + histFile + `"
HISTIGNORE="history*"
set -o history
history -s 'curl -H "Authorization: Bearer $API_TOKEN" '\''https://api.example.com/v1'\'''
history -s 'avo save'
history -w "$HISTFILE"
`
	cmd := exec.Command(bashPath, "--norc", "--noprofile", "-c", script)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bash failed: %v\noutput: %s", err, out)
	}

	got, err := LastShellCommand(Options{
		Shell:       "bash",
		HistoryFile: histFile,
	})
	if err != nil {
		t.Fatalf("LastShellCommand(bash) unexpected error: %v", err)
	}
	want := `curl -H "Authorization: Bearer $API_TOKEN" 'https://api.example.com/v1'`
	if got.Command != want {
		t.Fatalf("real bash round-trip = %q, want %q", got.Command, want)
	}
}
