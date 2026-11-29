package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"

	sharedcontracts "lite-nas/shared/contracts"
	loggingcontract "lite-nas/shared/contracts/loggingmanager"
	securitycontract "lite-nas/shared/contracts/securityloggingmanager"
	servicecontract "lite-nas/shared/contracts/servicemonitor"
	"lite-nas/shared/eventmanager"
	"lite-nas/shared/fileio"
	sharedlogger "lite-nas/shared/logger"
	"lite-nas/shared/loggingmanager/enum"
	"lite-nas/shared/loggingmanagerauth"
	"lite-nas/shared/messaging"
	"lite-nas/shared/modules"
	"lite-nas/shared/systemd"
	"lite-nas/shared/workers"
)

const (
	packagedWatchdogConfig    = "/etc/lite-nas/service-watchdog.conf"
	packagedWatchdogPolicy    = "/etc/lite-nas/service-watchdog-policy/targets.conf"
	maxServiceEventBytes      = 8 * 1024
	normalizationStablePeriod = 30 * time.Second
)

// recoveryIntent is sent only after an authoritative probe and a configured
// unit allowlist check. It cannot be constructed from NATS payload alone.
type recoveryIntent struct {
	unit   string
	action string
}

// recoveryResult reports the command and verification outcome to the owner of
// Watchdog's per-unit backoff and incident state.
type recoveryResult struct {
	unit   string
	action string
	state  systemd.UnitState
	err    error
}

// systemdCommandRunner runs a fixed systemctl argument list as the service user.
type systemdCommandRunner interface {
	Run(context.Context, ...string) error
}

// execSystemdCommandRunner invokes systemctl directly so host Polkit can
// authorize the mapped Watchdog account through the public system bus.
type execSystemdCommandRunner struct{}

// Run executes one systemctl request without a shell or inherited environment.
func (execSystemdCommandRunner) Run(ctx context.Context, args ...string) error {
	command := exec.CommandContext(ctx, systemd.SystemctlBinary, args...)
	command.Env = []string{"PATH=/usr/bin:/bin", "LANG=C"}
	return command.Run()
}

// securityEffect is a typed logging-manager lifecycle operation.
type securityEffect struct {
	unit      protectedUnit
	eventID   string
	kind      string
	operation string
	message   string
	count     int
}

// run starts validated NATS, reconciliation, recovery and reporter workers.
func run(ctx context.Context) error {
	reader, err := fileio.NewFileReader(packagedWatchdogConfig)
	if err != nil {
		return err
	}
	policyReader, err := fileio.NewFileReader(packagedWatchdogPolicy)
	if err != nil {
		return err
	}
	cfg, err := loadWatchdogConfig(reader, policyReader)
	if err != nil {
		return err
	}
	infra, err := modules.NewCoreClientAuthInfra(sharedcontracts.ServiceWatchdog, cfg.Logging, cfg.Messaging, cfg.Auth, 5*time.Minute)
	if err != nil {
		return err
	}
	defer infra.Close()
	server, err := messaging.NewServer(cfg.Messaging, infra.Logger, messaging.NewJSONCodec())
	if err != nil {
		return err
	}
	defer server.Close()
	notifications := make(chan servicecontract.StateEvent, 32)
	validate := validator.New(validator.WithRequiredStructEnabled())
	if err := server.Subscribe(servicecontract.StateSubject, func(handlerCtx context.Context, envelope messaging.Envelope) error {
		event, err := decodeServiceEvent(envelope, validate)
		if err != nil {
			infra.Logger.Warn("security_audit event=invalid_service_notification")
			return err
		}
		if _, protected := cfg.Units[event.Unit]; !protected {
			return nil
		}
		select {
		case notifications <- event:
			return nil
		case <-handlerCtx.Done():
			return handlerCtx.Err()
		case <-ctx.Done():
			return ctx.Err()
		}
	}); err != nil {
		return err
	}
	timer, ticks, err := workers.NewPollingTimerWorker(cfg.PollInterval, 1)
	if err != nil {
		return err
	}
	normalizationTimer, normalizationTicks, err := workers.NewPollingTimerWorker(cfg.PollInterval, 1)
	if err != nil {
		return err
	}
	recoveryJobs := make(chan recoveryIntent, 16)
	recoveryResults := make(chan recoveryResult, 16)
	effects := make(chan securityEffect, 32)
	coordinatorDone := make(chan struct{})
	reporterDone := make(chan struct{})
	workers.NewBaseWorker(func(workerCtx context.Context) {
		recoverServices(workerCtx, cfg, recoveryJobs, recoveryResults, execSystemdCommandRunner{})
	}).Start(ctx)
	workers.NewBaseWorker(func(workerCtx context.Context) {
		eventIDs := eventmanager.NewManager(uint64(time.Now().UnixNano()))
		coordinateWatchdog(workerCtx, cfg, ticks, normalizationTicks, notifications, recoveryJobs,
			recoveryResults, effects, eventIDs, infra.Logger)
		close(coordinatorDone)
	}).Start(ctx)
	operatorClient := loggingmanagerauth.NewClient(infra.Client, infra.AuthTokenManager, loggingmanagerauth.InjectAlertAccessToken)
	workers.NewBaseWorker(func(workerCtx context.Context) {
		reportSecurityEffects(workerCtx, effects, operatorClient, infra.Logger)
		close(reporterDone)
	}).Start(ctx)
	timer.Start(ctx)
	normalizationTimer.Start(ctx)
	<-ctx.Done()
	if err := server.Drain(); err != nil {
		infra.Logger.Error("watchdog NATS drain failed", "error", err)
	}
	close(notifications)
	<-coordinatorDone
	<-reporterDone
	return ctx.Err()
}

