package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jessevdk/go-flags"
	"github.com/lastcontinue/gopowder/internal/nix"
)

// mockNix returns a canned summary, or an error when err is set.
type mockNix struct {
	summary *nix.RunSummary
	err     error
}

func (r mockNix) Run(_ string) (*nix.RunSummary, error) {
	if r.err != nil {
		return nil, r.err
	}
	if r.summary != nil {
		return r.summary, nil
	}

	return &nix.RunSummary{}, nil
}

func TestRun_Flags(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantErr     bool
		errType     flags.ErrorType
		errContains string
	}{
		{
			name:    "passes nothing",
			args:    make([]string, 0),
			wantErr: false,
		},
		{
			name:        "passes --config with no value",
			args:        []string{"--config"},
			wantErr:     true,
			errType:     flags.ErrExpectedArgument,
			errContains: "expected argument for flag",
		},
		{
			name:        "unknown flag passed",
			args:        []string{"--config", "config.toml", "--unknown-flag"},
			wantErr:     true,
			errType:     flags.ErrUnknownFlag,
			errContains: "unknown flag",
		},
		{
			// Since we had to mess with how '--help' is handled,
			// having a test for it isn't a bad idea. Yes, '--help' is an error in
			// go-flags
			name:        "passes --help",
			args:        []string{"--help"},
			wantErr:     true,
			errType:     flags.ErrHelp,
			errContains: "[OPTIONS]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := RunDependencies{
				Runner: mockNix{},
				Output: func(_rs *nix.RunSummary) {},
				SendNotifications: func(_condition bool, updates []string) error {
					return nil
				},
			}

			err := run(tt.args, deps)

			if (err != nil) != tt.wantErr {
				t.Fatalf("run() error = %v, wantErr %v", err, tt.wantErr)
			}

			if err != nil {
				var flagsErr *flags.Error
				if !errors.As(err, &flagsErr) {
					t.Fatalf("expected a *flags.Error, got %T", err)
				}

				if flagsErr.Type != tt.errType {
					t.Errorf("expected flag error type %v, got %v", tt.errType, flagsErr.Type)
				}

				if !strings.Contains(flagsErr.Message, tt.errContains) {
					t.Errorf("expected error message to contain %q, got %q", tt.errContains, flagsErr.Message)
				}
			}
		})
	}
}

func TestRun_Notification(t *testing.T) {
	notifyCalled := errors.New("Notify Called in Mock")
	tests := []struct {
		name    string
		args    []string
		wantErr bool
		err     error
	}{
		{
			name:    "passes --notify calls SendNotifications",
			args:    []string{"-n"},
			wantErr: true,
			err:     notifyCalled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deps := RunDependencies{
				Runner: mockNix{},
				Output: func(_rs *nix.RunSummary) {},
				SendNotifications: func(_condition bool, updates []string) error {
					return notifyCalled
				},
			}

			err := run(tt.args, deps)

			if (err != nil) != tt.wantErr {
				t.Fatalf("run() error = %v, wantErr %v", err, tt.wantErr)
			}

			if err != nil {
				if !errors.Is(err, notifyCalled) {
					t.Errorf("expected error message to contain %q, got %q", tt.err, err)
				}
			}
		})
	}
}

// recordingDeps returns dependencies that record how they were called.
type recordingDeps struct {
	outputCalled      bool
	outputSummary     *nix.RunSummary
	notifyCalled      bool
	notifyCondition   bool
	notifiedPackages  []string
	sendNotifications error
}

func (d *recordingDeps) deps(runner NixRunner) RunDependencies {
	return RunDependencies{
		Runner: runner,
		Output: func(rs *nix.RunSummary) {
			d.outputCalled = true
			d.outputSummary = rs
		},
		SendNotifications: func(condition bool, updated []string) error {
			d.notifyCalled = true
			d.notifyCondition = condition
			d.notifiedPackages = updated
			return d.sendNotifications
		},
	}
}

type errNix struct{ err error }

func (r errNix) Run(_ string) (*nix.RunSummary, error) {
	return nil, r.err
}

func TestRun_OutputsSummary(t *testing.T) {
	summary := &nix.RunSummary{
		Packages:    []nix.Package{{Name: "PkgA"}},
		UpdateNames: []string{"PkgA"},
	}

	rec := &recordingDeps{}

	if err := run(nil, rec.deps(mockNix{summary: summary})); err != nil {
		t.Fatalf("run() error = %v", err)
	}

	if !rec.outputCalled {
		t.Error("expected Output to be called")
	}
	if rec.outputSummary != summary {
		t.Errorf("Output received %v, want %v", rec.outputSummary, summary)
	}
}

