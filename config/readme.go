package config

import (
	"fmt"

	"github.com/foomo/keel/markdown" //nolint:staticcheck // deprecated together with the readme
)

// Readme returns a markdown table of all registered config keys and remote
// providers.
//
// Deprecated: Readme will be removed in a future release.
func Readme() string {
	var (
		configRows [][]string
		remoteRows [][]string
	)

	mu.RLock()
	defer mu.RUnlock()

	c := Config()
	md := &markdown.Markdown{}

	{
		keys := c.AllKeys()
		for _, key := range keys {
			var fallback any
			if v, ok := defaults[key]; ok {
				fallback = v
			}

			configRows = append(configRows, []string{
				markdown.Code(key),
				markdown.Code(types[key]),
				"",
				markdown.Code(fmt.Sprintf("%v", fallback)),
			})
		}

		for _, key := range requiredKeys {
			configRows = append(configRows, []string{
				markdown.Code(key),
				markdown.Code(types[key]),
				markdown.Code("true"),
				"",
			})
		}
	}

	{
		for _, remote := range remotes {
			remoteRows = append(remoteRows, []string{
				markdown.Code(remote.provider),
				markdown.Code(remote.path),
			})
		}
	}

	if len(configRows) > 0 || len(remoteRows) > 0 {
		md.Println("### Config")
		md.Println("")
	}

	if len(configRows) > 0 {
		md.Println("List of all registered config variables with their defaults.")
		md.Println("")
		md.Table([]string{"Key", "Type", "Required", "Default"}, configRows)
		md.Println("")
	}

	if len(remoteRows) > 0 {
		md.Println("#### Remotes")
		md.Println("")
		md.Println("List of remote config providers that are being watched.")
		md.Println("")
		md.Table([]string{"Provider", "Path"}, remoteRows)
		md.Println("")
	}

	return md.String()
}
