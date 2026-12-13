package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gopkg.in/ini.v1"

	sharedconfig "lite-nas/shared/config"
	momentscontract "lite-nas/shared/contracts/moments"
	"lite-nas/shared/fileio"
	"lite-nas/shared/systemd"
)

// protectedUnit is an independent Watchdog allowlist entry; recovery and
// enablement expectations are explicit rather than trusted from NATS.
type protectedUnit struct {
	Name               string
	ExpectedState      string
	ExpectedEnablement string
	Recover            bool
	Critical           bool
}

// watchdogConfig bounds reconciliation and recovery attempts.
type watchdogConfig struct {
	Messaging    sharedconfig.MessagingConfig
	Auth         sharedconfig.AuthConfig
	Logging      sharedconfig.LoggingConfig
	PollInterval time.Duration
	Backoff      time.Duration
	MaxAttempts  int
	Units        map[string]protectedUnit
}

// loadWatchdogConfig validates runtime settings and the separate mutable policy before service actions begin.
func loadWatchdogConfig(reader, policyReader fileio.Reader) (watchdogConfig, error) {
	policy, err := sharedconfig.LoadINI(policyReader)
	if err != nil {
		return watchdogConfig{}, err
	}
	policySection, err := policy.GetSection("watchdog")
	if err != nil {
		return watchdogConfig{}, fmt.Errorf("Watchdog policy has no [watchdog] section")
	}
	units, err := loadWatchdogUnits(policy, policySection)
	if err != nil {
		return watchdogConfig{}, err
	}
	return sharedconfig.LoadConfigWithSharedSections(reader, func(file *ini.File, shared sharedconfig.SharedConfig) (watchdogConfig, error) {
		section := file.Section("watchdog")
		poll, err := time.ParseDuration(section.Key("poll_interval").MustString("10s"))
		if err != nil || poll < time.Second || poll > time.Hour {
			return watchdogConfig{}, fmt.Errorf("invalid watchdog poll interval")
		}
		backoff, err := time.ParseDuration(section.Key("backoff").MustString("1m"))
		if err != nil || backoff < time.Second || backoff > 24*time.Hour {
			return watchdogConfig{}, fmt.Errorf("invalid watchdog backoff")
		}
		maxAttempts, err := strconv.Atoi(section.Key("max_attempts").MustString("3"))
		if err != nil || maxAttempts < 1 || maxAttempts > 10 {
			return watchdogConfig{}, fmt.Errorf("max_attempts must be 1-10")
		}
		if shared.Auth.ServiceLogin == "" {
			return watchdogConfig{}, fmt.Errorf("watchdog auth service_login is required")
		}
		return watchdogConfig{
			Messaging: shared.Messaging, Auth: shared.Auth, Logging: shared.Logging,
			PollInterval: poll, Backoff: backoff, MaxAttempts: maxAttempts, Units: units,
		}, nil
	})
}

// loadWatchdogUnits validates the target list and each target's runtime, enablement, and alert policy.
func loadWatchdogUnits(file *ini.File, section *ini.Section) (map[string]protectedUnit, error) {
	units := make(map[string]protectedUnit)
	unitNames := strings.TrimSpace(section.Key("units").String())
	if unitNames == "" {
		return units, nil
	}
	for _, value := range strings.Split(unitNames, ",") {
		name := strings.TrimSpace(value)
		if momentscontract.IsWatchdogExcluded(name) {
			continue
		}
		if !systemd.ValidUnitName(name) || units[name].Name != "" {
			return nil, fmt.Errorf("invalid or duplicate protected unit %q", name)
		}
		unitSection, err := file.GetSection("unit." + name)
		if err != nil {
			return nil, fmt.Errorf("missing policy section for %s", name)
		}
		expectedState := strings.TrimSpace(unitSection.Key("expected_state").MustString("running"))
		if expectedState != "running" && expectedState != "stopped" {
			return nil, fmt.Errorf("invalid expected state for %s", name)
		}
		enablement := strings.TrimSpace(unitSection.Key("expected_enablement").String())
		if enablement != "" && !systemd.ValidEnablementState(enablement) {
			return nil, fmt.Errorf("invalid expected enablement for %s", name)
		}
		recoverEnabled, err := strconv.ParseBool(unitSection.Key("recover").String())
		if err != nil {
			return nil, fmt.Errorf("invalid recover policy for %s", name)
		}
		critical, err := strconv.ParseBool(unitSection.Key("critical").String())
		if err != nil {
			return nil, fmt.Errorf("invalid critical policy for %s", name)
		}
		units[name] = protectedUnit{
			Name: name, ExpectedState: expectedState, ExpectedEnablement: enablement,
			Recover: recoverEnabled, Critical: critical,
		}
		if len(units) > 32 {
			return nil, fmt.Errorf("too many protected units")
		}
	}
	return units, nil
}
