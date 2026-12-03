package keel

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"text/tabwriter"

	"github.com/foomo/keel/env"
)

// Standard command names registered by the [CLI] role helpers.
const (
	CLICommandServer        = "server"
	CLICommandInitContainer = "init-container"
	CLICommandSidecar       = "sidecar"
)

type cliCommand struct {
	name  string
	usage string
	fn    func()
}

// CLI dispatches one binary to one of several named commands, e.g. to reuse
// one image as main container, initContainer, native sidecar and helm hook.
//
// Each command is a plain func that builds and runs its own [Server] or [Job],
// so only the selected command constructs a runtime. The command is selected
// from the first argument, else the KEEL_COMMAND environment variable, else the
// default command (see [CLIWithDefault] and [CLI.AddServer]).
type CLI struct {
	commands []cliCommand
	def      string
	out      io.Writer
}

// NewCLI creates a [CLI] configured by opts.
func NewCLI(opts ...CLIOption) *CLI {
	inst := &CLI{
		out: os.Stderr,
	}

	for _, opt := range opts {
		opt(inst)
	}

	return inst
}

// Add registers the command name described by usage. fn runs only when name is
// selected and is expected to build and run a [Server] or [Job] itself. Adding
// a name twice panics.
func (c *CLI) Add(name, usage string, fn func()) {
	if slices.ContainsFunc(c.commands, func(cmd cliCommand) bool { return cmd.name == name }) {
		panic(fmt.Sprintf("keel: duplicate cli command %q", name))
	}

	c.commands = append(c.commands, cliCommand{name: name, usage: usage, fn: fn})
}

// AddServer registers fn as the main container command "server". It becomes
// the default command unless [CLIWithDefault] was set, so the main container
// needs no args.
func (c *CLI) AddServer(fn func()) {
	c.Add(CLICommandServer, "main container", fn)

	if c.def == "" {
		c.def = CLICommandServer
	}
}

// AddInitContainer registers fn as the initContainer command "init-container".
// Use [CLI.Add] with a custom name for further init containers.
func (c *CLI) AddInitContainer(fn func()) {
	c.Add(CLICommandInitContainer, "init container", fn)
}

// AddSidecar registers fn as the native sidecar command "sidecar", i.e. an
// initContainer with restartPolicy Always. Use [CLI.Add] with a custom name for
// further sidecars.
func (c *CLI) AddSidecar(fn func()) {
	c.Add(CLICommandSidecar, "native sidecar container", fn)
}

// AddHelmHook registers fn as the command named after hook, e.g. "pre-upgrade".
func (c *CLI) AddHelmHook(hook HelmHook, fn func()) {
	c.Add(string(hook), "helm "+string(hook)+" hook", fn)
}

// Run calls [CLI.RunE] with the process arguments. Help prints the usage and
// exits 0; a missing or unknown command prints the usage and exits 2.
func (c *CLI) Run() {
	err := c.RunE(os.Args[1:])

	switch {
	case errors.Is(err, ErrCLIHelp):
		c.usage()
		os.Exit(0)
	case err != nil:
		_, _ = fmt.Fprintln(c.out, err)
		c.usage()
		os.Exit(2)
	}
}

// RunE selects a command from args[0], else the KEEL_COMMAND environment
// variable, else the default command, and calls it. It returns [ErrCLIHelp]
// for "help", "-h" and "--help", and [ErrCLIUsage] for a missing or unknown
// command.
func (c *CLI) RunE(args []string) error {
	// an empty KEEL_COMMAND (e.g. unset helm value) falls back to the default
	name := env.Get("KEEL_COMMAND", "")
	if len(args) > 0 {
		name = args[0]
	} else if name == "" {
		name = c.def
	}

	switch name {
	case "help", "-h", "--help":
		return ErrCLIHelp
	case "":
		return fmt.Errorf("%w: missing command", ErrCLIUsage)
	}

	for _, cmd := range c.commands {
		if cmd.name == name {
			cmd.fn()
			return nil
		}
	}

	return fmt.Errorf("%w: unknown command %q", ErrCLIUsage, name)
}

func (c *CLI) usage() {
	w := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "Usage: <command>  (or env KEEL_COMMAND)")
	_, _ = fmt.Fprintln(w, "\nCommands:")

	for _, cmd := range c.commands {
		def := ""
		if cmd.name == c.def {
			def = " (default)"
		}

		_, _ = fmt.Fprintf(w, "  %s\t%s%s\n", cmd.name, cmd.usage, def)
	}

	_ = w.Flush()
}
