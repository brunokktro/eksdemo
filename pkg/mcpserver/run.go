package mcpserver

import (
	"context"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// maxOutput is how much command output a tool returns. A dry run of a large chart prints hundreds of kilobytes,
// which would fill the context of the agent that asked.
const maxOutput = 64 * 1024

// Runner runs eksdemo with the arguments given.
type Runner interface {
	// Run waits for the command and returns what it printed.
	Run(ctx context.Context, args []string) (output string, err error)
	// Start runs the command in the background, writing what it prints to log. The function it returns waits
	// for the command to end.
	Start(args []string, log io.Writer) (wait func() error, err error)
}

// Self runs the eksdemo binary that is running the server.
type Self struct {
	// Path of the binary. Empty means the running executable.
	Path string
}

func (r Self) command(ctx context.Context, args []string) (*exec.Cmd, error) {
	path := r.Path
	if path == "" {
		self, err := os.Executable()
		if err != nil {
			return nil, err
		}
		path = self
	}

	// No shell: every argument reaches eksdemo as one word, whatever characters it has.
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = nil

	return cmd, nil
}

func (r Self) Run(ctx context.Context, args []string) (string, error) {
	cmd, err := r.command(ctx, args)
	if err != nil {
		return "", err
	}

	out, err := cmd.CombinedOutput()

	return string(out), err
}

func (r Self) Start(args []string, log io.Writer) (func() error, error) {
	// A background job is not tied to the request that started it: the request returns at once.
	cmd, err := r.command(context.Background(), args)
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = log, log

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	return cmd.Wait, nil
}

// tail returns the last limit bytes of text, cut at a line start, and whether it cut anything.
func tail(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}

	cut := text[len(text)-limit:]
	if i := strings.IndexByte(cut, '\n'); i >= 0 && i < len(cut)-1 {
		cut = cut[i+1:]
	}

	return cut, true
}

// flagsOf lists the flags of a command, its own and the inherited ones, without the hidden ones.
func flagsOf(cmd *cobra.Command) []Flag {
	flags := []Flag{}

	add := func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" {
			return
		}
		flags = append(flags, Flag{
			Name:        f.Name,
			Shorthand:   f.Shorthand,
			Type:        f.Value.Type(),
			Default:     f.DefValue,
			Description: f.Usage,
		})
	}
	cmd.LocalFlags().VisitAll(add)
	cmd.InheritedFlags().VisitAll(add)

	sort.Slice(flags, func(i, j int) bool { return flags[i].Name < flags[j].Name })

	return flags
}
