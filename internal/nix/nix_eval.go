package nix

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// unstableFlake is the nixpkgs branch updates are looked up in.
const unstableFlake = "github:NixOS/nixpkgs/nixpkgs-unstable"

// This exists to facilitate a GetsNixData.
// Every method here is tied to the underlying Nix system
// so testing might be "interesting" - I suppose you could do _another_ interface
// for the nixExpr but...
type NixEval struct{}

// nixPackage mirrors the { name, version } objects returned by
// describePackagesExpr.
type nixPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// describePackagesExpr turns a darwin configuration's systemPackages into a
// list of { name, version } objects. Doing the parsing in one expression is
// what keeps this to a single `nix eval` instead of one per package.
const describePackagesExpr = `
dcfg:
let
  describe = sp:
    let
      base = builtins.baseNameOf (toString sp);
      rest = let m = builtins.match "^[^-]+-(.*)$" base;
             in if m == null then base else builtins.elemAt m 0;
      parsed = builtins.parseDrvName rest;
    in { inherit (parsed) name version; };
in map describe dcfg.config.environment.systemPackages
`

// unstableVersionsExpr looks up every wanted attribute in one evaluation.
// tryEval means a single broken, unfree, or renamed attribute returns null
// instead of failing the whole lookup.
//
// Names are attribute paths, not attribute names: an override like
// nixVersions.latest means pkgs.nixVersions.latest. Using ${n} here would ask
// for one attribute literally named "nixVersions.latest", which does not
// exist, and every dotted override would quietly look up as missing.
const unstableVersionsExpr = `
pkgs:
let
  wanted = [ %s ];
  look = n:
    let
      path = pkgs.lib.splitString "." n;
      r = builtins.tryEval (
        let v = pkgs.lib.attrByPath path null pkgs;
        in if v == null then null else (v.version or null));
    in if r.success then r.value else null;
in builtins.listToAttrs (map (n: { name = n; value = look n; }) wanted)
`

func (n NixEval) getPackages(flakeDir string, configName string) ([]Package, error) {
	installable := fmt.Sprintf(
		"%s#darwinConfigurations.%s",
		flakeDir,
		nixString(configName),
	)

	stdout, err := runNixEval("--json", "--apply", describePackagesExpr, installable)
	if err != nil {
		return nil, err
	}

	var decoded []nixPackage
	if err := json.Unmarshal(stdout, &decoded); err != nil {
		return nil, fmt.Errorf("json unmarshal failed: %w: %s", err, string(stdout))
	}

	packages := make([]Package, 0, len(decoded))
	for _, p := range decoded {
		version := p.Version
		packages = append(packages, Package{
			Name:           p.Name,
			CurrentVersion: &version,
		})
	}

	return packages, nil
}

func (n NixEval) getUnstableVersions(names []string) (map[string]*string, error) {
	if len(names) == 0 {
		return map[string]*string{}, nil
	}

	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, nixString(name))
	}

	installable := fmt.Sprintf("%s#legacyPackages.%s", unstableFlake, nixSystem())

	stdout, err := runNixEval(
		"--json",
		"--apply",
		fmt.Sprintf(unstableVersionsExpr, strings.Join(quoted, " ")),
		installable,
	)
	if err != nil {
		return nil, err
	}

	versions := map[string]*string{}
	if err := json.Unmarshal(stdout, &versions); err != nil {
		return nil, fmt.Errorf("json unmarshal failed: %w: %s", err, string(stdout))
	}

	return versions, nil
}

var nixEvalTimeout = 5 * time.Minute

// nixEvalRunner runs one `nix eval` invocation and returns its stdout and
// stderr. It is a var so tests can supply canned output instead of starting
// Nix.
var nixEvalRunner = func(ctx context.Context, args ...string) ([]byte, []byte, error) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, "nix", append([]string{"eval"}, args...)...) //nolint:gosec // nix is a fixed binary; the arguments are the flake path from the user's own config
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = 5 * time.Second

	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// runNixEval runs `nix eval` with args and returns stdout, folding stderr into
// any error so callers get the reason Nix bailed.
func runNixEval(args ...string) ([]byte, error) {
	// Cancelling the context kills the nix child instead of orphaning it when
	// gopowder is interrupted. SIGTERM is included because launchd stops jobs
	// with it; stop restores the default handling on the way out.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	ctx, cancel := context.WithTimeout(ctx, nixEvalTimeout)
	defer cancel()

	stdout, stderr, err := nixEvalRunner(ctx, args...)
	if err != nil {
		// A kill from the context reports "signal: killed" (or "signal:
		// interrupt"), which says nothing about why, so surface the context
		// error instead. That covers both the timeout and Ctrl-C.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, nixEvalContextError(ctxErr, stderr)
		}

		return nil, nixEvalFailure(err, stderr)
	}

	return stdout, nil
}

func nixEvalContextError(ctxErr error, stderr []byte) error {
	reason := "interrupted"
	if errors.Is(ctxErr, context.DeadlineExceeded) {
		reason = "timed out"
	}

	if detail := strings.TrimSpace(string(stderr)); detail != "" {
		return fmt.Errorf("nix eval %s: %w: %s", reason, ctxErr, detail)
	}

	return fmt.Errorf("nix eval %s: %w", reason, ctxErr)
}

func nixEvalFailure(err error, stderr []byte) error {
	if detail := strings.TrimSpace(string(stderr)); detail != "" {
		return fmt.Errorf("nix eval failed: %w: %s", err, detail)
	}

	return fmt.Errorf("nix eval failed: %w", err)
}

// Escapes a string in such a way that it won't brick Nix
func nixString(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`${`, `\${`,
		"\n", `\n`,
	)

	return `"` + replacer.Replace(s) + `"`
}

// nixSystem is the Nix system string for the host running gopowder.
func nixSystem() string {
	return nixSystemFor(runtime.GOOS, runtime.GOARCH)
}

// nixSystemFor maps a Go OS/arch pair onto the Nix system string.
func nixSystemFor(goos string, goarch string) string {
	arch := "x86_64"
	if goarch == "arm64" {
		arch = "aarch64"
	}

	return arch + "-" + goos
}
