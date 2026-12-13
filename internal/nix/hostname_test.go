package nix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeScutil puts a script named scutil at the front of PATH so HostName can be
// tested without depending on the machine's real local host name.
func fakeScutil(t *testing.T, script string) {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "scutil")

	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o600); err != nil {
		t.Fatalf("failed to write fake scutil: %v", err)
	}
	if err := os.Chmod(path, 0o500); err != nil { //nolint:gosec // a fake executable has to be executable
		t.Fatalf("failed to make fake scutil executable: %v", err)
	}

	t.Setenv("PATH", dir)
}

func TestScutilHostName(t *testing.T) {
	fakeScutil(t, `printf 'Legit-Host-Name\n'`)

	got, err := ScutilHostName{}.HostName()
	if err != nil {
		t.Fatalf("HostName() error = %v", err)
	}

	if got != "Legit-Host-Name" {
		t.Errorf("HostName() = %q, want %q", got, "Legit-Host-Name")
	}
}

func TestScutilHostNameError(t *testing.T) {
	fakeScutil(t, `printf 'boom' >&2; exit 1`)

	_, err := ScutilHostName{}.HostName()
	if err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(err.Error(), "scutil failed") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("expected the scutil failure and stderr, got %v", err)
	}
}
