package env

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
)

// Registries of accessed keys, recorded on first access and safe for
// concurrent use: the type name and default per key, and the set of required
// keys.
var (
	types        = sync.Map{}
	defaults     = sync.Map{}
	requiredKeys = sync.Map{}
)

// Exists reports whether the environment variable key is set, even if empty.
func Exists(key string) bool {
	_, ok := os.LookupEnv(key)
	return ok
}

// MustExists panics if the environment variable key is not set and
// otherwise records key as required.
func MustExists(key string) {
	if !Exists(key) {
		panic(fmt.Sprintf("required environment variable `%s` does not exist", key))
	}

	if _, ok := requiredKeys.Load(key); !ok {
		requiredKeys.Store(key, true)
	}
}

// Get returns the value of the environment variable key, or fallback if it
// is not set. The first fallback seen for key is recorded as its default.
func Get(key, fallback string) string {
	if _, ok := defaults.Load(key); !ok {
		defaults.Store(key, fallback)
	}

	if _, ok := types.Load(key); !ok {
		types.Store(key, "string")
	}

	if v, ok := os.LookupEnv(key); ok {
		return v
	}

	return fallback
}

// MustGet returns the value of the environment variable key and panics if
// it is not set.
func MustGet(key string) string {
	MustExists(key)
	return Get(key, "")
}

// GetInt returns the environment variable key parsed as int, or fallback if
// it is not set or cannot be parsed.
func GetInt(key string, fallback int) int {
	if _, ok := types.Load(key); !ok {
		types.Store(key, "int")
	}

	if value, err := strconv.Atoi(Get(key, "")); err == nil {
		return value
	}

	return fallback
}

// MustGetInt returns the environment variable key parsed as int and panics
// if it is not set. An unparsable value yields 0.
func MustGetInt(key string) int {
	MustExists(key)
	return GetInt(key, 0)
}

// GetInt64 returns the environment variable key parsed as base-10 int64, or
// fallback if it is not set or cannot be parsed.
func GetInt64(key string, fallback int64) int64 {
	if _, ok := types.Load(key); !ok {
		types.Store(key, "int64")
	}

	if value, err := strconv.ParseInt(Get(key, ""), 10, 64); err == nil {
		return value
	}

	return fallback
}

// MustGetInt64 returns the environment variable key parsed as int64 and
// panics if it is not set. An unparsable value yields 0.
func MustGetInt64(key string) int64 {
	MustExists(key)
	return GetInt64(key, 0)
}

// GetFloat64 returns the environment variable key parsed as float64, or
// fallback if it is not set or cannot be parsed.
func GetFloat64(key string, fallback float64) float64 {
	if _, ok := types.Load(key); !ok {
		types.Store(key, "float64")
	}

	if value, err := strconv.ParseFloat(Get(key, ""), 64); err == nil {
		return value
	}

	return fallback
}

// MustGetFloat64 returns the environment variable key parsed as float64 and
// panics if it is not set. An unparsable value yields 0.
func MustGetFloat64(key string) float64 {
	MustExists(key)
	return GetFloat64(key, 0)
}

// GetBool returns the environment variable key parsed with
// [strconv.ParseBool], or fallback if it is not set or cannot be parsed.
func GetBool(key string, fallback bool) bool {
	if _, ok := types.Load(key); !ok {
		types.Store(key, "bool")
	}

	if val, err := strconv.ParseBool(Get(key, "")); err == nil {
		return val
	}

	return fallback
}

// MustGetBool returns the environment variable key parsed as bool and panics
// if it is not set. An unparsable value yields false.
func MustGetBool(key string) bool {
	MustExists(key)
	return GetBool(key, false)
}

// GetStringSlice returns the environment variable key split on ",", or
// fallback if it is unset or empty. Elements are not trimmed.
func GetStringSlice(key string, fallback []string) []string {
	if _, ok := types.Load(key); !ok {
		types.Store(key, "[]string")
	}

	if v := Get(key, ""); v != "" {
		return strings.Split(v, ",")
	}

	return fallback
}

// MustGetStringSlice returns the environment variable key split on "," and
// panics if it is not set.
func MustGetStringSlice(key string) []string {
	MustExists(key)
	return GetStringSlice(key, nil)
}

// GetIntSlice returns the environment variable key split on "," and parsed
// as ints, or fallback if it is unset, empty or any element cannot be parsed.
func GetIntSlice(key string, fallback []int) []int {
	if _, ok := types.Load(key); !ok {
		types.Store(key, "[]int")
	}

	if v := Get(key, ""); v != "" {
		elements := strings.Split(v, ",")

		ret := make([]int, len(elements))
		for i, stringVal := range elements {
			intVal, err := strconv.Atoi(stringVal)
			if err != nil {
				return fallback
			}

			ret[i] = intVal
		}

		return ret
	}

	return fallback
}

// MustGetGetIntSlice returns the environment variable key as []int (see
// [GetIntSlice]) and panics if it is not set.
func MustGetGetIntSlice(key string) []int {
	MustExists(key)
	return GetIntSlice(key, nil)
}

// RequiredKeys returns all keys recorded as required, in unspecified order.
func RequiredKeys() []string {
	var ret []string

	requiredKeys.Range(func(key, value any) bool {
		if v, ok := key.(string); ok {
			ret = append(ret, v)
		}

		return true
	})

	return ret
}

// Defaults returns the recorded default values by key. Only the fallback of [Get]
// is recorded; keys read with the other getters have the default "".
func Defaults() map[string]any {
	ret := map[string]any{}

	defaults.Range(func(key, value any) bool {
		if k, ok := key.(string); ok {
			ret[k] = value
		}

		return true
	})

	return ret
}

// Types returns the recorded type names by key.
func Types() map[string]string {
	ret := map[string]string{}

	types.Range(func(key, value any) bool {
		if v, ok := value.(string); ok {
			if k, ok := key.(string); ok {
				ret[k] = v
			}
		}

		return true
	})

	return ret
}

// TypeOf returns the recorded type name of key, or "" if key is unknown.
func TypeOf(key string) string {
	if v, ok := types.Load(key); ok {
		if s, ok := v.(string); ok {
			return s
		}

		return ""
	}

	return ""
}
