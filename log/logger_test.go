package log_test

import (
	"os"
	"os/exec"
	"testing"

	"github.com/foomo/keel/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInit asserts the global logger is installed for any LOG_LEVEL and
// LOG_FORMAT. It runs the test binary again, as the variables are read before
// main.
func TestInit(t *testing.T) {
	const child = "TEST_LOG_INIT_CHILD"

	if os.Getenv(child) != "" {
		log.Logger().Error("started")
		return
	}

	tests := []struct {
		name    string
		env     []string
		want    []string
		wantNot string
	}{
		{name: "empty", env: []string{"LOG_LEVEL=", "LOG_FORMAT="}, want: []string{`"msg":"started"`}, wantNot: "invalid"},
		{name: "console", env: []string{"LOG_LEVEL=info", "LOG_FORMAT=console"}, want: []string{"started"}, wantNot: "invalid"},
		{
			name: "invalid",
			env:  []string{"LOG_LEVEL=loud", "LOG_FORMAT=text"},
			want: []string{
				`invalid LOG_LEVEL \"loud\", using \"info\"`,
				`invalid LOG_FORMAT \"text\", using \"json\"`,
				`"msg":"started"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestInit$")

			cmd.Env = append(append(os.Environ(), child+"=1"), tt.env...)

			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))

			for _, want := range tt.want {
				assert.Contains(t, string(out), want)
			}

			if tt.wantNot != "" {
				assert.NotContains(t, string(out), tt.wantNot)
			}
		})
	}
}

// TestNewLogger_invalid asserts invalid arguments passed by code still panic.
func TestNewLogger_invalid(t *testing.T) {
	assert.Panics(t, func() { log.NewLogger("loud", "json") })
	assert.Panics(t, func() { log.NewLogger("info", "text") })
}
