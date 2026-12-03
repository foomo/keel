package keel_test

import (
	"testing"

	"github.com/foomo/keel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestCLI(ran *string, opts ...keel.CLIOption) *keel.CLI {
	record := func(name string) func() { return func() { *ran = name } }

	c := keel.NewCLI(opts...)
	c.AddServer(record(keel.CLICommandServer))
	c.AddInitContainer(record(keel.CLICommandInitContainer))
	c.AddSidecar(record(keel.CLICommandSidecar))
	c.AddHelmHook(keel.HelmHookPreUpgrade, record("pre-upgrade"))
	c.Add("reindex", "custom", record("reindex"))

	return c
}

func TestCLI_RunE(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		env     string
		opts    []keel.CLIOption
		want    string
		wantErr error
	}{
		{name: "arg", args: []string{"sidecar"}, want: keel.CLICommandSidecar},
		{name: "init container", args: []string{"init-container"}, want: keel.CLICommandInitContainer},
		{name: "helm hook", args: []string{"pre-upgrade"}, want: "pre-upgrade"},
		{name: "custom", args: []string{"reindex", "ignored"}, want: "reindex"},
		{name: "arg wins over env", args: []string{"reindex"}, env: "sidecar", want: "reindex"},
		{name: "env", env: "pre-upgrade", want: "pre-upgrade"},
		{name: "server default", want: keel.CLICommandServer},
		{name: "option default", opts: []keel.CLIOption{keel.CLIWithDefault("reindex")}, want: "reindex"},
		{name: "help", args: []string{"--help"}, wantErr: keel.ErrCLIHelp},
		{name: "unknown", args: []string{"nope"}, wantErr: keel.ErrCLIUsage},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("KEEL_COMMAND", tt.env)

			var ran string

			err := newTestCLI(&ran, tt.opts...).RunE(tt.args)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, ran)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, ran)
		})
	}
}

func TestCLI_RunE_missingCommand(t *testing.T) {
	t.Setenv("KEEL_COMMAND", "")

	c := keel.NewCLI()
	c.Add("reindex", "custom", func() { t.Fatal("must not run") })

	require.ErrorIs(t, c.RunE(nil), keel.ErrCLIUsage)
}

func TestCLI_Add_duplicate(t *testing.T) {
	t.Parallel()

	c := keel.NewCLI()
	c.AddSidecar(func() {})

	assert.Panics(t, func() { c.Add(keel.CLICommandSidecar, "dup", func() {}) })
}