func TestRun_PropagatesRunnerError(t *testing.T) {
	wantErr := errors.New("nix exploded")

	rec := &recordingDeps{}

	if err := run(nil, rec.deps(errNix{err: wantErr})); !errors.Is(err, wantErr) {
		t.Errorf("run() error = %v, want %v", err, wantErr)
	}

	if rec.outputCalled {
		t.Error("Output should not be called when the runner fails")
	}
}

func TestRun_PropagatesNotificationError(t *testing.T) {
	wantErr := errors.New("notification failed")

	rec := &recordingDeps{sendNotifications: wantErr}

	err := run([]string{"-n"}, rec.deps(mockNix{summary: &nix.RunSummary{UpdateNames: []string{"PkgA"}}}))
	if !errors.Is(err, wantErr) {
		t.Errorf("run() error = %v, want %v", err, wantErr)
	}

	if !rec.notifyCalled {
		t.Error("expected SendNotifications to be called")
	}
	if !rec.notifyCondition {
		t.Error("expected the notification condition to be true with updates")
	}
	if len(rec.notifiedPackages) != 1 || rec.notifiedPackages[0] != "PkgA" {
		t.Errorf("notified packages = %v, want [PkgA]", rec.notifiedPackages)
	}
}

// --notify with nothing to report must still call SendNotifications, but with
// a false condition, so the notifier can stay silent.
func TestRun_NotifyWithoutUpdates(t *testing.T) {
	rec := &recordingDeps{}

	if err := run([]string{"-n"}, rec.deps(mockNix{summary: &nix.RunSummary{}})); err != nil {
		t.Fatalf("run() error = %v", err)
	}

	if !rec.notifyCalled {
		t.Error("expected SendNotifications to be called")
	}
	if rec.notifyCondition {
		t.Error("expected the notification condition to be false without updates")
	}
}

type configRecordingNix struct{ config *string }

func (r configRecordingNix) Run(config string) (*nix.RunSummary, error) {
	*r.config = config
	return &nix.RunSummary{}, nil
}

func TestRun_CustomConfigPathIsPassedToRunner(t *testing.T) {
	var gotConfig string

	rec := &recordingDeps{}

	if err := run([]string{"-c", "/tmp/some-config.toml"}, rec.deps(configRecordingNix{config: &gotConfig})); err != nil {
		t.Fatalf("run() error = %v", err)
	}

	if gotConfig != "/tmp/some-config.toml" {
		t.Errorf("runner received config %q, want %q", gotConfig, "/tmp/some-config.toml")
	}
}

func TestRun_BenchmarkFlagRuns(t *testing.T) {
	rec := &recordingDeps{}

	if err := run([]string{"--benchmark"}, rec.deps(mockNix{})); err != nil {
		t.Fatalf("run() error = %v", err)
	}

	if !rec.outputCalled {
		t.Error("expected Output to be called with --benchmark")
	}
}

func TestRealFileDecoder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	contents := "flake_dir = \"/some/flake\"\nflake_config_name = \"SomeConfig\"\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	var settings nix.FlakeSettings
	if err := realFileDecoder().DecodeIntoFlakeSettings(path, &settings); err != nil {
		t.Fatalf("DecodeIntoFlakeSettings() error = %v", err)
	}

	if settings.FlakeDir != "/some/flake" {
		t.Errorf("FlakeDir = %q, want %q", settings.FlakeDir, "/some/flake")
	}
	if settings.FlakeConfigName != "SomeConfig" {
		t.Errorf("FlakeConfigName = %q, want %q", settings.FlakeConfigName, "SomeConfig")
	}
}

// A config that is missing everywhere must fail during decoding, before Nix is
// ever started. Pointing HOME at a temp dir keeps the fallback config out of
// the picture
func TestFlakeBasedNixRun_MissingConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	_, err := FlakeBasedNix{}.Run("/definitely/not/here.toml")
	if err == nil {
		t.Fatal("expected an error for a missing config")
	}

	if !strings.Contains(err.Error(), "no such file or directory") {
		t.Errorf("expected a missing file error, got %v", err)
	}
}
