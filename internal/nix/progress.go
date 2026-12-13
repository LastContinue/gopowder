package nix

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/pterm/pterm"
	"golang.org/x/term"

	"github.com/lastcontinue/gopowder/internal/console"
)

// spinnerFrames is the little thinking face: ◡◡ ⊙⊙ ◠◠
var spinnerFrames = []string{"◡◡", "⊙⊙", "◠◠"}

// spinnerDelay is how long each frame stays on screen.
const spinnerDelay = 125 * time.Millisecond

const clearLine = "\r\033[K"

func spinWhile[T any](message string, finalMessage string, dataFn func() (T, error)) (T, error) {
	var zilch T

	// The spinner only animates on a terminal. When it can't, write the plain
	// start and end lines so pipes and launchd logs still have a trace of the
	// work being done.
	if !isTerminal() {
		writeOut(strings.TrimRight(message, "\n") + "\n")
		defer writeOut(finalMessage)
		return dataFn()
	}

	s, err := startSpinner(message)
	if err != nil {
		return zilch, err
	}

	// pterm's RemoveWhenDone clears the spinner line on Stop, so the final
	// message takes its place. The explicit clear repeats that so this doesn't
	// depend on what Stop leaves behind.
	defer func() {
		_ = s.Stop()
		writeOut(clearLine + finalMessage)
	}()

	return dataFn()
}

// writeOut writes to stdout and drops the error: a CLI has nowhere useful to
// report that it could not write its own progress output.
func writeOut(s string) {
	_, _ = fmt.Fprint(os.Stdout, s)
}

// isTerminal reports whether stdout can be painted on.
func isTerminal() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}

func startSpinner(message string) (*pterm.SpinnerPrinter, error) {
	// pterm picks its color support from the environment at init, but the
	// NO_COLOR decision belongs to console.Enabled so the spinner and the table
	// cannot drift apart on when color is allowed.
	if console.Enabled(os.Stdout) {
		pterm.EnableColor()
	} else {
		pterm.DisableColor()
	}

	return pterm.DefaultSpinner.
		WithWriter(os.Stdout).
		WithStyle(pterm.NewStyle(pterm.FgGreen)).
		WithMessageStyle(pterm.NewStyle(pterm.FgDefault)).
		WithSequence(spinnerFrames...).
		WithDelay(spinnerDelay).
		WithShowTimer(false).
		WithRemoveWhenDone(true).
		// pterm prints "<frame> <text>", so the leading spacer the old suffix
		// carried would double up on it.
		Start(strings.TrimLeft(message, " "))
}
