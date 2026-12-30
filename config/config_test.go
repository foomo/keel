package config_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/foomo/keel/config"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ExampleConfig() {
	// environment variables override the fallback: upper case, "." becomes "_"
	if err := os.Setenv("EXAMPLE_SERVICE_ADDR", ":9090"); err != nil {
		panic(err)
	}

	defer func() { _ = os.Unsetenv("EXAMPLE_SERVICE_ADDR") }()

	addr := config.GetString(config.Config(), "example.service.addr", ":8080")
	name := config.GetString(config.Config(), "example.service.name", "demo")

	fmt.Println(addr(), name())
	// Output: :9090 demo
}

func ExampleGetStruct() {
	type database struct {
		Host string `yaml:"host"`
		Port int    `yaml:"port"`
	}

	c := viper.New()

	get, err := config.GetStruct(c, "database", database{Host: "localhost", Port: 5432})
	if err != nil {
		panic(err)
	}

	config.Set(c, "database.host", "db.example.com")

	var value database
	if err := get(&value); err != nil {
		panic(err)
	}

	fmt.Println(value.Host, value.Port)
	// Output: db.example.com 5432
}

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

	t.Run("durations and lists", func(t *testing.T) {
		type settings struct {
			Hosts   []string      `yaml:"hosts"`
			Timeout time.Duration `yaml:"timeout"`
		}

		fallback := settings{Hosts: []string{"fallback"}, Timeout: time.Second}

		for name, tt := range map[string]struct {
			env     map[string]string
			file    string
			want    settings
			wantErr string
		}{
			"fallback":     {want: fallback},
			"file":         {file: "db:\n  hosts: [a, b]\n  timeout: 5s\n", want: settings{Hosts: []string{"a", "b"}, Timeout: 5 * time.Second}},
			"environment":  {env: map[string]string{"DB_HOSTS": "a,b", "DB_TIMEOUT": "5s"}, want: settings{Hosts: []string{"a", "b"}, Timeout: 5 * time.Second}},
			"missing unit": {env: map[string]string{"DB_TIMEOUT": "5"}, wantErr: "missing unit"},
		} {
			t.Run(name, func(t *testing.T) {
				for k, v := range tt.env {
					t.Setenv(k, v)
				}

				c := newViper()
				require.NoError(t, c.ReadConfig(strings.NewReader(tt.file)))

				fn, err := config.GetStruct(c, "db", fallback)
				require.NoError(t, err)

				var got settings

				err = fn(&got)
				if tt.wantErr != "" {
					require.ErrorContains(t, err, tt.wantErr)
					return
				}

				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
			})
		}
	})
}
