package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	validation "github.com/go-playground/validator/v10"

	servicemodules "lite-nas/services/resources-monitor/modules"
	"lite-nas/services/resources-monitor/processor"
	servicerules "lite-nas/services/resources-monitor/rules"
	sharedcontracts "lite-nas/shared/contracts"
	diskmetricscontract "lite-nas/shared/contracts/diskmetrics"
	networkmetricscontract "lite-nas/shared/contracts/networkmetrics"
	sensorcontract "lite-nas/shared/contracts/sensormonitor"
	systemmetricscontract "lite-nas/shared/contracts/systemmetrics"
	zfsmetricscontract "lite-nas/shared/contracts/zfsmetrics"
	"lite-nas/shared/eventmanager"
	"lite-nas/shared/messaging"
	"lite-nas/shared/servicetoken"
	"lite-nas/shared/workers"
)

const (
	packagedConfigPath = "/etc/lite-nas/resources-monitor.conf"
	serviceName        = sharedcontracts.ServiceResourcesMonitor
)

var (
	newInfraModule = servicemodules.NewInfraModule
	loadRules      = servicerules.LoadRules
)

// run constructs runtime dependencies, subscribes to input subjects, and runs
// until shutdown.
func run(ctx context.Context) error {
	return runWithDependencies(ctx, packagedConfigPath, serviceName, newInfraModule, loadRules)
}

// runWithDependencies executes runtime flow with injectable constructors for
// testability.
func runWithDependencies(
	ctx context.Context,
	configPath string,
	appServiceName string,
	infraFactory func(string, string) (servicemodules.Infra, error),
	rulesLoader func([]string) ([]servicerules.Rule, error),
) error {
	infra, err := infraFactory(configPath, appServiceName)
	if err != nil {
		return err
	}
	defer infra.Close()

	loadedRules, err := rulesLoader(infra.Config.Rules.Files)
	if err != nil {
		return err
	}

	initialCounter := initialEventCounter(time.Now())
	stateManager := eventmanager.NewManager(initialCounter)
	// The NATS callback produces incoming snapshots; the processor owns effects.
	// Shutdown drains subscriptions before closing incoming, then waits for both
	// workers to finish before closing the messaging client.
	incoming := make(chan snapshotInput, 32)
	effects := make(chan alertIntent, 32)
	eventProcessor := processor.NewWithSender(loadedRules, stateManager, channelAlertSender{effects: effects}, infra.Logger)

	if err = registerSubscriptions(infra.Server, incoming, ctx, loadedRules); err != nil {
		return err
	}
	processorDone := make(chan struct{})
	reporterDone := make(chan struct{})
	workers.NewBaseWorker(func(workerCtx context.Context) {
		defer close(reporterDone)
		for effect := range effects {
			deliverAlertIntent(workerCtx, infra.Client, effect)
		}
	}).Start(ctx)
	workers.NewBaseWorker(func(workerCtx context.Context) {
		defer close(processorDone)
		defer close(effects)
		cooldownTicker := time.NewTicker(time.Second)
		defer cooldownTicker.Stop()
		for {
			select {
			case event, ok := <-incoming:
				if !ok {
					return
				}
				eventProcessor.ProcessSnapshot(workerCtx, event.subject, event.payload)
			case <-cooldownTicker.C:
				eventProcessor.ProcessCooldowns(workerCtx)
			}
		}
	}).Start(ctx)

	infra.AuthRefreshTimer.Start(ctx)
	workers.NewBaseWorker(func(workerCtx context.Context) { runAuthRefreshLoop(workerCtx, infra) }).Start(ctx)

	infra.Logger.Info("resources monitor service started", "config", packagedConfigPath, "rules", len(loadedRules))

	<-ctx.Done()
	if err := infra.Server.Drain(); err != nil {
		infra.Logger.Error("resources monitor subscription drain failed", "error", err)
	}
	close(incoming)
	<-processorDone
	<-reporterDone
	infra.Logger.Info("resources monitor service stopping")
	return ctx.Err()
}

func runAuthRefreshLoop(ctx context.Context, infra servicemodules.Infra) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-infra.AuthRefreshTicks:
			handleAuthRefreshTick(ctx, infra)
		}
	}
}

func handleAuthRefreshTick(ctx context.Context, infra servicemodules.Infra) {
	refreshErr := infra.AuthTokenManager.Refresh(ctx)
	if refreshErr == nil {
		infra.Logger.Debug("resources monitor auth token refreshed")
		return
	}

	if !errors.Is(refreshErr, servicetoken.ErrTokenUnavailable) {
		infra.Logger.Warn("resources monitor auth token refresh failed", "error", refreshErr)
	}

	if err := infra.AuthTokenManager.Login(ctx); err != nil {
		infra.Logger.Warn("resources monitor auth token login failed", "error", err)
		return
	}

	if _, _, err := infra.AuthTokenManager.Token(); errors.Is(err, servicetoken.ErrTokenUnavailable) {
		infra.Logger.Warn("security_audit event=service_token_denied")
		return
	}
	infra.Logger.Info("resources monitor auth token login succeeded")
}

// registerSubscriptions wires supported subjects referenced by the loaded rules.
func registerSubscriptions(server messaging.Server, input chan<- snapshotInput, serviceCtx context.Context, rules []servicerules.Rule) error {
	required := make(map[string]bool)
	for _, rule := range rules {
		required[rule.Event] = true
	}

	validate := validation.New(validation.WithRequiredStructEnabled())
	handler := func(ctx context.Context, envelope messaging.Envelope) error {
		if envelope.Subject == sensorcontract.SnapshotEventSubject {
			var event sensorcontract.SnapshotUpdatedEvent
			if err := json.Unmarshal(envelope.Payload, &event); err != nil {
				return err
			}
			if err := validate.Struct(event); err != nil {
				return err
			}
		}
		var payload map[string]any
		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return err
		}
		select {
		case input <- snapshotInput{subject: envelope.Subject, payload: payload}:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-serviceCtx.Done():
			return serviceCtx.Err()
		}
	}
	for _, subject := range [...]string{
		networkmetricscontract.SnapshotEventSubject,
		systemmetricscontract.SnapshotEventSubject,
		diskmetricscontract.SnapshotEventSubject,
		sensorcontract.SnapshotEventSubject,
		zfsmetricscontract.SnapshotEventSubject,
	} {
		if required[subject] {
			if err := server.Subscribe(subject, handler); err != nil {
				return err
			}
		}
	}
	return nil
}

// initialEventCounter derives a non-negative startup seed from current time.
func initialEventCounter(now time.Time) uint64 {
	seconds := now.Unix()
	if seconds <= 0 {
		return 0
	}

	return uint64(seconds) % 99_999_999
}
