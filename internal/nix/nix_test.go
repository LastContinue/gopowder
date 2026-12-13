package nix

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jedib0t/go-pretty/v6/table"
)

type mockSetting struct{}

func (m mockSetting) getMockPackages() []Package {

	return []Package{
		{
			Name:           "PkgA",
			CurrentVersion: new("1.0.1"),
		},
		{
			Name:           "PkgB",
			CurrentVersion: new("1.0.1"),
		},
		{
			Name:           "PkgC",
			CurrentVersion: new("some_weird_setup"),
		},
	}
}

// getMockPackagesWithUpdates is what Run should produce from
// getMockPackages and GetUnstableVersions
func (m mockSetting) getMockPackagesWithUpdates() []Package {

	return []Package{
		{
			Name:           "PkgA",
			CurrentVersion: new("1.0.1"),
			Update:         new("1.0.2"),
		},
		{
			// GetUnstableVersions has no version for PkgB, so it is reported as
			// missing from nixpkgs rather than as an update
			Name:           "PkgB",
			CurrentVersion: new("1.0.1"),
			NotInNixpkgs:   true,
		},
		{
			Name:           "PkgC",
			CurrentVersion: new("some_weird_setup"),
			Update:         new("even_weirder_setup"),
		},
	}
}

func (m mockSetting) Path() string {
	return "mock/flake/path"
}

func (m mockSetting) ConfigName() string {
	return "mockConfigName"
}

func (m mockSetting) GetPackages() ([]PackageCheck, error) {
	packages := m.getMockPackages()
	checks := make([]PackageCheck, 0, len(packages))

	for _, pkg := range packages {
		checks = append(checks, PackageCheck{Package: pkg, LookupName: pkg.Name})
	}

	return checks, nil
}

func (m mockSetting) GetUnstableVersions(_ []string) (map[string]*string, error) {
	return map[string]*string{
		"PkgA": new("1.0.2"),
		// nil means "not in nixpkgs" (renamed, broken, etc) and is not an update
		"PkgB": nil,
		"PkgC": new("even_weirder_setup"),
	}, nil
}

type mockSettingPackageErrors struct {
	mockSetting
}

func (m mockSettingPackageErrors) GetPackages() ([]PackageCheck, error) {
	return nil, errors.New("getPackages error")
}

type mockSettingVersionErrors struct {
	mockSetting
}

func (m mockSettingVersionErrors) GetUnstableVersions(_ []string) (map[string]*string, error) {
	return nil, errors.New("getUnstableVersions error")
}

// mockSettingNilVersion returns a package with no current version, which
// FlakeSettings.GetPackages would normally have filtered out. Run must not
// panic on it: such a package simply can never have an update.
type mockSettingNilVersion struct {
	mockSetting
}

func (m mockSettingNilVersion) GetPackages() ([]PackageCheck, error) {
	return []PackageCheck{
		{Package: Package{Name: "PkgA"}, LookupName: "PkgA"},
	}, nil
}

