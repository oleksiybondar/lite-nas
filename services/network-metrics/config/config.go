package config

import (
	"fmt"
	"path/filepath"
	"time"

	sharedconfig "lite-nas/shared/config"
	"lite-nas/shared/fileio"

	"gopkg.in/ini.v1"
)

// Config defines runtime configuration for the network metrics service.
type Config struct {
	Metrics   MetricsConfig
	Messaging sharedconfig.MessagingConfig
	Logging   sharedconfig.LoggingConfig
}

// MetricsConfig defines settings related to network metrics collection.
type MetricsConfig struct {
	PollInterval time.Duration
	HistorySize  int
	HostPrefix   string
}

// LoadConfig reads and parses service configuration from the provided reader.
func LoadConfig(reader fileio.Reader) (Config, error) {
	return sharedconfig.LoadConfigWithSharedSections(
		reader,
		func(cfgFile *ini.File, sharedCfg sharedconfig.SharedConfig) (Config, error) {
			metricsCfg, err := loadMetricsConfig(cfgFile)
			if err != nil {
				return Config{}, err
			}

			return Config{
				Metrics:   metricsCfg,
				Messaging: sharedCfg.Messaging,
				Logging:   sharedCfg.Logging,
			}, nil
		},
	)
}

// loadMetricsConfig loads the network-metrics-specific [metrics] section.
func loadMetricsConfig(cfgFile *ini.File) (MetricsConfig, error) {
	section := cfgFile.Section("metrics")

	pollInterval, err := time.ParseDuration(section.Key("poll_interval").MustString("1s"))
	if err != nil {
		return MetricsConfig{}, err
	}

	hostPrefix := section.Key("host_prefix").MustString("/mnt/host")
	if !filepath.IsAbs(hostPrefix) || filepath.Clean(hostPrefix) != hostPrefix {
		return MetricsConfig{}, fmt.Errorf("metrics host_prefix must be an absolute clean path")
	}

	return MetricsConfig{
		PollInterval: pollInterval,
		HistorySize:  section.Key("history_size").MustInt(120),
		HostPrefix:   hostPrefix,
	}, nil
}
