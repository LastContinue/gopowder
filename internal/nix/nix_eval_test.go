package nix

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// stubNixEval replaces the real `nix eval` runner for the duration of a test.
func stubNixEval(t *testing.T, fn func(context.Context, ...string) ([]byte, []byte, error)) {
	t.Helper()

	original := nixEvalRunner
	nixEvalRunner = fn

	t.Cleanup(func() {
		nixEvalRunner = original
	})
}

func TestNixString(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "simple", in: "nixVersions.latest", want: `"nixVersions.latest"`},
		{name: "double quote", in: `with"quote`, want: `"with\"quote"`},
		{name: "backslash", in: `back\slash`, want: `"back\\slash"`},
		{name: "interpolation", in: "${evil}", want: `"\${evil}"`},
		{name: "newline", in: "line\nbreak", want: `"line\nbreak"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nixString(tt.in); got != tt.want {
				t.Errorf("nixString(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestNixSystemFor(t *testing.T) {
	tests := []struct {
		name   string
		goos   string
		goarch string
		want   string
	}{
		{name: "darwin amd64", goos: "darwin", goarch: "amd64", want: "x86_64-darwin"},
		{name: "darwin arm64", goos: "darwin", goarch: "arm64", want: "aarch64-darwin"},
		{name: "linux arm64", goos: "linux", goarch: "arm64", want: "aarch64-linux"},
		{name: "unknown arch defaults to x86_64", goos: "linux", goarch: "386", want: "x86_64-linux"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nixSystemFor(tt.goos, tt.goarch); got != tt.want {
				t.Errorf("nixSystemFor(%q, %q) = %q, want %q", tt.goos, tt.goarch, got, tt.want)
			}
		})
	}
}

func TestGetPackages(t *testing.T) {
	t.Run("decodes packages and builds the installable", func(t *testing.T) {
		var gotArgs []string
		stubNixEval(t, func(_ context.Context, args ...string) ([]byte, []byte, error) {
			gotArgs = args
			return []byte(`[{"name":"pkg-a","version":"1.0"},{"name":"pkg-b","version":""}]`), nil, nil
		})

		got, err := NixEval{}.getPackages("/flake", "cfg")
		if err != nil {
			t.Fatalf("getPackages() error = %v", err)
		}

		want := []Package{
			{Name: "pkg-a", CurrentVersion: new("1.0")},
			{Name: "pkg-b", CurrentVersion: new("")},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("getPackages() = %v, want %v", got, want)
		}

		if len(gotArgs) != 4 {
			t.Fatalf("expected 4 nix eval arguments, got %v", gotArgs)
		}
		if gotArgs[0] != "--json" || gotArgs[1] != "--apply" {
			t.Errorf("unexpected flags: %v", gotArgs[:2])
		}
		if gotArgs[2] != describePackagesExpr {
			t.Errorf("expected the describe expression, got %q", gotArgs[2])
		}
		if wantInstallable := `/flake#darwinConfigurations."cfg"`; gotArgs[3] != wantInstallable {
			t.Errorf("installable = %q, want %q", gotArgs[3], wantInstallable)
		}
	})

	t.Run("propagates runner errors", func(t *testing.T) {
		wantErr := errors.New("nix failed")
		stubNixEval(t, func(context.Context, ...string) ([]byte, []byte, error) {
			return nil, nil, wantErr
		})

		_, err := NixEval{}.getPackages("/flake", "cfg")
		if !errors.Is(err, wantErr) {
			t.Errorf("getPackages() error = %v, want %v", err, wantErr)
		}
	})

	t.Run("reports invalid json", func(t *testing.T) {
		stubNixEval(t, func(context.Context, ...string) ([]byte, []byte, error) {
			return []byte(`not json`), nil, nil
		})

		_, err := NixEval{}.getPackages("/flake", "cfg")
		if err == nil || !strings.Contains(err.Error(), "json unmarshal failed") {
			t.Errorf("expected a json unmarshal error, got %v", err)
		}
	})
}

