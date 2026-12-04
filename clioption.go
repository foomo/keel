package keel

// CLIOption configures a [CLI] in [NewCLI].
type CLIOption func(inst *CLI)

// CLIWithDefault sets the command run when neither an argument nor the
// KEEL_COMMAND environment variable selects one. Overrides the default set by
// [CLI.AddServer].
func CLIWithDefault(name string) CLIOption {
	return func(inst *CLI) {
		inst.def = name
	}
}
