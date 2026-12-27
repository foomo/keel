package config_test

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// remote configs are watched for the lifetime of the process
		goleak.IgnoreAnyFunction("github.com/foomo/keel/config.WithRemoteConfig.func1"),
		goleak.IgnoreAnyFunction("github.com/spf13/viper/remote.remoteConfigProvider.WatchChannel.func1"),
		goleak.IgnoreAnyFunction("github.com/sagikazarmark/crypt/config.standardConfigManager.Watch.func1"),
		goleak.IgnoreAnyFunction("github.com/sagikazarmark/crypt/backend/consul.(*Client).Watch.func1"),
	)
}
