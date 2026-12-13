package nix

import (
	"errors"
	"fmt"
	"os"
	"slices"
)

type FlakeSettings struct {
	FlakeDir        string          `toml:"flake_dir"`
	FlakeConfigName string          `toml:"flake_config_name"`
	PackageDetails  *PackageDetails `toml:"pkgs"`
	dataGenerator   getsNixData
}

type PackageDetails struct {
	Ignore    []string
	Overrides map[string]string
}

func (f FlakeSettings) Path() string {
	return f.FlakeDir
}

func (f FlakeSettings) ConfigName() string {
	return f.FlakeConfigName
}

// GetPackages fetches every package in the flake with a single nix eval and
// drops the ones that cannot be checked: ignored packages, and packages with
// no version (things like darwin-manpages cannot be looked up in nixpkgs).
//
// Overridden packages keep their local name, annotated with the nixpkgs name,
// but remember which attribute their version should be looked up under.
func (f FlakeSettings) GetPackages() ([]PackageCheck, error) {

	packages, err := f.dataGenerator.getPackages(f.FlakeDir, f.FlakeConfigName)
	if err != nil {
		return nil, err
	}

	details := f.packageDetails()
	checks := make([]PackageCheck, 0, len(packages))

	for _, pkg := range packages {
		// Don't look for updates for ignored packages. Additionally,
		// some packages, things like darwin-help, darwin-manpages, etc
		// don't have a version and can't be fetched from Nixpkgs (and therefor
		// cannot be updated by the method this app uses)
		// In that case, just skip them. If you're not seeing packages (that you know
		// you have installed) in the output table, this could be why
		if slices.Contains(details.Ignore, pkg.Name) || pkg.isNonVersioned() {
			continue
		}

		lookupName := pkg.Name
		if overrideName, ok := details.Overrides[pkg.Name]; ok {
			pkg.Name = fmt.Sprintf("%s (%s)", pkg.Name, overrideName)
			lookupName = overrideName
		}

		checks = append(checks, PackageCheck{
			Package:    pkg,
			LookupName: lookupName,
		})
	}

	return checks, nil
}

// GetUnstableVersions resolves every lookup name against nixpkgs unstable in a
// single nix eval. A missing or broken attribute comes back as a nil entry.
func (f FlakeSettings) GetUnstableVersions(names []string) (map[string]*string, error) {
	if len(names) == 0 {
		return map[string]*string{}, nil
	}

	return f.dataGenerator.getUnstableVersions(names)
}

// packageDetails tolerates a config with no [pkgs] section.
func (f FlakeSettings) packageDetails() PackageDetails {
	if f.PackageDetails == nil {
		return PackageDetails{}
	}

	return *f.PackageDetails
}

func NewFlakeSettings(configPath string,
	decoder Decoder,
	dataGenerator getsNixData,
	hostName GetsHostName,
) (*FlakeSettings, error) {

	var flakeSettings FlakeSettings

	// Not a big fan of passing by reference and doing changes,
	// but I needed a way to decouple reading a file from creating
	// a FlakeSettings
	err := decoder.DecodeIntoFlakeSettings(configPath, &flakeSettings)
	if err != nil {
		return nil, err
	}

	flakeSettings.FlakeDir = os.ExpandEnv(flakeSettings.FlakeDir)
	flakeSettings.FlakeConfigName = os.ExpandEnv(flakeSettings.FlakeConfigName)

	if flakeSettings.FlakeConfigName == "" {
		name, err := hostName.HostName()
		if err != nil {
			return nil, err
		}

		if name == "" {
			return nil, errors.New("could not determine host name, set flake_config_name in the config")
		}

		flakeSettings.FlakeConfigName = name
	}

	flakeSettings.dataGenerator = dataGenerator

	return &flakeSettings, nil
}