func TestGetUnstableVersions(t *testing.T) {
	t.Run("returns an empty map without calling nix when there is nothing to look up", func(t *testing.T) {
		called := false
		stubNixEval(t, func(context.Context, ...string) ([]byte, []byte, error) {
			called = true
			return nil, nil, nil
		})

		got, err := NixEval{}.getUnstableVersions(nil)
		if err != nil {
			t.Fatalf("getUnstableVersions() error = %v", err)
		}
		if len(got) != 0 {
			t.Errorf("expected an empty map, got %v", got)
		}
		if called {
			t.Error("nix should not be called when there are no names")
		}
	})

	t.Run("decodes versions and builds the installable", func(t *testing.T) {
		var gotArgs []string
		stubNixEval(t, func(_ context.Context, args ...string) ([]byte, []byte, error) {
			gotArgs = args
			return []byte(`{"pkg-a":"2.0","pkg-b":null}`), nil, nil
		})

		got, err := NixEval{}.getUnstableVersions([]string{"pkg-a", "pkg-b"})
		if err != nil {
			t.Fatalf("getUnstableVersions() error = %v", err)
		}

		want := map[string]*string{
			"pkg-a": new("2.0"),
			"pkg-b": nil,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("getUnstableVersions() = %v, want %v", got, want)
		}

		if len(gotArgs) != 4 {
			t.Fatalf("expected 4 nix eval arguments, got %v", gotArgs)
		}
		if !strings.Contains(gotArgs[2], `"pkg-a"`) || !strings.Contains(gotArgs[2], `"pkg-b"`) {
			t.Errorf("expected both names in the expression, got %q", gotArgs[2])
		}
		wantInstallable := unstableFlake + "#legacyPackages." + nixSystem()
		if gotArgs[3] != wantInstallable {
			t.Errorf("installable = %q, want %q", gotArgs[3], wantInstallable)
		}
	})

	// Dotted overrides like nixVersions.latest are attribute paths. Resolving
	// them with ${n} asks for one attribute literally named
	// "nixVersions.latest", which silently reports every dotted override as
	// missing from nixpkgs.
	t.Run("resolves dotted names as attribute paths", func(t *testing.T) {
		if !strings.Contains(unstableVersionsExpr, "attrByPath") {
			t.Error("dotted lookup names must be resolved with attrByPath, not ${n}")
		}
		if !strings.Contains(unstableVersionsExpr, `splitString "."`) {
			t.Error("lookup names must be split on dots into an attribute path")
		}
	})

	t.Run("propagates runner errors", func(t *testing.T) {
		wantErr := errors.New("nix failed")
		stubNixEval(t, func(context.Context, ...string) ([]byte, []byte, error) {
			return nil, nil, wantErr
		})

		_, err := NixEval{}.getUnstableVersions([]string{"pkg-a"})
		if !errors.Is(err, wantErr) {
			t.Errorf("getUnstableVersions() error = %v, want %v", err, wantErr)
		}
	})

	t.Run("reports invalid json", func(t *testing.T) {
		stubNixEval(t, func(context.Context, ...string) ([]byte, []byte, error) {
			return []byte(`not json`), nil, nil
		})

		_, err := NixEval{}.getUnstableVersions([]string{"pkg-a"})
		if err == nil || !strings.Contains(err.Error(), "json unmarshal failed") {
			t.Errorf("expected a json unmarshal error, got %v", err)
		}
	})
}

func TestRunNixEval(t *testing.T) {
	t.Run("returns stdout on success", func(t *testing.T) {
		stubNixEval(t, func(context.Context, ...string) ([]byte, []byte, error) {
			return []byte("stdout"), nil, nil
		})

		got, err := runNixEval("--json")
		if err != nil {
			t.Fatalf("runNixEval() error = %v", err)
		}
		if string(got) != "stdout" {
			t.Errorf("runNixEval() = %q, want %q", got, "stdout")
		}
	})

	t.Run("folds stderr into failures", func(t *testing.T) {
		stubNixEval(t, func(context.Context, ...string) ([]byte, []byte, error) {
			return nil, []byte("  bad flake\n"), errors.New("exit status 1")
		})

		_, err := runNixEval("--json")
		if err == nil {
			t.Fatal("expected an error")
		}
		if !strings.Contains(err.Error(), "nix eval failed") {
			t.Errorf("expected the failure to be reported, got %v", err)
		}
		if !strings.Contains(err.Error(), "bad flake") {
			t.Errorf("expected stderr to be included, got %v", err)
		}
	})

	t.Run("reports the context deadline instead of the kill signal", func(t *testing.T) {
		originalTimeout := nixEvalTimeout
		nixEvalTimeout = 10 * time.Millisecond
		t.Cleanup(func() { nixEvalTimeout = originalTimeout })

		stubNixEval(t, func(ctx context.Context, _ ...string) ([]byte, []byte, error) {
			<-ctx.Done()
			return nil, []byte("timed out"), ctx.Err()
		})

		_, err := runNixEval("--json")
		if err == nil {
			t.Fatal("expected an error")
		}
		if !strings.Contains(err.Error(), "nix eval timed out") {
			t.Errorf("expected a timeout error, got %v", err)
		}
		if !strings.Contains(err.Error(), context.DeadlineExceeded.Error()) {
			t.Errorf("expected the deadline to be reported, got %v", err)
		}
	})

	t.Run("omits the stderr separator when there is no stderr", func(t *testing.T) {
		stubNixEval(t, func(context.Context, ...string) ([]byte, []byte, error) {
			return nil, nil, errors.New("exit status 1")
		})

		_, err := runNixEval("--json")
		if err == nil {
			t.Fatal("expected an error")
		}
		if strings.HasSuffix(err.Error(), ": ") {
			t.Errorf("expected no trailing separator, got %q", err.Error())
		}
	})
}

// The real runner must surface a missing binary as an error instead of
// panicking. Emptying PATH makes that deterministic and keeps the test from
// depending on a Nix install.
func TestNixEvalRunnerReportsMissingBinary(t *testing.T) {
	t.Setenv("PATH", "")

	stdout, stderr, err := nixEvalRunner(context.Background(), "--json")
	if err == nil {
		t.Fatal("expected an error when nix is not on PATH")
	}
	if len(stdout) != 0 || len(stderr) != 0 {
		t.Errorf("expected no output, got stdout=%q stderr=%q", stdout, stderr)
	}
}
