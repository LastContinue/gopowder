package nix

import (
	"errors"
	"reflect"
	"testing"
)

const decoderErrorString = "Decoder error"

type MockDecoder struct{}

func (m MockDecoder) DecodeIntoFlakeSettings(config string, fs *FlakeSettings) error {
	pd := PackageDetails{
		Ignore:    []string{"PkgIgnore"},
		Overrides: map[string]string{"PkgOverride": "PkgOverridden"},
	}

	fs.FlakeDir = "/a/good/path"
	fs.FlakeConfigName = "Good Config Name"
	fs.PackageDetails = &pd

	return nil
}

type MockDecoderNoConfigName struct{}

func (m MockDecoderNoConfigName) DecodeIntoFlakeSettings(config string, fs *FlakeSettings) error {
	fs.FlakeDir = "/a/good/path"
	return nil
}

type MockDecoderThrowsError struct{}

func (m MockDecoderThrowsError) DecodeIntoFlakeSettings(config string, fs *FlakeSettings) error {
	return errors.New(decoderErrorString)
}

type MockHostName struct {
	name string
	err  error
}

func (m MockHostName) HostName() (string, error) {
	return m.name, m.err
}

type MockEval struct{}

func (m MockEval) getMockPackages() []Package {

	return []Package{
		{
			Name:           "PkgA",
			CurrentVersion: new("1.0"),
		},
		{
			Name:           "PkgB",
			CurrentVersion: nil,
		},
		{
			Name:           "PkgC",
			CurrentVersion: new(" "),
		},
		{
			Name:           "PkgD",
			CurrentVersion: new("some_weird_setup"),
		},
		{
			Name:           "PkgIgnore",
			CurrentVersion: new("1.0.1"),
		},
		{
			Name:           "PkgOverride",
			CurrentVersion: new("1.0"),
		},
	}
}

func (m MockEval) getPackages(_flakeDir string, _configName string) ([]Package, error) {
	return m.getMockPackages(), nil
}

func (m MockEval) getUnstableVersions(_names []string) (map[string]*string, error) {
	return map[string]*string{
		"PkgA":          new("2.0"),
		"PkgD":          new("2.0"),
		"PkgOverridden": new("2.0"),
	}, nil
}

type MockUnstableVersionErrorsEval struct {
	MockEval
}

func (m MockUnstableVersionErrorsEval) getUnstableVersions(_names []string) (map[string]*string, error) {
	return nil, errors.New("getUnstableVersions error")
}

type MockAllErrorEval struct {
	MockEval
}

func (m MockAllErrorEval) getPackages(_flakeDir string, _configName string) ([]Package, error) {
	return nil, errors.New("getPackages error")
}

func TestNewFlakeSettings(t *testing.T) {

	hostName := "MockHostName"

	flakeSettings, err := NewFlakeSettings("config.toml", MockDecoder{}, MockEval{}, MockHostName{name: hostName})
	if err != nil {
		t.Fatalf("NewFlakeSettings instantiation error: %v", err)
	}

	// A decoder that sets no config name forces the host name fallback
	flakeSettingsNoConfigName, err := NewFlakeSettings("config.toml", MockDecoderNoConfigName{}, MockEval{}, MockHostName{name: hostName})
	if err != nil {
		t.Fatalf("NewFlakeSettings instantiation error: %v", err)
	}

	_, badDecoderErr := NewFlakeSettings("config.toml", MockDecoderThrowsError{}, MockEval{}, MockHostName{name: hostName})

	tests := []struct {
		name string
		got  string
		want string
	}{
		{
			name: "Sets FlakeDir Name",
			got:  flakeSettings.FlakeDir,
			want: "/a/good/path",
		},
		{
			name: "Sets FlakeConfig Name",
			got:  flakeSettings.FlakeConfigName,
			want: "Good Config Name",
		},
		{
			name: "Sets FlakeConfig to Default When None Set",
			got:  flakeSettingsNoConfigName.FlakeConfigName,
			want: hostName,
		},
		{
			name: "Bad decoding throws error",
			got:  badDecoderErr.Error(),
			want: decoderErrorString,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			if tt.got != tt.want {
				t.Errorf("Expected FlakeSettings value to be %v, was actually, %v", tt.want, tt.got)
			}
		})
	}
}

func TestNewFlakeSettings_HostNameFallback(t *testing.T) {
	tests := []struct {
		name     string
		decoder  Decoder
		hostName GetsHostName
		wantName string
		wantErr  bool
	}{
		{
			name:     "ignores host name when the config sets one",
			decoder:  MockDecoder{},
			hostName: MockHostName{err: errors.New("should not be called")},
			wantName: "Good Config Name",
		},
		{
			name:     "returns the host name when the config leaves it unset",
			decoder:  MockDecoderNoConfigName{},
			hostName: MockHostName{name: "Legit-Host-Name"},
			wantName: "Legit-Host-Name",
		},
		{
			name:     "propagates host name errors",
			decoder:  MockDecoderNoConfigName{},
			hostName: MockHostName{err: errors.New("scutil failed")},
			wantErr:  true,
		},
		{
			name:     "rejects an empty host name",
			decoder:  MockDecoderNoConfigName{},
			hostName: MockHostName{name: ""},
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewFlakeSettings("config.toml", tt.decoder, MockEval{}, tt.hostName)

			if (err != nil) != tt.wantErr {
				t.Fatalf("NewFlakeSettings() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				return
			}

			if got.FlakeConfigName != tt.wantName {
				t.Errorf("FlakeConfigName = %q, want %q", got.FlakeConfigName, tt.wantName)
			}
		})
	}
}

