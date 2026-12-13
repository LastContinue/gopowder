// Package console decides whether colored output is appropriate for a
// destination.
//
// It exists so the NO_COLOR convention has exactly one implementation: the
// table renderer and the spinner can't drift apart on when color is allowed.
package console

import (
	"io"
	"os"

	"golang.org/x/term"
)

// Requested reports whether the environment allows color at all. NO_COLOR is
// the de-facto standard opt-out, and TERM=dumb means the terminal cannot
// render escape codes.
func Requested() bool {
	return os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
}

// Enabled reports whether ANSI color should be written to out.
//
// The terminal check is what keeps escape codes out of pipes, redirected files,
// and launchd logs.
func Enabled(out io.Writer) bool {
	if !Requested() {
		return false
	}

	f, ok := out.(*os.File)
	if !ok {
		return false
	}

	return term.IsTerminal(int(f.Fd()))
}
