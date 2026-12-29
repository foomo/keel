package env_test

import (
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/foomo/keel/env"
	"github.com/stretchr/testify/assert"
)

func ExampleGetInt() {
	_ = os.Setenv("EXAMPLE_PORT", "9000")

	defer os.Unsetenv("EXAMPLE_PORT")

	fmt.Println(env.GetInt("EXAMPLE_PORT", 8080))
	fmt.Println(env.GetInt("EXAMPLE_UNSET", 8080))
	// Output:
	// 9000
	// 8080
}

func TestExists(t *testing.T) {
	t.Setenv("TEST_ENV_STRING", "test")

	assert.True(t, env.Exists("TEST_ENV_STRING"))
	assert.False(t, env.Exists("TEST_ENV_NOOP"))
}

func TestMustExists(t *testing.T) {
	t.Setenv("TEST_ENV_STRING", "test")

	assert.NotPanics(t, func() {
		env.MustExists("TEST_ENV_STRING")
	})
	assert.Panics(t, func() {
		env.MustExists("TEST_ENV_NOOP")
	})
}

func TestGet(t *testing.T) {
	t.Setenv("TEST_ENV_STRING", "test")

	assert.Equal(t, "test", env.Get("TEST_ENV_STRING", "fallback"))
	assert.Equal(t, "fallback", env.Get("TEST_ENV_NOOP", "fallback"))
}

func TestMustGet(t *testing.T) {
	t.Setenv("TEST_ENV_STRING", "test")

	assert.Equal(t, "test", env.Get("TEST_ENV_STRING", "fallback"))
	assert.Panics(t, func() {
		env.MustGet("TEST_ENV_NOOP")
	})
}

func TestGetInt(t *testing.T) {
	t.Setenv("TEST_ENV_INT", "3")

	assert.Equal(t, 3, env.GetInt("TEST_ENV_INT", 4))
	assert.Equal(t, 4, env.GetInt("TEST_ENV_NOOP", 4))
}

func TestMustGetInt(t *testing.T) {
	t.Setenv("TEST_ENV_INT", "3")

	assert.Equal(t, 3, env.GetInt("TEST_ENV_INT", 4))
	assert.Panics(t, func() {
		env.MustGet("TEST_ENV_NOOP")
	})
}

func TestGet_fallback(t *testing.T) {
	for _, tt := range []struct {
		name     string
		get      func(key string) any
		value    string
		want     any
		invalid  string
		fallback any
	}{
		{"int", func(key string) any { return env.GetInt(key, 4) }, "-3", -3, "3.5", 4},
		{"int64", func(key string) any { return env.GetInt64(key, 4) }, "9223372036854775807", int64(math.MaxInt64), "9223372036854775808", int64(4)},
		{"float64", func(key string) any { return env.GetFloat64(key, 4.5) }, "1.25", 1.25, "1,25", 4.5},
		{"bool", func(key string) any { return env.GetBool(key, true) }, "false", false, "nope", true},
		{"string slice", func(key string) any { return env.GetStringSlice(key, []string{"x"}) }, "a, b", []string{"a", " b"}, "", []string{"x"}},
		{"int slice", func(key string) any { return env.GetIntSlice(key, []int{4}) }, "1,2", []int{1, 2}, "1,b", []int{4}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TEST_ENV_VALUE", tt.value)
			assert.Equal(t, tt.want, tt.get("TEST_ENV_VALUE"))

			t.Setenv("TEST_ENV_VALUE", tt.invalid)
			assert.Equal(t, tt.fallback, tt.get("TEST_ENV_VALUE"))

			assert.Equal(t, tt.fallback, tt.get("TEST_ENV_NOOP"))
		})
	}
}

// TestMustGet_unset asserts the required getters panic only if the key is not
// set: an unparsable value yields the zero value.
func TestMustGet_unset(t *testing.T) {
	for _, tt := range []struct {
		name    string
		get     func(key string) any
		value   string
		want    any
		invalid string
		zero    any
	}{
		{"string", func(key string) any { return env.MustGet(key) }, "a", "a", "", ""},
		{"int", func(key string) any { return env.MustGetInt(key) }, "3", 3, "a", 0},
		{"int64", func(key string) any { return env.MustGetInt64(key) }, "3", int64(3), "a", int64(0)},
		{"float64", func(key string) any { return env.MustGetFloat64(key) }, "1.25", 1.25, "a", float64(0)},
		{"bool", func(key string) any { return env.MustGetBool(key) }, "true", true, "a", false},
		{"string slice", func(key string) any { return env.MustGetStringSlice(key) }, "a,b", []string{"a", "b"}, "", []string(nil)},
		{"int slice", func(key string) any { return env.MustGetGetIntSlice(key) }, "1,2", []int{1, 2}, "a", []int(nil)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TEST_ENV_VALUE", tt.value)
			assert.Equal(t, tt.want, tt.get("TEST_ENV_VALUE"))

			t.Setenv("TEST_ENV_VALUE", tt.invalid)
			assert.Equal(t, tt.zero, tt.get("TEST_ENV_VALUE"))

			assert.Panics(t, func() { tt.get("TEST_ENV_NOOP") })
		})
	}
}

func TestRequiredKeys(t *testing.T) {
	t.Setenv("TEST_ENV_STRING", "test")

	env.MustExists("TEST_ENV_STRING")
	assert.Contains(t, env.RequiredKeys(), "TEST_ENV_STRING")
}

func TestDefaults(t *testing.T) {
	t.Setenv("TEST_ENV_STRING", "test")

	env.Get("TEST_ENV_STRING", "test")
	assert.Contains(t, env.Defaults(), "TEST_ENV_STRING")
}

func TestTypes(t *testing.T) {
	t.Setenv("TEST_ENV_INT", "3")
	t.Setenv("TEST_ENV_STRING", "test")

	env.Get("TEST_ENV_STRING", "test")
	env.GetInt("TEST_ENV_INT", 3)
	assert.NotEmpty(t, env.Types())
}

func TestTypeOf(t *testing.T) {
	t.Setenv("TEST_ENV_INT", "3")
	t.Setenv("TEST_ENV_STRING", "test")

	env.Get("TEST_ENV_STRING", "test")
	env.GetInt("TEST_ENV_INT", 3)
	assert.Equal(t, "string", env.TypeOf("TEST_ENV_STRING"))
	assert.Equal(t, "int", env.TypeOf("TEST_ENV_INT"))
}

func TestGetIntSlice(t *testing.T) {
	fallback := []int{9}

	assert.Equal(t, fallback, env.GetIntSlice("TEST_INT_SLICE_UNSET", fallback))

	t.Setenv("TEST_INT_SLICE", "1,2")
	assert.Equal(t, []int{1, 2}, env.GetIntSlice("TEST_INT_SLICE", fallback))
	assert.Equal(t, []int{1, 2}, env.MustGetGetIntSlice("TEST_INT_SLICE"))

	t.Setenv("TEST_INT_SLICE", "1,x")
	assert.Equal(t, fallback, env.GetIntSlice("TEST_INT_SLICE", fallback))
}
