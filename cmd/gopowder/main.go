package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/jessevdk/go-flags"
	"github.com/lastcontinue/gopowder/internal/nix"
	"github.com/lastcontinue/gopowder/internal/output"
)

type Args struct {
	Config    string `short:"c" long:"config" description:"path to config file"`
	Notify    bool   `short:"n" long:"notify" description:"enable notifications"`
	Benchmark bool   `short:"b" long:"benchmark" description:"enable benchmarking"`
}

type RunDependencies struct {
	Runner            NixRunner
	Output            func(*nix.RunSummary)
	SendNotifications func(bool, []string) error
}

type NixRunner interface {
	Run(string) (*nix.RunSummary, error)
}

type FlakeBasedNix struct{}

// realFileDecoder wires the real filesystem, TOML decoder, and host name
// lookup. Keeping it separate from Run lets the wiring be tested without
// starting nix.
func realFileDecoder() nix.RealFileDecoder {
	return nix.RealFileDecoder{
		UserHomeDir: os.UserHomeDir,
		Stat:        os.Stat,
		DecodeFile: func(path string, fs *nix.FlakeSettings) (toml.MetaData, error) {
			return toml.DecodeFile(path, fs)
		},
	}
}

func (r FlakeBasedNix) Run(config string) (*nix.RunSummary, error) {
	flakeSettings, err := nix.NewFlakeSettings(config, realFileDecoder(), nix.NixEval{}, nix.ScutilHostName{})
	if err != nil {
		return nil, err
	}

	return nix.Run(flakeSettings)
}

func main() {
	if err := run(os.Args[1:], RunDependencies{
		Runner: FlakeBasedNix{},
		Output: func(rs *nix.RunSummary) {
			println()
			t := output.GetTable(os.Stdout, rs.ToTable())
			t.Render()
			println(output.FormatUpdatedString(rs.UpdateNames))
			if missing := output.FormatMissingString(rs.MissingNames); missing != "" {
				println(missing)
			}
		},
		SendNotifications: func(condition bool, updated []string) error {
			if condition {
				return output.SendNotifications(updated)
			}
			return nil
		},
	}); err != nil {
		// To be able to keep flag parsing quiet during tests, we need to handle
		// them differently here.
		if flagsErr, ok := errors.AsType[*flags.Error](err); ok {
			fmt.Fprintln(os.Stderr, flagsErr.Error())
			// Yes, '--help' is an error in go-flags
			if flagsErr.Type == flags.ErrHelp {
				os.Exit(0)
			}
			os.Exit(1)
		}

		if errors.Is(err, context.Canceled) {
			os.Exit(130)
		}

		log.Fatal(err)
	}
}

func run(arguments []string, deps RunDependencies) error {
	args := &Args{}

	// This will calm output in testing, but requires different logic in main
	parser := flags.NewParser(args, flags.None|flags.HelpFlag)

	if _, err := parser.ParseArgs(arguments); err != nil {
		return err
	}

	// This is not suppose to be super precise, mostly just for
	// "how long does this usually take?" estimations
	if args.Benchmark {
		start := time.Now()
		defer func() { fmt.Printf("Elapsed %v\n", time.Since(start)) }()
	}

	rs, err := deps.Runner.Run(args.Config)
	if err != nil {
		return err
	}

	deps.Output(rs)

	notifyCondition := args.Notify && len(rs.UpdateNames) != 0

	if err := deps.SendNotifications(notifyCondition, rs.UpdateNames); err != nil {
		return err
	}

	return nil
}