func TestRun_Packages(t *testing.T) {
	ms := mockSetting{}

	tests := []struct {
		name     string
		settings GetsPackages
		want     []Package
	}{
		{
			name:     "Gets Packages",
			settings: ms,
			want:     ms.getMockPackagesWithUpdates(),
		},
		{
			// mockSetting.GetUnstableVersions does return a version for PkgA,
			// so this used to dereference a nil CurrentVersion
			name:     "Package without a current version never gets an update",
			settings: mockSettingNilVersion{},
			want:     []Package{{Name: "PkgA"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			rs, err := Run(tt.settings)
			if err != nil {
				t.Error(err)
			}

			if !reflect.DeepEqual(rs.Packages, tt.want) {
				t.Errorf("Expected rs.Packages to be %v, was actually, %v", tt.want, rs.Packages)
			}
		})
	}
}

// 'Run' does control what goes into RunSummary.UpdateNames so we can test it here
func TestRun_Updates(t *testing.T) {

	tests := []struct {
		name     string
		settings GetsPackages
		want     []string
	}{
		{
			name:     "Packages with updates are returned in RunSummary.UpdateNames",
			settings: mockSetting{},
			want:     []string{"PkgA", "PkgC"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			rs, err := Run(tt.settings)
			if err != nil {
				t.Error(err)
			}

			if !slices.Equal(rs.UpdateNames, tt.want) {
				t.Errorf("Expected rs.UpdateNames to be %v, was actually, %v", tt.want, rs.UpdateNames)
			}
		})
	}
}

func TestRun_MissingNames(t *testing.T) {
	rs, err := Run(mockSetting{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := []string{"PkgB"}
	if !slices.Equal(rs.MissingNames, want) {
		t.Errorf("Expected rs.MissingNames to be %v, was actually, %v", want, rs.MissingNames)
	}

	if slices.Contains(rs.UpdateNames, "PkgB") {
		t.Error("a package missing from nixpkgs must not be reported as an update")
	}
}

func TestRun_Errors(t *testing.T) {
	tests := []struct {
		name     string
		settings GetsPackages
	}{
		{
			name:     "propagates GetPackages errors",
			settings: mockSettingPackageErrors{},
		},
		{
			name:     "propagates GetUnstableVersions errors",
			settings: mockSettingVersionErrors{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			if _, err := Run(tt.settings); err == nil {
				t.Error("Expected Run to return an error")
			}
		})
	}
}

func TestLookupNames(t *testing.T) {
	checks := []PackageCheck{
		{Package: Package{Name: "PkgA"}, LookupName: "PkgA"},
		{Package: Package{Name: "PkgOverride (PkgOverridden)"}, LookupName: "PkgOverridden"},
		{Package: Package{Name: "PkgB"}, LookupName: "PkgA"},
	}

	want := []string{"PkgA", "PkgOverridden"}

	if got := lookupNames(checks); !slices.Equal(got, want) {
		t.Errorf("Expected lookupNames to be %v, was actually, %v", want, got)
	}
}

func TestRunSummary_ToTable(t *testing.T) {

	packages := []Package{
		{
			Name:           "PkgA",
			CurrentVersion: new("1.0.0"),
			Update:         new("1.0.1"),
		},
		{

			Name:           "PkgB",
			CurrentVersion: new("2.0"),
			Update:         nil,
		},
		{

			Name:           "PkgC",
			CurrentVersion: new("something else"),
			Update:         nil,
		},
	}

	tests := []struct {
		name         string
		summary      RunSummary
		updatedNames []string
		want         []table.Row
	}{
		{
			name: "ToTable returns correct rows",
			summary: RunSummary{
				Packages: packages,
			},
			want: []table.Row{
				{"Name", "Current Version", "Update"},
				{"PkgA", "1.0.0", "1.0.1"},
				{"PkgB", "2.0", ""},
				{"PkgC", "something else", ""},
			},
		},
		{
			name: "ToTable handles a package with no current version",
			summary: RunSummary{
				Packages: []Package{{Name: "PkgA"}},
			},
			want: []table.Row{
				{"Name", "Current Version", "Update"},
				{"PkgA", "", ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tableRows := tt.summary.ToTable()

			if !reflect.DeepEqual(tableRows, tt.want) {
				t.Errorf("Expected tableRows to be %v, was actually, %v", tt.want, tableRows)
			}
		})
	}
}

func TestPackage_isNonVersioned(t *testing.T) {
	tests := []struct {
		name           string
		currentVersion *string
		want           bool
	}{
		{
			name: "nil version",
			want: true,
		},
		{
			name:           "empty version",
			currentVersion: new(""),
			want:           true,
		},
		{
			name:           "whitespace only version",
			currentVersion: new(" \t\n "),
			want:           true,
		},
		{
			name:           "version with surrounding whitespace",
			currentVersion: new(" 1.2.3 "),
			want:           false,
		},
		{
			name:           "version",
			currentVersion: new("1.2.3"),
			want:           false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Package{CurrentVersion: tt.currentVersion}

			if got := p.isNonVersioned(); got != tt.want {
				t.Errorf("isNonVersioned() = %t, want %t", got, tt.want)
			}
		})
	}
}
