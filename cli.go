package keel

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/foomo/keel/env"
	"github.com/spf13/cobra"
)

// Standard command names registered by the [CLI] role helpers.
const (
	CLICommandServer  = "server"
	CLICommandInit    = "init"
	CLICommandSidecar = "sidecar"
)

// RunFunc is the cobra RunE signature used by [CLI] commands.
type RunFunc = func(cmd *cobra.Command, args []string) error

// CLI dispatches one binary to one of several named [cobra.Command] values, e.g. to
// reuse one image as main container, initContainer, native sidecar and helm
// hook Job. Name hook commands after what they do, e.g. "migrate", since one
// Job usually serves several hooks (helm.sh/hook: pre-install,pre-upgrade).
//
// Each command builds and runs its own [Server] or [Job], so only the selected
// command constructs a runtime. The command is selected from the arguments,
// else the KEEL_COMMAND environment variable, else the default command (see
// [CLIWithDefault] and [CLI.AddServer]). Create it with [NewCLI]; the zero value
// is not usable.
type CLI struct {
	root *cobra.Command
	def  string
}

// NewCLI creates a [CLI] configured by opts.
func NewCLI(opts ...CLIOption) *CLI {
	inst := &CLI{
		root: &cobra.Command{
			Use:          filepath.Base(os.Args[0]),
			SilenceUsage: true,
			RunE: func(cmd *cobra.Command, args []string) error {
				return fmt.Errorf("missing command, run '%s --help' for usage", cmd.CommandPath())
			},
		},
	}

	for _, opt := range opts {
		opt(inst)
	}

	return inst
}

// Root returns the root command, e.g. to add persistent flags or to set a Version,
// which adds a --version flag. The -v shorthand is passed to the default command.
func (c *CLI) Root() *cobra.Command {
	return c.root
}

// AddCommand registers cmds. Adding a name twice panics.
func (c *CLI) AddCommand(cmds ...*cobra.Command) {
	for _, cmd := range cmds {
		if slices.ContainsFunc(c.root.Commands(), func(v *cobra.Command) bool { return v.Name() == cmd.Name() }) {
			panic(fmt.Sprintf("keel: duplicate cli command %q", cmd.Name()))
		}

		c.root.AddCommand(cmd)
	}
}

// Add registers and returns the command name described by short. run is
// called only when name is selected and is expected to build and run a
// [Server] or [Job] itself. Use the returned command to add flags.
func (c *CLI) Add(name, short string, run RunFunc) *cobra.Command {
	cmd := &cobra.Command{
		Use:   name,
		Short: short,
		RunE:  run,
	}
	c.AddCommand(cmd)

	return cmd
}

// AddServer registers run as the main container command "server". It becomes
// the default command unless [CLIWithDefault] was set, so the main container
// needs no args.
func (c *CLI) AddServer(run RunFunc) *cobra.Command {
	if c.def == "" {
		c.def = CLICommandServer
	}

	return c.Add(CLICommandServer, "Run the main container", run)
}

// AddInit registers run as the initContainer command "init". Use [CLI.Add]
// with a custom name for further init containers.
func (c *CLI) AddInit(run RunFunc) *cobra.Command {
	return c.Add(CLICommandInit, "Run the init container", run)
}

// AddSidecar registers run as the native sidecar command "sidecar", i.e. an
// initContainer with restartPolicy Always. Use [CLI.Add] with a custom name
// for further sidecars.
func (c *CLI) AddSidecar(run RunFunc) *cobra.Command {
	return c.Add(CLICommandSidecar, "Run the native sidecar container", run)
}

// Run calls [CLI.Execute] with the process arguments and exits 1 on error.
func (c *CLI) Run() {
	if err := c.Execute(os.Args[1:]); err != nil {
		os.Exit(1)
	}
}

// Execute selects and runs a command. Without args the KEEL_COMMAND
// environment variable selects the command. If args select no command, e.g.
// none or only flags, the default command is prepended unless help or the
// version is requested.
func (c *CLI) Execute(args []string) error {
	// an empty KEEL_COMMAND (e.g. unset helm value) falls back to the default
	if name := env.Get("KEEL_COMMAND", ""); len(args) == 0 && name != "" {
		args = []string{name}
	}

	if c.def != "" && !slices.ContainsFunc(args, func(v string) bool { return v == "-h" || v == "--help" || v == "--version" && c.root.Version != "" }) {
		// unknown commands, and cobra's lazily added "help" and "completion", return an error
		if cmd, _, err := c.root.Find(args); err == nil && cmd == c.root {
			args = append([]string{c.def}, args...)
		}
	}

	c.root.SetArgs(args)

	return c.root.Execute()
}
