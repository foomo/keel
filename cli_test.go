package keel_test

import (
	"bytes"
	"fmt"
	"io"
	"testing"

	"github.com/foomo/keel"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ExampleNewCLI() {
	c := keel.NewCLI()

	c.AddServer(func(_ *cobra.Command, _ []string) error {
		fmt.Println("serving")
		return nil
	})
	c.Add("migrate", "Migrate the database", func(_ *cobra.Command, _ []string) error {
		fmt.Println("migrating")
		return nil
	})

	_ = c.Execute([]string{"migrate"})
	_ = c.Execute([]string{"server"})
	// Output:
	// migrating
	// serving
}

func newTestCLI(ran *string, opts ...keel.CLIOption) *keel.CLI {
	record := func(name string) keel.RunFunc {
		return func(cmd *cobra.Command, args []string) error {
			*ran = name
			return nil
		}
	}

	c := keel.NewCLI(opts...)
	c.Root().SetOut(io.Discard)
	c.Root().SetErr(io.Discard)

	var addr string

	c.AddServer(func(cmd *cobra.Command, args []string) error {
		*ran = keel.CLICommandServer + addr
		return nil
	}).Flags().StringVar(&addr, "addr", "", "listen address")
	c.AddInit(record(keel.CLICommandInit))
	c.AddSidecar(record(keel.CLICommandSidecar))
	c.Add("migrate", "helm hook", record("migrate"))
	c.Add("reindex", "custom", record("reindex"))

	return c
}

func TestCLI_Execute(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		env     string
		opts    []keel.CLIOption
		want    string
		wantErr bool
	}{
		{name: "arg", args: []string{"sidecar"}, want: keel.CLICommandSidecar},
		{name: "init container", args: []string{"init"}, want: keel.CLICommandInit},
		{name: "helm hook", args: []string{"migrate"}, want: "migrate"},
		{name: "custom with args", args: []string{"reindex", "extra"}, want: "reindex"},
		{name: "arg wins over env", args: []string{"reindex"}, env: "sidecar", want: "reindex"},
		{name: "env", env: "migrate", want: "migrate"},
		{name: "server default", want: keel.CLICommandServer},
		{name: "server flag", args: []string{"server", "--addr", ":1"}, want: keel.CLICommandServer + ":1"},
		{name: "default flag", args: []string{"--addr", ":1"}, want: keel.CLICommandServer + ":1"},
		{name: "option default", opts: []keel.CLIOption{keel.CLIWithDefault("reindex")}, want: "reindex"},
		{name: "help flag", args: []string{"--help"}},
		{name: "help command", args: []string{"help"}},
		{name: "completion", args: []string{"completion", "bash"}},
		{name: "unknown", args: []string{"nope"}, wantErr: true},
		{name: "unknown flag", args: []string{"sidecar", "--nope"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("KEEL_COMMAND", tt.env)

			var ran string

			err := newTestCLI(&ran, tt.opts...).Execute(tt.args)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.want, ran)
		})
	}
}

func TestCLI_Execute_missingCommand(t *testing.T) {
	t.Setenv("KEEL_COMMAND", "")

	c := keel.NewCLI()
	c.Root().SetOut(io.Discard)
	c.Root().SetErr(io.Discard)
	c.Add("reindex", "custom", func(cmd *cobra.Command, args []string) error {
		t.Fatal("must not run")
		return nil
	})

	require.Error(t, c.Execute(nil))
}

func TestCLI_Execute_version(t *testing.T) {
	t.Setenv("KEEL_COMMAND", "")

	var (
		ran string
		out bytes.Buffer
	)

	c := newTestCLI(&ran)
	c.Root().Version = "1.2.3"
	c.Root().SetOut(&out)

	require.NoError(t, c.Execute([]string{"--version"}))
	assert.Contains(t, out.String(), "1.2.3")
	assert.Empty(t, ran)
}

func TestCLI_AddCommand_duplicate(t *testing.T) {
	t.Parallel()

	c := keel.NewCLI()
	c.AddSidecar(func(cmd *cobra.Command, args []string) error { return nil })

	assert.Panics(t, func() { c.AddCommand(&cobra.Command{Use: keel.CLICommandSidecar}) })
}