func TestFlakeSettings_StringReturningMethods(t *testing.T) {

	flakeSettings, err := NewFlakeSettings("config.toml", MockDecoder{}, MockEval{}, MockHostName{name: "MockHostName"})

	if err != nil {
		t.Fatalf("NewFlakeSettings instantiation error: %v", err)
	}

	tests := []struct {
		name       string
		method     func() string
		methodName string // There's a way to do this with reflect, but this is more clear for me right now
		want       string
	}{
		{
			name:       "Gets Path",
			method:     flakeSettings.Path,
			methodName: ".Path()",
			want:       "/a/good/path",
		}, {
			name:       "Gets ConfigName",
			method:     flakeSettings.ConfigName,
			methodName: ".ConfigName()",
			want:       "Good Config Name",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			have := tt.method()

			if have != tt.want {
				t.Errorf("Expected '%s' to be '%v', was actually, '%v'", tt.methodName, tt.want, have)
			}
		})
	}
}

func TestFlakeSettings_GetPackages(t *testing.T) {
	eval := MockEval{}
	flakeSettings, err := NewFlakeSettings("config.toml", MockDecoder{}, eval, MockHostName{name: "MockHostName"})
	if err != nil {
		t.Fatalf("NewFlakeSettings instantiation error: %v", err)
	}

	allErrorsFlakeSettings, err := NewFlakeSettings("config.toml", MockDecoder{}, MockAllErrorEval{}, MockHostName{name: "MockHostName"})
	if err != nil {
		t.Fatalf("NewFlakeSettings instantiation error: %v", err)
	}

	allPackages := eval.getMockPackages()

	overridePkg := allPackages[5]
	overridePkg.Name = "PkgOverride (PkgOverridden)"

	tests := []struct {
		name     string
		settings GetsPackages
		wantErr  bool
		want     []PackageCheck
	}{
		{
			// PkgB (nil version) and PkgC (empty version) can't be looked up,
			// PkgIgnore is configured to be ignored
			name:     "Filters ignores and non-versioned packages, applies overrides",
			settings: flakeSettings,
			wantErr:  false,
			want: []PackageCheck{
				{Package: allPackages[0], LookupName: "PkgA"},
				{Package: allPackages[3], LookupName: "PkgD"},
				{Package: overridePkg, LookupName: "PkgOverridden"},
			},
		},
		{
			name:     "Handles errors from getPackages",
			settings: allErrorsFlakeSettings,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			got, err := tt.settings.GetPackages()

			if (err != nil) != tt.wantErr {
				t.Errorf("GetPackages() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Expected GetPackages() to be '%v', was actually, '%v'", tt.want, got)
			}
		})
	}
}

// A config without a [pkgs] section must not panic
func TestFlakeSettings_GetPackagesWithoutPkgsSection(t *testing.T) {
	noPkgsSettings, err := NewFlakeSettings("config.toml", MockDecoderNoConfigName{}, MockEval{}, MockHostName{name: "MockHostName"})
	if err != nil {
		t.Fatalf("NewFlakeSettings instantiation error: %v", err)
	}

	allPackages := MockEval{}.getMockPackages()

	// Without a [pkgs] section nothing is ignored, so PkgIgnore survives too
	want := []PackageCheck{
		{Package: allPackages[0], LookupName: "PkgA"},
		{Package: allPackages[3], LookupName: "PkgD"},
		{Package: allPackages[4], LookupName: "PkgIgnore"},
		{Package: allPackages[5], LookupName: "PkgOverride"},
	}

	got, err := noPkgsSettings.GetPackages()
	if err != nil {
		t.Fatalf("GetPackages() error = %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Expected GetPackages() to be '%v', was actually, '%v'", want, got)
	}
}

func TestFlakeSettings_GetUnstableVersions(t *testing.T) {
	flakeSettings, err := NewFlakeSettings("config.toml", MockDecoder{}, MockEval{}, MockHostName{name: "MockHostName"})
	if err != nil {
		t.Fatalf("NewFlakeSettings instantiation error: %v", err)
	}

	unstableEval := MockUnstableVersionErrorsEval{}
	unstableFlakeSettings, err := NewFlakeSettings("config.toml", MockDecoder{}, unstableEval, MockHostName{name: "MockHostName"})
	if err != nil {
		t.Fatalf("NewFlakeSettings instantiation error: %v", err)
	}

	got, err := flakeSettings.GetUnstableVersions([]string{"PkgA"})
	if err != nil {
		t.Fatalf("GetUnstableVersions() error = %v", err)
	}

	want := map[string]*string{
		"PkgA":          new("2.0"),
		"PkgD":          new("2.0"),
		"PkgOverridden": new("2.0"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Expected GetUnstableVersions() to be '%v', was actually, '%v'", want, got)
	}

	if _, err := unstableFlakeSettings.GetUnstableVersions([]string{"PkgA"}); err == nil {
		t.Error("Expected GetUnstableVersions() to return an error")
	}

	// With nothing to look up, the generator must not be called at all
	empty, err := unstableFlakeSettings.GetUnstableVersions(nil)
	if err != nil {
		t.Errorf("GetUnstableVersions() with no names should not error, got %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("Expected GetUnstableVersions() with no names to be empty, was actually, '%v'", empty)
	}
}
