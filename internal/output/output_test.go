package output

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jedib0t/go-pretty/v6/table"
)

func TestFormatUpdatedString(t *testing.T) {
	tests := map[string][]string{
		"0 Updated Packages":              make([]string, 0),
		"1 Updated Package - PkgA":        {"PkgA"},
		"2 Updated Packages - PkgA, PkgB": {"PkgA", "PkgB"},
	}

	for want, have := range tests {
		output := FormatUpdatedString(have)

		if want != output {
			t.Errorf("Expected %s, got %s", want, output)
		}
	}
}

func TestPackageSVA(t *testing.T) {
	tests := []struct {
		name     string
		packages []string
		want     string
	}{
		{name: "nil is plural", packages: nil, want: "Packages"},
		{name: "empty is plural", packages: []string{}, want: "Packages"},
		{name: "one is singular", packages: []string{"PkgA"}, want: "Package"},
		{name: "two is plural", packages: []string{"PkgA", "PkgB"}, want: "Packages"},
		{name: "many is plural", packages: []string{"A", "B", "C"}, want: "Packages"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := packageSVA(tt.packages); got != tt.want {
				t.Errorf("packageSVA(%v) = %q, want %q", tt.packages, got, tt.want)
			}
		})
	}
}

func TestOsascriptString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain", in: "PkgA", want: `"PkgA"`},
		{name: "double quotes", in: `Pkg "Quoted"`, want: `"Pkg \"Quoted\""`},
		{name: "backslash", in: `C:\path`, want: `"C:\\path"`},
		{name: "newlines are preserved", in: "line\nbreak", want: "\"line\nbreak\""},
		{name: "no interpolation", in: "${not interpolated}", want: `"${not interpolated}"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := osascriptString(tt.in); got != tt.want {
				t.Errorf("osascriptString(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestNotificationScript(t *testing.T) {
	got := notificationScript(
		"• PkgA\n • PkgB",
		"Nix Package Update!",
		"The Following Packages Have Updates",
	)

	want := `display notification "• PkgA
 • PkgB" with title "Nix Package Update!" subtitle "The Following Packages Have Updates"`

	if got != want {
		t.Errorf("notificationScript() = %q, want %q", got, want)
	}
}

// writeFakeCommand puts an executable named name at the front of PATH. It
// records its arguments to <dir>/<name>.args and exits with exitCode, so
// SendNotifications can be tested without sending a real notification.
func writeFakeCommand(t *testing.T, dir, name string, exitCode int, stderr string) {
	t.Helper()

	argsFile := filepath.Join(dir, name+".args")
	script := fmt.Sprintf(
		"#!/bin/sh\nprintf '%%s\\n' \"$@\" > '%s'\nprintf '%%s' '%s' >&2\nexit %d\n",
		argsFile,
		stderr,
		exitCode,
	)

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatalf("failed to write fake %s: %v", name, err)
	}
	if err := os.Chmod(path, 0o500); err != nil { //nolint:gosec // a fake executable has to be executable
		t.Fatalf("failed to make fake %s executable: %v", name, err)
	}
}

func readFakeArgs(t *testing.T, dir, name string) string {
	t.Helper()

	// Read through an FS rooted at the temp dir so the path stays confined.
	args, err := fs.ReadFile(os.DirFS(dir), name+".args")
	if err != nil {
		t.Fatalf("failed to read fake %s arguments: %v", name, err)
	}

	return string(args)
}

func TestSendNotificationsUsesMacosNotifier(t *testing.T) {
	dir := t.TempDir()
	writeFakeCommand(t, dir, "macos-notifier", 0, "")
	t.Setenv("PATH", dir)

	if err := SendNotifications([]string{"PkgA", "PkgB"}); err != nil {
		t.Fatalf("SendNotifications() error = %v", err)
	}

	args := readFakeArgs(t, dir, "macos-notifier")
	for _, want := range []string{
		"--title",
		"Nix Package Update!",
		"The Following Packages Have Updates",
		"--content",
		"• PkgA",
		"PkgB",
	} {
		if !strings.Contains(args, want) {
			t.Errorf("expected macos-notifier arguments to contain %q, got %q", want, args)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "osascript.args")); !os.IsNotExist(err) {
		t.Error("osascript should not be called when macos-notifier is available")
	}
}

func TestSendNotificationsFallsBackToOsascript(t *testing.T) {
	dir := t.TempDir()
	writeFakeCommand(t, dir, "osascript", 0, "")
	t.Setenv("PATH", dir)

	if err := SendNotifications([]string{`Pkg "Quoted"`}); err != nil {
		t.Fatalf("SendNotifications() error = %v", err)
	}

	args := readFakeArgs(t, dir, "osascript")
	for _, want := range []string{
		"-e",
		"display notification",
		`Pkg \"Quoted\"`,
		"Nix Package Update!",
	} {
		if !strings.Contains(args, want) {
			t.Errorf("expected osascript arguments to contain %q, got %q", want, args)
		}
	}
}

func TestSendNotificationsReturnsCommandError(t *testing.T) {
	dir := t.TempDir()
	writeFakeCommand(t, dir, "osascript", 1, "boom")
	t.Setenv("PATH", dir)

	err := SendNotifications([]string{"PkgA"})
	if err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(err.Error(), "osascript failed") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("expected the command failure and stderr, got %v", err)
	}
}

func TestFormatMissingString(t *testing.T) {
	tests := []struct {
		name string
		have []string
		want string
	}{
		{name: "nil", have: nil, want: ""},
		{name: "empty", have: []string{}, want: ""},
		{name: "one", have: []string{"PkgA"}, want: "1 Package Not in nixpkgs - PkgA"},
		{name: "many", have: []string{"PkgA", "B"}, want: "2 Packages Not in nixpkgs - PkgA, B"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FormatMissingString(tt.have); got != tt.want {
				t.Errorf("FormatMissingString(%v) = %q, want %q", tt.have, got, tt.want)
			}
		})
	}
}

// Anything that is not a terminal must receive plain text, escape codes and
// all-free, so re-directions and launchd logs stay readable.
func TestGetTableWritesPlainTextToNonTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	var buf bytes.Buffer

	rows := []table.Row{
		{"Name", "Current Version", "Update"},
		{"PkgA", "1.0.0", "1.0.1"},
	}

	GetTable(&buf, rows).Render()

	got := buf.String()
	if strings.Contains(got, "\x1b") {
		t.Errorf("expected no ANSI escapes, got %q", got)
	}
	if !strings.Contains(got, "PkgA") || !strings.Contains(got, "1.0.1") {
		t.Errorf("expected the row to be rendered, got %q", got)
	}
}

// GetTable must not panic on an empty rows slice (no header to append).
func TestGetTableEmptyRows(t *testing.T) {
	var buf bytes.Buffer

	GetTable(&buf, nil).Render()

	if buf.Len() != 0 {
		t.Errorf("expected no output for empty rows, got %q", buf.String())
	}
}
