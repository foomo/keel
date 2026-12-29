package keelmongo

import (
	"strings"

	"github.com/foomo/keel/markdown" //nolint:staticcheck // deprecated together with the readme
)

// Readme returns a Markdown section listing every database, collection and
// named index registered through [NewCollection]. It returns an empty string
// if none are registered. It is safe for concurrent use.
//
// Deprecated: Readme support will be removed in a future release.
func Readme() string {
	var rows [][]string

	md := &markdown.Markdown{}

	// Read-lock the registries while we iterate them; NewCollection may be
	// writing concurrently from other goroutines.
	registryMu.RLock()
	defer registryMu.RUnlock()

	for db, collections := range dbs {
		for _, collection := range collections {
			var i string
			if v, ok := indices[db][collection]; ok {
				i += strings.Join(v, "`, `")
			}

			rows = append(rows, []string{
				markdown.Code(db),
				markdown.Code(collection),
				markdown.Code(i),
			})
		}
	}

	if len(rows) > 0 {
		md.Println("### Mongo")
		md.Println("")
		md.Println("List of all used mongo collections including the configured indices options.")
		md.Println("")
		md.Table([]string{"Database", "Collection", "Indices"}, rows)
		md.Println("")
	}

	return md.String()
}
