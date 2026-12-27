package config

import (
	"bytes"
	"io"
	"sync"

	"github.com/pkg/errors"
	"github.com/spf13/viper"
	_ "github.com/spf13/viper/remote" // required import
)

// remotes records every remote provider added through [WithRemoteConfig].
var remotes []remoteProvider

// remote serves the sources watched by [WithRemoteConfig] to viper.
var remote = &remoteFactory{remoteSource: viper.RemoteConfig}

// init lets viper read remote sources through remote.
func init() {
	viper.RemoteConfig = remote
}

type (
	// remoteProvider implements [viper.RemoteProvider].
	remoteProvider struct {
		provider      string
		endpoint      string
		path          string
		secretKeyring string
	}
	// remoteSource is the unexported type of [viper.RemoteConfig].
	remoteSource interface {
		Get(rp viper.RemoteProvider) (io.Reader, error)
		Watch(rp viper.RemoteProvider) (io.Reader, error)
		WatchChannel(rp viper.RemoteProvider) (<-chan *viper.RemoteResponse, chan bool)
	}
	// remoteFactory returns the last received value of a watched provider instead
	// of requesting it. Reading the remote config is the only way to update the
	// key/value store of viper, so this allows to do it while holding the lock
	// without blocking the getters on the network.
	remoteFactory struct {
		remoteSource

		received sync.Map // remoteProvider to []byte
	}
)

func (p remoteProvider) Provider() string      { return p.provider }
func (p remoteProvider) Endpoint() string      { return p.endpoint }
func (p remoteProvider) Path() string          { return p.path }
func (p remoteProvider) SecretKeyring() string { return p.secretKeyring }

// Get returns the last received value of rp and requests it if there is none.
func (f *remoteFactory) Get(rp viper.RemoteProvider) (io.Reader, error) {
	key := remoteProvider{rp.Provider(), rp.Endpoint(), rp.Path(), rp.SecretKeyring()}
	if value, ok := f.received.Load(key); ok {
		return bytes.NewReader(value.([]byte)), nil //nolint:forcetypeassert
	}

	return f.remoteSource.Get(rp)
}

// WithRemoteConfig adds a remote provider (e.g. "etcd3", "consul") at
// endpoint and path to c, reads it and starts watching it for changes. It
// returns an error if any of these steps fail.
//
// Changes are safe for concurrent use with the functions of this package, but
// not with calling methods on c directly.
func WithRemoteConfig(c *viper.Viper, provider, endpoint string, path string) error {
	rp := remoteProvider{provider: provider, endpoint: endpoint, path: path}

	if err := addRemote(c, rp); err != nil {
		return err
	}

	// request the value before taking the lock; on failure viper falls back to
	// the sources added before
	if r, err := remote.remoteSource.Get(rp); err == nil {
		if value, err := io.ReadAll(r); err == nil {
			remote.received.Store(rp, value)
		}
	}

	if err := readRemote(c); err != nil {
		return errors.Wrap(err, "failed to read remote config")
	}

	changes, _ := remote.WatchChannel(rp)
	if changes == nil {
		return errors.New("failed to watch remote config")
	}

	go func() {
		for change := range changes {
			if change.Error != nil {
				continue // the provider retries
			}

			remote.received.Store(rp, change.Value)
			// viper logs the error and keeps the current values
			_ = readRemote(c)
		}
	}()

	return nil
}

// addRemote adds rp to c.
func addRemote(c *viper.Viper, rp remoteProvider) error {
	mu.Lock()
	defer mu.Unlock()

	if err := c.AddRemoteProvider(rp.provider, rp.endpoint, rp.path); err != nil {
		return err
	}

	remotes = append(remotes, rp)

	return nil
}

// readRemote updates c with the last received values.
func readRemote(c *viper.Viper) error {
	mu.Lock()
	defer mu.Unlock()

	return c.ReadRemoteConfig()
}
