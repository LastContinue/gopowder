package console

import (
	"bytes"
	"testing"
)

func TestRequested(t *testing.T) {
	tests := []struct {
		name    string
		noColor string
		term    string
		want    bool
	}{
		{name: "color allowed", noColor: "", term: "xterm-256color", want: true},
		{name: "NO_COLOR set", noColor: "1", term: "xterm-256color", want: false},
		{name: "TERM=dumb", noColor: "", term: "dumb", want: false},
		{name: "both", noColor: "1", term: "dumb", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("NO_COLOR", tt.noColor)
			t.Setenv("TERM", tt.term)

			if got := Requested(); got != tt.want {
				t.Errorf("Requested() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestEnabledIgnoresNonTerminals(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	var buf bytes.Buffer
	if Enabled(&buf) {
		t.Error("Enabled() should be false for a non-terminal writer")
	}
}

func TestEnabledHonorsNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TERM", "xterm-256color")

	var buf bytes.Buffer
	if Enabled(&buf) {
		t.Error("Enabled() should be false when NO_COLOR is set")
	}
}