// decodeServiceEvent rejects oversized, unknown, or invalid transport data.
func decodeServiceEvent(envelope messaging.Envelope, validate *validator.Validate) (servicecontract.StateEvent, error) {
	var event servicecontract.StateEvent
	if len(envelope.Payload) == 0 || len(envelope.Payload) > maxServiceEventBytes {
		return event, errors.New("service event payload size invalid")
	}
	decoder := json.NewDecoder(strings.NewReader(string(envelope.Payload)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&event); err != nil {
		return event, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return event, errors.New("service event contains trailing JSON")
	}
	if err := validate.Struct(event); err != nil {
		return event, err
	}
	if !systemd.ValidUnitName(event.Unit) {
		return event, errors.New("invalid service unit name")
	}
	return event, nil
}

// coordinateWatchdog owns all mutable recovery and incident state. NATS
// messages only request an early authoritative check; ticks reconcile all
// protected units even if notifications were missed.
func coordinateWatchdog(ctx context.Context, cfg watchdogConfig, ticks, normalizationTicks <-chan struct{},
	notifications <-chan servicecontract.StateEvent, recoveryJobs chan<- recoveryIntent,
	recoveryResults <-chan recoveryResult, effects chan<- securityEffect, eventIDs *eventmanager.Manager,
	log sharedlogger.Logger,
) {
	defer close(effects)
	progress := make(map[string]unitProgress, len(cfg.Units))
	for {
		select {
		case <-ctx.Done():
			close(recoveryJobs)
			for result := range recoveryResults {
				if result.err != nil {
					log.Warn("recovery ended during shutdown", "unit", result.unit, "error", result.err)
				}
			}
			return
		case <-ticks:
			for _, unit := range cfg.Units {
				checkProtectedUnit(ctx, cfg, unit, progress, recoveryJobs, effects, eventIDs, log)
			}
		case <-normalizationTicks:
			normalizeStableIncidents(ctx, cfg, progress, effects, log, time.Now())
		case event, ok := <-notifications:
			if !ok {
				notifications = nil
				continue
			}
			if unit, protected := cfg.Units[event.Unit]; protected {
				checkProtectedUnit(ctx, cfg, unit, progress, recoveryJobs, effects, eventIDs, log)
			}
		case result, ok := <-recoveryResults:
			if !ok {
				recoveryResults = nil
				continue
			}
			state := progress[result.unit]
			state.Recovering = false
			if result.err != nil {
				log.Error("watchdog corrective action failed", "unit", result.unit, "action", result.action, "attempt", state.Attempts, "error", result.err)
			}
			progress[result.unit] = state
		}
	}
}

// checkProtectedUnit verifies enablement and availability independently of
// the notification body before considering a narrowly authorized start.
func checkProtectedUnit(ctx context.Context, cfg watchdogConfig, unit protectedUnit, progress map[string]unitProgress,
	recoveryJobs chan<- recoveryIntent, effects chan<- securityEffect, eventIDs *eventmanager.Manager,
	log sharedlogger.Logger,
) {
	observed, err := systemd.ProbeUnit(ctx, unit.Name)
	if err != nil {
		log.Error("watchdog status inspection failed", "unit", unit.Name, "error", err)
		return
	}
	state := progress[unit.Name]
	if unit.ExpectedEnablement != "" {
		enablement, err := systemd.EnablementState(ctx, unit.Name)
		if err != nil {
			log.Error("watchdog enablement inspection failed", "unit", unit.Name, "error", err)
		} else if enablement != unit.ExpectedEnablement {
			if !state.EnablementIncident {
				state.EnablementIncident = true
				state.EnablementEventID = eventIDs.NextEventID("sywdg")
				state.EnablementOccurrences = 0
				effects <- securityEffect{
					unit: unit, eventID: state.EnablementEventID, kind: "enablement", operation: "create",
					message: fmt.Sprintf("Unexpected enablement of %s: observed %s, expected %s", unit.Name, enablement, unit.ExpectedEnablement),
				}
			} else {
				state.EnablementMatchingSince = time.Time{}
				state.EnablementOccurrences++
				effects <- securityEffect{
					unit: unit, eventID: state.EnablementEventID, kind: "enablement", operation: "occurrence",
					count: state.EnablementOccurrences,
				}
			}
		} else if state.EnablementIncident && state.EnablementMatchingSince.IsZero() {
			state.EnablementMatchingSince = time.Now()
		}
	}
	if !stateMatchesDesired(unit, observed) {
		if !state.StateIncident {
			state.StateIncident = true
			state.StateEventID = eventIDs.NextEventID("sywdg")
			state.StateOccurrences = 0
			effects <- securityEffect{
				unit: unit, eventID: state.StateEventID, kind: "runtime", operation: "create",
				message: fmt.Sprintf("Runtime state mismatch for %s: observed %s, expected %s", unit.Name, observed.ActiveState, unit.ExpectedState),
			}
		} else {
			state.StateMatchingSince = time.Time{}
			state.StateOccurrences++
			effects <- securityEffect{
				unit: unit, eventID: state.StateEventID, kind: "runtime", operation: "occurrence",
				count: state.StateOccurrences,
			}
		}
	} else if state.StateIncident && state.StateMatchingSince.IsZero() {
		state.StateMatchingSince = time.Now()
	} else if !state.StateIncident {
		state.NextAttempt = time.Time{}
		state.Attempts = 0
	}
	if shouldAttempt(time.Now(), cfg, unit, observed, state) {
		action := correctiveAction(unit, observed)
		state.Recovering = true
		state.Attempts++
		state.NextAttempt = time.Now().Add(nextBackoff(cfg.Backoff, state.Attempts))
		select {
		case recoveryJobs <- recoveryIntent{unit: unit.Name, action: action}:
		case <-ctx.Done():
			state.Recovering = false
			state.Attempts--
		}
	}
	progress[unit.Name] = state
}

// normalizeStableIncidents confirms expected state on an independent timer and
// closes only incidents that have remained correct for the full quiet period.
func normalizeStableIncidents(ctx context.Context, cfg watchdogConfig, progress map[string]unitProgress,
	effects chan<- securityEffect, log sharedlogger.Logger, now time.Time,
) {
	for name, unit := range cfg.Units {
		state := progress[name]
		if state.StateIncident {
			observed, err := systemd.ProbeUnit(ctx, name)
			if err != nil {
				state.StateMatchingSince = time.Time{}
				log.Error("watchdog normalization state inspection failed", "unit", name, "error", err)
			} else if !stateMatchesDesired(unit, observed) {
				state.StateMatchingSince = time.Time{}
			} else if state.StateMatchingSince.IsZero() {
				state.StateMatchingSince = now
			} else if now.Sub(state.StateMatchingSince) >= normalizationStablePeriod {
				effects <- securityEffect{
					unit: unit, eventID: state.StateEventID, kind: "runtime", operation: "normalize",
					message: "Expected runtime state restored: " + name,
				}
				state.StateIncident = false
				state.StateEventID = ""
				state.StateOccurrences = 0
				state.StateMatchingSince = time.Time{}
				state.Attempts = 0
				state.NextAttempt = time.Time{}
			}
		}
		if state.EnablementIncident {
			enablement, err := systemd.EnablementState(ctx, name)
			if err != nil {
				state.EnablementMatchingSince = time.Time{}
				log.Error("watchdog normalization enablement inspection failed", "unit", name, "error", err)
			} else if enablement != unit.ExpectedEnablement {
				state.EnablementMatchingSince = time.Time{}
			} else if state.EnablementMatchingSince.IsZero() {
				state.EnablementMatchingSince = now
			} else if now.Sub(state.EnablementMatchingSince) >= normalizationStablePeriod {
				effects <- securityEffect{
					unit: unit, eventID: state.EnablementEventID, kind: "enablement", operation: "normalize",
					message: "Expected service enablement restored: " + name,
				}
				state.EnablementIncident = false
				state.EnablementEventID = ""
				state.EnablementOccurrences = 0
				state.EnablementMatchingSince = time.Time{}
			}
		}
		progress[name] = state
	}
}

// recoverServices runs one fixed systemctl action at a time. The
// coordinator and worker both check the configured recovery allowlist.
func recoverServices(ctx context.Context, cfg watchdogConfig, jobs <-chan recoveryIntent,
	results chan<- recoveryResult, runner systemdCommandRunner,
) {
	defer close(results)
	for job := range jobs {
		unit, allowed := cfg.Units[job.unit]
		expectedAction := ""
		if unit.ExpectedState == "running" {
			expectedAction = "start"
		} else if unit.ExpectedState == "stopped" {
			expectedAction = "stop"
		}
		if !allowed || !unit.Recover || !systemd.ValidUnitName(job.unit) || job.action != expectedAction {
			results <- recoveryResult{unit: job.unit, action: job.action, err: errors.New("recovery target or action not allowlisted")}
			continue
		}
		commandCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		err := runner.Run(commandCtx, "--system", job.action, "--", job.unit)
		cancel()
		if err != nil {
			results <- recoveryResult{unit: job.unit, action: job.action, err: fmt.Errorf("systemctl %s: %w", job.action, err)}
			continue
		}
		observed, err := systemd.ProbeUnit(ctx, job.unit)
		if err == nil && correctiveAction(unit, observed) != "" {
			err = fmt.Errorf("unit remains %s/%s after %s", observed.ActiveState, observed.SubState, job.action)
		}
		results <- recoveryResult{unit: job.unit, action: job.action, state: observed, err: err}
	}
}

// reportSecurityEffects retries every security incident and lifecycle update
// while the service is running, then logs any effect still undelivered at stop.
func reportSecurityEffects(ctx context.Context, effects <-chan securityEffect, client messaging.Client, log sharedlogger.Logger) {
	for effect := range effects {
		for {
			attemptCtx := ctx
			var cancel context.CancelFunc
			if ctx.Err() != nil {
				attemptCtx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
			}
			err := publishSecurityEffect(attemptCtx, effect, client)
			if cancel != nil {
				cancel()
			}
			if err == nil {
				break
			}
			if ctx.Err() != nil {
				log.Error("watchdog effect undelivered at shutdown", "unit", effect.unit.Name, "error", err)
				break
			}
			log.Error("watchdog effect publication failed; retrying", "unit", effect.unit.Name, "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
		}
	}
}

// publishSecurityEffect uses the existing logging-manager create, occurrence
// and normalize contracts. Critical create alerts follow the email notifier's
// existing subscription path.
func publishSecurityEffect(ctx context.Context, effect securityEffect, client messaging.Client) error {
	if effect.eventID == "" {
		return errors.New("watchdog effect has no incident ID")
	}
	if len(effect.message) > 256 {
		effect.message = effect.message[:256]
	}
	switch effect.operation {
	case "create":
		severity := enum.SeverityWarning
		category := "Service enablement"
		mitigate := "Verify the service's boot enablement against its configured policy. Investigate and restore the expected state if the change was unauthorized."
		if effect.kind == "runtime" {
			category = "Service runtime state"
			mitigate = "Inspect the service and its logs, then restore its configured Running or Stopped state."
		}
		if effect.unit.Critical {
			severity = enum.SeverityCritical
		}
		return client.Publish(ctx, securitycontract.AlertSubject, loggingcontract.AlertPayload{
			EventID: effect.eventID, Category: category, Severity: severity,
			CreatedAt: time.Now().UTC().Format(time.RFC3339), Source: sharedcontracts.ServiceWatchdog,
			Message:  effect.message,
			Mitigate: mitigate,
		})
	case "occurrence":
		count := float64(effect.count)
		return client.Publish(ctx, securitycontract.AlertOccurrenceSubject, loggingcontract.AlertOccurrencePayload{
			EventID: effect.eventID, Timestamp: time.Now().UTC().Format(time.RFC3339),
			ValueType: enum.ValueTypeInt, ValueNum: &count,
		})
	case "normalize":
		response := loggingcontract.OKResponse{}
		err := client.Request(ctx, securitycontract.UpdateAlertStateRPCSubject,
			loggingcontract.UpdateAlertStateInput{EventID: effect.eventID, Status: enum.StatusNormal, Message: &effect.message}, &response)
		if err != nil {
			return err
		}
		if !response.OK {
			return errors.New("security logging manager rejected normalization")
		}
		return nil
	default:
		return errors.New("unknown watchdog effect")
	}
}
