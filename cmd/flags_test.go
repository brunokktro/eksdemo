package cmd

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// pflag reads a word between backquotes in the description of a flag as the name of its value, and takes it
// out of the text: "--addon-config eksdemo get addon-versions   configuration values..." was in a help text.
func TestNoFlagDescriptionHasABackquote(t *testing.T) {
	var walk func(c *cobra.Command)
	seen := 0
	walk = func(c *cobra.Command) {
		c.Flags().VisitAll(func(f *pflag.Flag) {
			seen++
			if strings.Contains(f.Usage, "`") {
				t.Errorf("%s --%s: the description has a backquote: %q", c.CommandPath(), f.Name, f.Usage)
			}
		})
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(rootCmd)

	if seen < 1000 {
		t.Errorf("the walk saw %d flags: it did not reach the commands", seen)
	}
}
