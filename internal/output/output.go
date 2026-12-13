package output

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"

	"github.com/lastcontinue/gopowder/internal/console"
)

func SendNotifications(updated []string) error {
	updateString := fmt.Sprintf("• %s", strings.Join(updated, "\n •"))
	title := "Nix Package Update!"

	subTitle := "The Following Packages Have Updates"

	var cmd *exec.Cmd
	var cmdName string

	if _, err := exec.LookPath("macos-notifier"); err == nil {
		// macos-notifier is great, but limited...
		cmdName = "macos-notifier"
		comboTitle := fmt.Sprintf("%s\n%s", title, subTitle)
		// cmdName is one of the two fixed binaries chosen above, never user input.
		cmd = exec.Command(cmdName, "--title", comboTitle, "--content", updateString) //nolint:gosec

	} else {
		cmdName = "osascript"
		cmd = exec.Command(cmdName, "-e", notificationScript(updateString, title, subTitle)) //nolint:gosec // fixed binary; the script is escaped by notificationScript
	}

	var stderr bytes.Buffer

	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %w: %s", cmdName, err, stderr.String())
	}

	return nil
}

// notificationScript builds the Osascript used when macos-notifier is not
// installed. Every interpolated value is escaped so a package name containing
// quotes or backslashes cannot break out of the string literal.
func notificationScript(content string, title string, subtitle string) string {
	return fmt.Sprintf(
		"display notification %s with title %s subtitle %s",
		osascriptString(content),
		osascriptString(title),
		osascriptString(subtitle),
	)
}

// We need a bunch of escapes for osascript because it _could_ crash if one of these
// chars got in there
func osascriptString(s string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)

	return `"` + escaped + `"`
}

func GetTable(out io.Writer, rows []table.Row) table.Writer {
	t := table.NewWriter()
	t.SetOutputMirror(out)
	// Do a little head | rest style on rows
	if len(rows) != 0 {
		t.AppendHeader(rows[0])
		t.AppendRows(rows[1:])
	}
	t.SetStyle(table.StyleRounded)
	t.Style().Options.SeparateRows = true

	// Updates are the only colored column. Keeping the color here, instead of
	// in RunSummary.ToTable, means the data stays plain and nothing colors a
	// pipe or a log file.
	if console.Enabled(out) {
		t.SetColumnConfigs([]table.ColumnConfig{{
			Name:   "Update",
			Colors: text.Colors{text.FgGreen},
		}})
	}

	return t
}

func FormatMissingString(missing []string) string {
	if len(missing) == 0 {
		return ""
	}

	return fmt.Sprintf("%d %s Not in nixpkgs - %s", len(missing), packageSVA(missing), strings.Join(missing, ", "))
}

func FormatUpdatedString(updated []string) string {
	output := fmt.Sprintf("%d Updated %s", len(updated), packageSVA(updated))

	if len(updated) != 0 {
		output += fmt.Sprintf(" - %s", strings.Join(updated, ", "))
	}

	return output
}

// English is weird
// SVA = "Subject-verb Agreement"
// apparently this is how you describe "use singular" or "use plural"
// TIL
func packageSVA(packages []string) string {
	packageSVA := "Packages"
	if len(packages) == 1 {
		packageSVA = "Package"
	}

	return packageSVA
}
