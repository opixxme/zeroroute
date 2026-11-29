// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package app

import (
	"go.uber.org/fx"

	"zrouterx/proxy/internal/config"
)

// ConfigModule loads config.Config, provides *viper.Viper, and provides CLI/environment parameters.
var ConfigModule = fx.Module("config",
	fx.Provide(
		config.ProvideViper,
		config.ProvideConfig,
		ProvideConfigValue,
		ProvideCLIParams,
		ProvideCLIParamsPtr,
	),
)

// ProvideConfigValue provides config.Config value from *config.Config.
func ProvideConfigValue(cfg *config.Config) config.Config {
	if cfg == nil {
		return config.Config{}
	}
	return *cfg
}

// ProvideCLIParams provides default CLI/environment parameters.
func ProvideCLIParams() CLIParams {
	return DefaultCLIParams()
}

// ProvideCLIParamsPtr provides a pointer to CLIParams.
func ProvideCLIParamsPtr(params CLIParams) *CLIParams {
	return &params
}
