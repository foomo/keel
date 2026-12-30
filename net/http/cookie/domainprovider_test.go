package cookie_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/foomo/keel/net/http/cookie"
)

func TestNewDomainProvider(t *testing.T) {
	t.Parallel()

	mappings := map[string]string{
		"foo.local": "foo.com",
		"bar.local": "bar.com",
	}

	tests := []struct {
		name     string
		domains  []string
		mappings map[string]string
		host     string
		expected string
		err      error
	}{
		{name: "no restriction", host: "example.com:8080", expected: "example.com"},
		{name: "exact", domains: []string{"bar.com", "foo.com"}, host: "foo.com:8080", expected: "foo.com"},
		{name: "exact rejects subdomain", domains: []string{"foo.com"}, host: "www.foo.com", err: cookie.ErrDomainNotAllowed},
		{name: "exact rejects look-alike", domains: []string{"foo.com"}, host: "evilfoo.com", err: cookie.ErrDomainNotAllowed},
		{name: "wildcard matches apex", domains: []string{"*.foo.com"}, host: "foo.com", expected: "foo.com"},
		{name: "wildcard matches subdomain", domains: []string{"*.foo.com"}, host: "a.b.foo.com", expected: "a.b.foo.com"},
		{name: "wildcard rejects look-alike", domains: []string{"*.foo.com"}, host: "evilfoo.com", err: cookie.ErrDomainNotAllowed},
		{name: "wildcard rejects foreign suffix", domains: []string{"*.foo.com"}, host: "foo.com.evil.com", err: cookie.ErrDomainNotAllowed},
		{name: "request case ignored", domains: []string{"*.foo.com"}, host: "X.Foo.com", expected: "x.foo.com"},
		{name: "allowed domain case ignored", domains: []string{"*.Foo.com"}, host: "x.foo.com", expected: "x.foo.com"},
		{
			name:     "mapping case ignored",
			domains:  []string{"foo.com"},
			mappings: map[string]string{"Foo.local": "Foo.com"},
			host:     "foo.LOCAL",
			expected: "foo.com",
		},
		{name: "mapped to allowed", domains: []string{"foo.com"}, mappings: mappings, host: "foo.local", expected: "foo.com"},
		{name: "mapped to rejected", domains: []string{"foo.com"}, mappings: mappings, host: "bar.local", err: cookie.ErrDomainNotAllowed},
		{name: "mapping without domains", mappings: mappings, host: "foo.local", expected: "foo.local"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			provider := cookie.NewDomainProvider(
				cookie.DomainProviderWithDomains(tt.domains...),
				cookie.DomainProviderWithMappings(tt.mappings),
			)

			domain, err := provider(newRequest(t, tt.host))
			require.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.expected, domain)
		})
	}
}
