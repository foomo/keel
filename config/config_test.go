package config_test

import (
	"strings"
	"testing"

	"github.com/foomo/keel/config"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetStruct(t *testing.T) {
	type nested struct {
		Name  string `yaml:"name"`
		Count int    `yaml:"count"`
	}

	type settings struct {
		Host      string `yaml:"host"`
		Port      int    `yaml:"port"`
		CamelCase string `yaml:"camelCase"`
		Nested    nested `yaml:"nested"`
	}

	const file = "db:\n  host: file\n  nested:\n    name: file\n"

	fallback := settings{Host: "fallback", Port: 1, CamelCase: "fallback", Nested: nested{Name: "fallback", Count: 2}}
	fromFile := settings{Host: "file", Port: 1, CamelCase: "fallback", Nested: nested{Name: "file", Count: 2}}

	newViper := func() *viper.Viper {
		c := viper.New()
		c.SetConfigType("yaml")
		c.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
		c.AutomaticEnv()

		return c
	}

	get := func(t *testing.T, fn func(v any) error) settings {
		t.Helper()

		var v settings
		require.NoError(t, fn(&v))

		return v
	}

	t.Run("fallback", func(t *testing.T) {
		for _, key := range []string{"db", "nested.db", "myDb"} {
			fn, err := config.GetStruct(newViper(), key, fallback)
			require.NoError(t, err)
			assert.Equal(t, fallback, get(t, fn), key)
		}
	})

	t.Run("file loaded before", func(t *testing.T) {
		c := newViper()
		require.NoError(t, c.ReadConfig(strings.NewReader(file)))

		fn, err := config.GetStruct(c, "db", fallback)
		require.NoError(t, err)
		assert.Equal(t, fromFile, get(t, fn))
	})

	t.Run("file loaded after", func(t *testing.T) {
		c := newViper()

		fn, err := config.GetStruct(c, "db", fallback)
		require.NoError(t, err)
		require.NoError(t, c.ReadConfig(strings.NewReader(file)))
		assert.Equal(t, fromFile, get(t, fn))
	})

	t.Run("environment", func(t *testing.T) {
		t.Setenv("DB_PORT", "7")
		t.Setenv("DB_NESTED_NAME", "env")

		c := newViper()
		require.NoError(t, c.ReadConfig(strings.NewReader(file)))

		fn, err := config.GetStruct(c, "db", fallback)
		require.NoError(t, err)

		want := fromFile
		want.Port = 7
		want.Nested.Name = "env"
		assert.Equal(t, want, get(t, fn))
	})
}
