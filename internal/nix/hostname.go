package nix

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// GetsHostName resolves the local machine name. It is used as the darwin
// configuration name when the config leaves flake_config_name unset, so it is
// an interface to keep NewFlakeSettings testable without shelling out.
type GetsHostName interface {
	HostName() (string, error)
}

// ScutilHostName asks macOS for its LocalHostName.
//
// This deliberately does not use `hostname`. hostname reports the name handed
// out by the network you are currently on, so it changes when you join another
// network and the matching Nix-Darwin configuration stops being found
// (found this out the hard way). "LocalHostName" is the name set in
// System Settings → Sharing, which is what the flake is keyed on.
type ScutilHostName struct{}

func (s ScutilHostName) HostName() (string, error) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cmd := exec.Command("scutil", "--get", "LocalHostName")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("scutil failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return strings.TrimSpace(stdout.String()), nil
}
