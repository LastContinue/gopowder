package nix

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/jedib0t/go-pretty/v6/table"
)

// GetsPackages is the read side of a FlakeSettings: one call returns every
// package worth checking, another resolves their unstable versions in bulk.
type GetsPackages interface {
	Path() string
	ConfigName() string
	GetPackages() ([]PackageCheck, error)
	GetUnstableVersions([]string) (map[string]*string, error)
}

// getsNixData is the thin layer on top of the actual `nix eval` calls.
//
// It is unexported on purpose: NixEval is its only implementation, and the
// interface exists solely so this package's tests can substitute a fake for
// Nix. An exported interface with unexported methods would advertise a contract
// that nothing outside this package could ever satisfy.
type getsNixData interface {
	getPackages(flakeDir string, configName string) ([]Package, error)
	getUnstableVersions(names []string) (map[string]*string, error)
}

type Package struct {
	Name           string
	CurrentVersion *string
	Update         *string
	// NotInNixpkgs marks a package the flake installs but nixpkgs has nothing
	// under its lookup name, so it can never be checked (renamed, removed,
	// broken, or unfree). It is reported separately from updates so users can
	// ignore it or add an override instead of it silently looking up to date.
	NotInNixpkgs bool
}

// PackageCheck pairs a package with the nixpkgs attribute name its unstable
// version should be looked up under. They differ when the config sets an
// override, e.g. "nix" -> "nixVersions.latest".
type PackageCheck struct {
	Package    Package
	LookupName string
}

func (p Package) isNonVersioned() bool {
	return p.CurrentVersion == nil || strings.TrimSpace(*p.CurrentVersion) == ""
}

type RunSummary struct {
	Packages     []Package
	UpdateNames  []string
	MissingNames []string
}

func (r RunSummary) ToTable() []table.Row {
	rows := make([]table.Row, 0, len(r.Packages)+1)

	rows = append(rows, table.Row{"Name", "Current Version", "Update"})

	for _, pkg := range r.Packages {
		var update string
		switch {
		case pkg.Update != nil:
			update = *pkg.Update
		case pkg.NotInNixpkgs:
			// No version to compare against; the summary line lists these by
			// name so the dash has an explanation.
			update = "-"
		}
		var version string
		if pkg.CurrentVersion != nil {
			version = *pkg.CurrentVersion
		}

		row := table.Row{
			pkg.Name, version, update,
		}
		rows = append(rows, row)
	}

	return rows
}

func Run(flakeSettings GetsPackages) (*RunSummary, error) {

	// The spinner has to stay the bottom-most line, so the config detail is
	// printed once above it rather than being repainted with every frame.
	// Trying a multi-line version like platypus-powder-ping caused me a headache.
	// may revisit later.
	writeOut(fmt.Sprintf(
		"Current Config:\n    • location:'%s'\n    • config:  '%s'\n",
		flakeSettings.Path(),
		flakeSettings.ConfigName(),
	))

	queryFlakeMsg := "Querying Darwin Flake"
	queryFlakeFinalMsg := "Querying Darwin Flake ✅\n"

	checks, err := spinWhile(queryFlakeMsg, queryFlakeFinalMsg, flakeSettings.GetPackages)
	if err != nil {
		return nil, err
	}

	lookupMsg := fmt.Sprintf("Comparing %d packages against nixpkgs unstable", len(checks))
	lookupFinalMsg := fmt.Sprintf("Compared %d packages against nixpkgs unstable ✅\n", len(checks))

	versions, err := spinWhile(lookupMsg, lookupFinalMsg, func() (map[string]*string, error) {
		return flakeSettings.GetUnstableVersions(lookupNames(checks))
	})
	if err != nil {
		return nil, err
	}

	packages := make([]Package, 0, len(checks))
	for _, check := range checks {
		pkg := check.Package
		unstable := versions[check.LookupName]

		switch {
		// nixpkgs has no attribute under this name. It cannot have an update,
		// but it is worth surfacing: the user can ignore it or add an override
		// (e.g. pandoc-cli = "pandoc").
		case unstable == nil:
			pkg.NotInNixpkgs = true
		// A package with no current version can't be compared against
		// nixpkgs, so it never gets an update.
		case !pkg.isNonVersioned() && *unstable != *pkg.CurrentVersion:
			pkg.Update = unstable
		}

		packages = append(packages, pkg)
	}

	slices.SortFunc(packages, func(a, b Package) int {
		return cmp.Compare(a.Name, b.Name)
	})

	updateNames := make([]string, 0)
	missingNames := make([]string, 0)
	for _, p := range packages {
		switch {
		case p.NotInNixpkgs:
			missingNames = append(missingNames, p.Name)
		case p.Update != nil:
			updateNames = append(updateNames, p.Name)
		}
	}

	return &RunSummary{
		Packages:     packages,
		UpdateNames:  updateNames,
		MissingNames: missingNames,
	}, nil
}

// lookupNames deduplicates the nixpkgs attribute names so the bulk evaluation
// never asks for the same attribute twice.
func lookupNames(checks []PackageCheck) []string {
	seen := make(map[string]struct{}, len(checks))
	names := make([]string, 0, len(checks))

	for _, check := range checks {
		if _, ok := seen[check.LookupName]; ok {
			continue
		}
		seen[check.LookupName] = struct{}{}
		names = append(names, check.LookupName)
	}

	return names
}
