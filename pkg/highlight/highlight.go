// Package highlight colors the YAML that --dry-run prints, when it is printed to a terminal.
//
// It is a few rules on lines, and not a YAML parser or a library of lexers: the text that comes out is the
// text that went in, with color codes around keys, a few scalars and comments. Taking the codes out gives
// the input back, byte for byte, which the tests check.
//
// The colors do not carry meaning by themselves. A key is still the word before the colon, and a comment
// still starts with #, so the output reads the same for someone who does not tell the colors apart.
package highlight

import (
	"os"
	"regexp"
	"strings"

	"golang.org/x/term"
)

// Docs: https://no-color.org

const (
	reset  = "\x1b[0m"
	key    = "\x1b[36m" // cyan
	scalar = "\x1b[33m" // yellow
	faint  = "\x1b[2m"
)

var enabled bool

// Init decides once, for the whole command, whether YAML is colored: only when the standard output is a
// terminal, and never with --no-color, with the NO_COLOR variable set to anything, or on a dumb terminal.
func Init(noColor bool) {
	enabled = decide(noColor, os.Getenv("NO_COLOR"), os.Getenv("TERM"), term.IsTerminal(int(os.Stdout.Fd())))
}

func decide(noColor bool, noColorEnv, termEnv string, terminal bool) bool {
	return terminal && !noColor && noColorEnv == "" && termEnv != "dumb"
}

// YAML returns the text as it is, or colored when the command prints to a terminal.
func YAML(text string) string {
	if !enabled {
		return text
	}
	return colorize(text)
}

var (
	// A number, a boolean or a null, as a whole value.
	plainScalar = regexp.MustCompile(`^(-?\d+(\.\d+)?|true|false|null|~)$`)
	// The start of a block of text: | or >, with its optional indicators.
	blockStart = regexp.MustCompile(`^[|>][-+0-9]*$`)
)

func colorize(text string) string {
	lines := strings.Split(text, "\n")

	// Inside a block of text (key: |), the lines are text and not YAML, until one is indented no deeper than
	// the line that opened it.
	block := -1

	for i, line := range lines {
		body := strings.TrimLeft(line, " ")
		indent := len(line) - len(body)

		if block >= 0 {
			if strings.TrimSpace(line) == "" || indent > block {
				continue
			}
			block = -1
		}

		switch {
		case strings.TrimSpace(body) == "":
			continue
		case strings.HasPrefix(body, "#"), body == "---", body == "...":
			lines[i] = line[:indent] + faint + body + reset
			continue
		}

		// The dashes of a list item come before its first key.
		dashes := 0
		for strings.HasPrefix(body[dashes:], "- ") {
			dashes += 2
		}
		item := body[dashes:]

		name, rest, found := splitKey(item)
		if !found {
			// A list item that is a block of text by itself.
			if dashes > 0 && blockStart.MatchString(strings.TrimSpace(item)) {
				block = indent
			}
			continue
		}

		value := strings.TrimSpace(rest)
		switch {
		case blockStart.MatchString(value):
			// The text is indented deeper than its key, which in a list item is after the dashes.
			block = indent + dashes
		case plainScalar.MatchString(value):
			// The spaces between the colon and the value stay where they were.
			lead := rest[:len(rest)-len(strings.TrimLeft(rest, " "))]
			trail := rest[len(lead)+len(value):]
			rest = lead + scalar + value + reset + trail
		}

		lines[i] = line[:indent] + body[:dashes] + key + name + reset + ":" + rest
	}

	return strings.Join(lines, "\n")
}

// splitKey splits "name: value" at the colon that ends the key. The colon has to be followed by a space or be
// the last character: the colons of an ARN, of a URL or of a time are not that. A line that opens a flow
// collection has no key here.
func splitKey(item string) (name, rest string, found bool) {
	if item == "" || strings.ContainsAny(item[:1], "{[&*!|>%@`") {
		return "", "", false
	}

	from := 0
	if quote := item[0]; quote == '"' || quote == '\'' {
		end := strings.IndexByte(item[1:], quote)
		if end < 0 {
			return "", "", false
		}
		// The key is the quoted text, and the colon comes right after it.
		from = end + 2
		if from >= len(item) || item[from] != ':' {
			return "", "", false
		}
	}

	for i := from; i < len(item); i++ {
		if item[i] != ':' {
			continue
		}
		if i == len(item)-1 || item[i+1] == ' ' {
			return item[:i], item[i+1:], true
		}
		if from > 0 {
			break
		}
	}

	return "", "", false
}
