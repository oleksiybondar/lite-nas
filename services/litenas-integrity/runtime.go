package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/go-playground/validator/v10"

	servicemodules "lite-nas/services/litenas-integrity/modules"
	backgroundtasks "lite-nas/shared/backgroundtasks"
	sharedcontracts "lite-nas/shared/contracts"
	authcontract "lite-nas/shared/contracts/auth"
	backgroundtaskscontract "lite-nas/shared/contracts/backgroundtasks"
	litenasintegritycontract "lite-nas/shared/contracts/litenasintegrity"
	loggingmanagercontract "lite-nas/shared/contracts/loggingmanager"
	rbaccontract "lite-nas/shared/contracts/rbac"
	securityloggingmanagercontract "lite-nas/shared/contracts/securityloggingmanager"
	sharedlogger "lite-nas/shared/logger"
	sharedloggingenum "lite-nas/shared/loggingmanager/enum"
	"lite-nas/shared/loggingmanagerauth"
	"lite-nas/shared/messaging"
	"lite-nas/shared/roleauth"
	sharedworkers "lite-nas/shared/workers"
)

const (
	packagedConfigPath    = "/etc/lite-nas/litenas-integrity.conf"
	serviceName           = sharedcontracts.ServiceLiteNASIntegrity
	eventCategory         = "integrity"
	eventIDPrefix         = "integrity"
	aideAlertMessage      = "AIDE integrity check reported changes"
	aideFailureFallback   = "AIDE integrity check failed without diagnostic output"
	aideExecutionFallback = "AIDE integrity check could not complete"
	aideNormalMessage     = "AIDE integrity state returned to normal"
	aideBaselineMessage   = "AIDE baseline regenerated"
	aideCheckTaskKind     = "integrity-check"
	aideBaselineTaskKind  = "integrity-baseline"
	maxEventCounter       = uint64(99_999_999)
	maxAlertMessageLen    = 256
	maxTriggerValueLen    = 512
	aideRootPrefixOption  = "--before=root_prefix="
	sudoBinary            = "/usr/bin/sudo"
	aideBinary            = "/usr/bin/aide"
	aideConfigPath        = "/etc/aide/aide.conf"
	moveBinary            = "/bin/mv"
	aideDatabaseNewPath   = "/var/lib/aide/aide.db.new"
	aideDatabasePath      = "/var/lib/aide/aide.db"
	aideDatabaseNewGZ     = "/var/lib/aide/aide.db.new.gz"
	aideDatabaseGZ        = "/var/lib/aide/aide.db.gz"
	defaultTimerBufSize   = 1
	maxTaskResultQueue    = 16
)

var (
	errUnauthorized = errors.New("unauthorized baseline regeneration request")

	newInfraModule      = servicemodules.NewInfraModule
	newPollingTimerFunc = sharedworkers.NewPollingTimerWorker
)

// commandRunner executes external host commands needed by the integrity
// service.
type commandRunner interface {
	CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error)
}

// execCommandRunner invokes host commands through the local operating system.
type execCommandRunner struct{}

// CombinedOutput runs one command and returns combined stdout/stderr output.
func (execCommandRunner) CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.CombinedOutput()
}

// activeIncident stores the single in-memory integrity incident tracked by the
// runtime.
type activeIncident struct {
	EventID string
}

// checkStatus identifies one interpreted AIDE check outcome.
type checkStatus int

const (
	checkStatusNormal checkStatus = iota
	checkStatusFailure
	checkStatusExecutionError
	checkStatusCancelled
)

// String returns the stable log label for one AIDE check outcome.
func (status checkStatus) String() string {
	switch status {
	case checkStatusNormal:
		return "normal"
	case checkStatusFailure:
		return "failure"
	case checkStatusExecutionError:
		return "execution_error"
	case checkStatusCancelled:
		return "cancelled"
	default:
		return "unknown"
	}
}

// checkResult stores one interpreted AIDE check execution.
type checkResult struct {
	Status checkStatus
	Output string
}

// integrityService owns the scheduled AIDE runtime loop, active alert cache,
// and privileged baseline-regeneration behavior.
type integrityService struct {
	client     messaging.Client
	logger     sharedlogger.Logger
	validator  *validator.Validate
	runner     commandRunner
	hostPrefix string
	clock      func() time.Time
	tasks      *backgroundtasks.Manager

	mu      sync.Mutex
	active  []activeIncident
	counter uint64
}

// run constructs runtime dependencies, registers the privileged RPC, and
// serves scheduled AIDE checks until shutdown.
func run(ctx context.Context) error {
	return runWithDependencies(ctx, packagedConfigPath, serviceName, newInfraModule, newPollingTimerFunc)
}

// runWithDependencies executes runtime flow with injectable constructors for
// testability.
func runWithDependencies(
	ctx context.Context,
	configPath string,
	appServiceName string,
	infraFactory func(string, string) (servicemodules.Infra, error),
	timerFactory func(time.Duration, int) (sharedworkers.TimerWorker, <-chan struct{}, error),
) error {
	infra, err := infraFactory(configPath, appServiceName)
	if err != nil {
		return err
	}
	defer infra.Close()

	alertClient := loggingmanagerauth.NewClient(
		infra.Client,
		infra.AuthTokenManager,
		loggingmanagerauth.InjectAlertAccessToken,
	)
	service := newIntegrityService(alertClient, infra.Logger, infra.Config.AIDE.HostPrefix)
	// The task-result dispatcher produces outcomes; reportIntegrityChecks consumes them.
	// Runtime closes this bounded queue after the dispatcher has drained manager results.
	taskResults := make(chan checkResult, maxTaskResultQueue)
	service.tasks = backgroundtasks.NewManager(ctx)
	defer service.tasks.Close()
	sharedworkers.NewBaseWorker(service.tasks.Run).Start(ctx)
	<-service.tasks.Ready()
	taskResultsDone := make(chan struct{})
	sharedworkers.NewBaseWorker(func(context.Context) {
		defer close(taskResultsDone)
		forwardIntegrityTaskResults(service.tasks.Results(), taskResults, service)
	}).Start(ctx)
	if err := registerRPCHandlers(infra.Server, service); err != nil {
		return err
	}

	checkTimer, checkTicks, err := timerFactory(infra.Config.AIDE.Schedule, defaultTimerBufSize)
	if err != nil {
		return err
	}

	infra.AuthRefreshTimer.Start(ctx)
	sharedworkers.NewBaseWorker(func(workerCtx context.Context) { runAuthRefreshLoop(workerCtx, infra) }).Start(ctx)
	// pollIntegrityChecks produces checks and owns closure; reportIntegrityChecks
	// consumes the bounded channel before runtime closes its messaging client.
	reporterDone := make(chan struct{})
	sharedworkers.NewBaseWorker(func(workerCtx context.Context) {
		pollIntegrityChecks(workerCtx, checkTicks, service, infra.Logger)
	}).Start(ctx)
	sharedworkers.NewBaseWorker(func(workerCtx context.Context) {
		defer close(reporterDone)
		reportIntegrityChecks(workerCtx, taskResults, service)
	}).Start(ctx)
	checkTimer.Start(ctx)

	infra.Logger.Info(
		"litenas integrity service started",
		"config", configPath,
		"aide_schedule", infra.Config.AIDE.Schedule,
	)

	<-ctx.Done()
	service.tasks.Close()
	service.tasks.Wait()
	<-taskResultsDone
	close(taskResults) // Runtime owns closure after the result dispatcher exits.
	<-reporterDone
	infra.Logger.Info("litenas integrity service stopping")
	return ctx.Err()
}

// pollIntegrityChecks submits scheduled checks exclusively with manual checks
// and baseline generation so AIDE operations never build up a queue.
func pollIntegrityChecks(ctx context.Context, ticks <-chan struct{}, service *integrityService, log sharedlogger.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ticks:
			if !ok {
				return
			}
			service.queueScheduledCheck(log)
		}
	}
}

// reportIntegrityChecks drains every manager result through one alert consumer.
func reportIntegrityChecks(ctx context.Context, taskResults <-chan checkResult, service *integrityService) {
	for result := range taskResults {
		service.applyReportedCheckResult(ctx, result)
	}
}

// applyReportedCheckResult applies a channel-delivered check result and gives shutdown effects a bounded completion window.
func (service *integrityService) applyReportedCheckResult(ctx context.Context, result checkResult) {
	if ctx.Err() == nil {
		service.applyCheckResult(ctx, result)
		return
	}
	resultCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	service.applyCheckResult(resultCtx, result)
}

// newIntegrityService constructs the core runtime state for scheduled checks
// and privileged RPC handling.
func newIntegrityService(client messaging.Client, log sharedlogger.Logger, hostPrefix string) *integrityService {
	return &integrityService{
		client:     client,
		logger:     log,
		validator:  validator.New(validator.WithRequiredStructEnabled()),
		runner:     execCommandRunner{},
		hostPrefix: hostPrefix,
		clock:      time.Now,
		counter:    initialEventCounter(time.Now()),
	}
}

// registerRPCHandlers wires baseline regeneration and on-demand task RPCs onto the server.
func registerRPCHandlers(server messaging.Server, service *integrityService) error {
	for subject, handler := range map[string]messaging.RPCHandler{
		litenasintegritycontract.RegenerateBaselineRPCSubject: service.handleRegenerateBaselineRPC,
		litenasintegritycontract.StartCheckTaskSubject:        service.handleStartCheckTask,
		litenasintegritycontract.RetryCheckTaskSubject:        service.handleRetryCheckTask,
		litenasintegritycontract.CheckTaskStatusSubject:       service.handleCheckTaskStatus,
		litenasintegritycontract.ActiveTasksSubject:           service.handleActiveTasks,
		litenasintegritycontract.ClearTaskSubject:             service.handleClearTask,
		litenasintegritycontract.StartBaselineTaskSubject:     service.handleStartBaselineTask,
		litenasintegritycontract.InfoSubject:                  service.handleInfo,
	} {
		if err := server.RegisterRPC(subject, handler); err != nil {
			return err
		}
	}
	return nil
}

// handleInfo returns active AIDE database metadata to an authorized caller.
func (service *integrityService) handleInfo(ctx context.Context, envelope messaging.Envelope) (any, error) {
	var request litenasintegritycontract.InfoRequest
	if !decodeRPCRequest(envelope, &request, service.validator) {
		return nil, errors.New("invalid integrity info request")
	}
	if _, err := service.authorizeBaselineRequest(ctx, request.AccessToken); err != nil {
		service.logBaselineAuthorizationFailure(err)
		return litenasintegritycontract.InfoResponse{}, err
	}
	response := litenasintegritycontract.InfoResponse{BaselinePath: aideDatabasePath}
	info, err := os.Stat(aideDatabasePath)
	if errors.Is(err, os.ErrNotExist) {
		info, err = os.Stat(aideDatabaseGZ)
		if err == nil {
			response.BaselinePath = aideDatabaseGZ
		}
	}
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			response.Details = err.Error()
		}
		return response, nil
	}
	response.BaselineAvailable = info.Mode().IsRegular()
	updated := info.ModTime().UTC()
	response.BaselineUpdatedAt = &updated
	response.BaselineSize = info.Size()
	return response, nil
}

// handleStartBaselineTask authorizes, queues baseline generation, and publishes
// a warning alert naming the authenticated operator.
func (service *integrityService) handleStartBaselineTask(ctx context.Context, envelope messaging.Envelope) (any, error) {
	var request litenasintegritycontract.StartBaselineRequest
	if !decodeRPCRequest(envelope, &request, service.validator) {
		return nil, errors.New("invalid integrity baseline request")
	}
	username, err := service.authorizeBaselineRequest(ctx, request.AccessToken)
	if err != nil {
		service.logBaselineAuthorizationFailure(err)
		return litenasintegritycontract.StartBaselineResponse{}, err
	}
	if service.tasks == nil {
		return litenasintegritycontract.StartBaselineResponse{}, errors.New("background task manager unavailable")
	}
	spec := service.baselineGenerationSpec()
	spec.Source = backgroundtasks.SourceUser
	spec.RequestedBy = username
	snapshot, err := service.tasks.StartExclusive(spec)
	if err != nil {
		return litenasintegritycontract.StartBaselineResponse{}, err
	}
	message := fmt.Sprintf("%s user has triggered a new integrity baseline check", username)
	payload := loggingmanagercontract.AlertPayload{
		EventID: service.nextEventID(), Category: eventCategory,
		Severity: sharedloggingenum.SeverityWarning, Source: serviceName,
		Message: message, TriggerValue: message, CreatedAt: service.clock().UTC().Format(time.RFC3339),
		Mitigate: "Confirm this baseline generation was authorized. Review integrity changes before trusting the new baseline.",
	}
	if err := service.client.Publish(ctx, securityloggingmanagercontract.AlertSubject, payload); err != nil {
		service.logger.Error("failed to publish baseline generation warning", "username", username, "task_id", snapshot.ID, "error", err)
	}
	return litenasintegritycontract.StartBaselineResponse{
		TaskID: snapshot.ID, Kind: snapshot.Kind, Target: snapshot.Target, Source: snapshot.Source,
		RequestedBy: snapshot.RequestedBy, State: string(snapshot.State),
	}, nil
}

// baselineGenerationSpec runs AIDE initialization and promotes its generated
// database before the task is reported as successful.
func (service *integrityService) baselineGenerationSpec() backgroundtasks.CommandSpec {
	return backgroundtasks.CommandSpec{
		Kind: aideBaselineTaskKind, Name: sudoBinary, Args: service.aideCommandArgs("--init"), OutputLimit: 1 << 20,
		AfterSuccess: func(ctx context.Context) error {
			if err := service.replaceActiveDatabase(ctx); err != nil {
				return err
			}
			return service.normalizeActiveIncidents(ctx, aideBaselineMessage)
		},
	}
}

// nextEventID allocates an event identifier under the service state lock.
func (service *integrityService) nextEventID() string {
	service.mu.Lock()
	defer service.mu.Unlock()
	return service.nextEventIDLocked()
}

// handleStartCheckTask authorizes and queues one fixed `aide --check` task.
func (service *integrityService) handleStartCheckTask(ctx context.Context, envelope messaging.Envelope) (any, error) {
	var request litenasintegritycontract.StartCheckRequest
	if !decodeRPCRequest(envelope, &request, service.validator) {
		return nil, errors.New("invalid integrity check request")
	}
	username, err := service.authorizeBaselineRequest(ctx, request.AccessToken)
	if err != nil {
		service.logBaselineAuthorizationFailure(err)
		return litenasintegritycontract.StartCheckResponse{}, err
	}
	if service.tasks == nil {
		return litenasintegritycontract.StartCheckResponse{}, errors.New("background task manager unavailable")
	}
	spec := service.integrityCheckSpec()
	spec.Source = backgroundtasks.SourceUser
	spec.RequestedBy = username
	snapshot, err := service.tasks.StartExclusive(spec)
	if err != nil {
		return litenasintegritycontract.StartCheckResponse{}, err
	}
	return litenasintegritycontract.StartCheckResponse{
		TaskID: snapshot.ID, Kind: snapshot.Kind, Target: snapshot.Target, Source: snapshot.Source,
		RequestedBy: snapshot.RequestedBy, State: string(snapshot.State),
	}, nil
}

// handleRetryCheckTask authorizes a fresh attempt using the saved AIDE command.
func (service *integrityService) handleRetryCheckTask(ctx context.Context, envelope messaging.Envelope) (any, error) {
	var request litenasintegritycontract.TaskRequest
	if !decodeRPCRequest(envelope, &request, service.validator) {
		return nil, errors.New("invalid integrity task request")
	}
	username, err := service.authorizeBaselineRequest(ctx, request.AccessToken)
	if err != nil {
		service.logBaselineAuthorizationFailure(err)
		return litenasintegritycontract.TaskRetryResponse{}, err
	}
	if service.tasks == nil {
		return litenasintegritycontract.TaskRetryResponse{}, errors.New("background task manager unavailable")
	}
	previous, err := service.tasks.Status(request.TaskID)
	if err != nil {
		return litenasintegritycontract.TaskRetryResponse{}, err
	}
	if previous.Kind != aideCheckTaskKind {
		return litenasintegritycontract.TaskRetryResponse{}, errors.New("task is not an integrity check")
	}
	snapshot, err := service.tasks.RetryExclusiveWithMetadata(
		request.TaskID,
		backgroundtasks.SourceUser,
		username,
	)
	if err != nil {
		return litenasintegritycontract.TaskRetryResponse{}, err
	}
	return litenasintegritycontract.TaskRetryResponse{PreviousTaskID: request.TaskID, TaskID: snapshot.ID, State: string(snapshot.State)}, nil
}

// handleCheckTaskStatus returns the latest authorized task snapshot.
func (service *integrityService) handleCheckTaskStatus(ctx context.Context, envelope messaging.Envelope) (any, error) {
	var request litenasintegritycontract.TaskRequest
	if !decodeRPCRequest(envelope, &request, service.validator) {
		return nil, errors.New("invalid integrity task request")
	}
	if _, err := service.authorizeBaselineRequest(ctx, request.AccessToken); err != nil {
		service.logBaselineAuthorizationFailure(err)
		return litenasintegritycontract.TaskStatusResponse{}, err
	}
	if service.tasks == nil {
		return litenasintegritycontract.TaskStatusResponse{}, errors.New("background task manager unavailable")
	}
	snapshot, err := service.tasks.Status(request.TaskID)
	if err != nil {
		return litenasintegritycontract.TaskStatusResponse{}, err
	}
	return taskStatusResponse(snapshot), nil
}

// handleActiveTasks returns queued or running tasks for the authorized UI.
func (service *integrityService) handleActiveTasks(ctx context.Context, envelope messaging.Envelope) (any, error) {
	var request litenasintegritycontract.ActiveTasksRequest
	if !decodeRPCRequest(envelope, &request, service.validator) {
		return nil, errors.New("invalid active integrity task request")
	}
	if _, err := service.authorizeBaselineRequest(ctx, request.AccessToken); err != nil {
		service.logBaselineAuthorizationFailure(err)
		return backgroundtaskscontract.ActiveTasksResponse{}, err
	}
	if service.tasks == nil {
		return backgroundtaskscontract.ActiveTasksResponse{}, errors.New("background task manager unavailable")
	}
	snapshots := service.tasks.Active()
	response := backgroundtaskscontract.ActiveTasksResponse{Tasks: make([]backgroundtaskscontract.StatusCheckResponse, 0, len(snapshots))}
	for _, snapshot := range snapshots {
		response.Tasks = append(response.Tasks, taskStatusResponse(snapshot))
	}
	return response, nil
}

// handleClearTask removes one completed AIDE snapshot only while the service is idle.
func (service *integrityService) handleClearTask(ctx context.Context, envelope messaging.Envelope) (any, error) {
	var request litenasintegritycontract.TaskRequest
	if !decodeRPCRequest(envelope, &request, service.validator) {
		return nil, errors.New("invalid integrity clear-task request")
	}
	if _, err := service.authorizeBaselineRequest(ctx, request.AccessToken); err != nil {
		return backgroundtaskscontract.ClearResponse{}, err
	}
	if service.tasks == nil {
		return backgroundtaskscontract.ClearResponse{}, errors.New("background task manager unavailable")
	}
	if err := service.tasks.Clear(request.TaskID); errors.Is(err, backgroundtasks.ErrBusy) {
		return backgroundtaskscontract.ClearResponse{State: "busy"}, nil
	} else if err != nil {
		return backgroundtaskscontract.ClearResponse{}, err
	}
	return backgroundtaskscontract.ClearResponse{State: "cleared"}, nil
}

// integrityCheckSpec binds AIDE execution to existing integrity alert reporting.
func (service *integrityService) integrityCheckSpec() backgroundtasks.CommandSpec {
	return backgroundtasks.CommandSpec{Kind: aideCheckTaskKind, Name: sudoBinary, Args: service.aideCommandArgs("--check"), OutputLimit: 1 << 20}
}

// forwardIntegrityTaskResults maps manager snapshots onto the reporter's bounded result channel.
func forwardIntegrityTaskResults(snapshots <-chan backgroundtasks.Snapshot, results chan<- checkResult, service *integrityService) {
	for snapshot := range snapshots {
		if snapshot.Kind == aideBaselineTaskKind {
			if snapshot.State == backgroundtasks.StateSucceeded {
				service.logger.Info("AIDE baseline generation completed", "task_id", snapshot.ID)
			} else {
				service.logger.Warn(
					"AIDE baseline generation did not complete",
					"task_id", snapshot.ID,
					"state", snapshot.State,
					"error", snapshot.Error,
				)
			}
			continue
		}
		result := integrityTaskResult(snapshot)
		results <- result
	}
}

// integrityTaskResult maps one completed manager snapshot to an integrity outcome.
func integrityTaskResult(snapshot backgroundtasks.Snapshot) checkResult {
	result := checkResult{Output: sanitizeCommandOutput([]byte(snapshot.Output)), Status: checkStatusExecutionError}
	if snapshot.State == backgroundtasks.StateCancelled {
		result.Status = checkStatusCancelled
	} else if snapshot.State == backgroundtasks.StateSucceeded && snapshot.ExitCode != nil && *snapshot.ExitCode == 0 {
		result.Status = checkStatusNormal
	} else if snapshot.State == backgroundtasks.StateFailed {
		result.Status = checkStatusFailure
	}
	if result.Status == checkStatusFailure && result.Output == "" {
		fallback := aideFailureFallback
		if taskError := strings.TrimSpace(snapshot.Error); taskError != "" {
			fallback = "AIDE integrity check failed: " + taskError
		}
		result.Output = fallback
	} else if result.Status == checkStatusExecutionError && result.Output == "" {
		result.Output = executionFailureEvidence("", errors.New(strings.TrimSpace(snapshot.Error)))
	}
	return result
}

// taskStatusResponse maps the runner snapshot to the shared transport contract.
func taskStatusResponse(snapshot backgroundtasks.Snapshot) litenasintegritycontract.TaskStatusResponse {
	var progress *backgroundtaskscontract.StatusCheckProgress
	if snapshot.Progress != nil {
		progress = &backgroundtaskscontract.StatusCheckProgress{Percent: snapshot.Progress.Percent, Message: snapshot.Progress.Message}
	}
	return litenasintegritycontract.TaskStatusResponse{
		TaskID: snapshot.ID, Kind: snapshot.Kind, Target: snapshot.Target,
		Source: snapshot.Source, RequestedBy: snapshot.RequestedBy,
		State: string(snapshot.State), StartedAt: snapshot.StartedAt, UpdatedAt: snapshot.UpdatedAt,
		FinishedAt: snapshot.FinishedAt, ExitCode: snapshot.ExitCode, Error: snapshot.Error,
		Output: snapshot.Output, OutputTruncated: snapshot.OutputTruncated, Progress: progress,
	}
}

// runAuthRefreshLoop keeps the background service token fresh for alert
// publishing and logging-manager mutations.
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

// handleAuthRefreshTick rotates or reacquires the background service token.
func handleAuthRefreshTick(ctx context.Context, infra servicemodules.Infra) {
	refreshErr := infra.AuthTokenManager.Refresh(ctx)
	if refreshErr == nil {
		infra.Logger.Debug("integrity auth token refreshed")
		return
	}

	if err := infra.AuthTokenManager.Login(ctx); err != nil {
		infra.Logger.Warn("integrity auth token login failed", "error", err)
		return
	}

	infra.Logger.Info("integrity auth token login succeeded")
}

// queueScheduledCheck admits one scheduled AIDE check only when the manager is idle.
func (service *integrityService) queueScheduledCheck(log sharedlogger.Logger) {
	if service.tasks == nil {
		log.Error("scheduled AIDE check skipped because background task manager is unavailable")
		return
	}
	spec := service.integrityCheckSpec()
	spec.Source = backgroundtasks.SourceTimer
	snapshot, err := service.tasks.StartExclusive(spec)
	if errors.Is(err, backgroundtasks.ErrBusy) {
		log.Warn("scheduled AIDE check skipped because another integrity task is active")
		return
	}
	if err != nil {
		log.Error("scheduled AIDE check could not be queued", "error", err)
		return
	}
	log.Info("scheduled AIDE integrity check queued", "task_id", snapshot.ID)
}

// applyCheckResult logs one failed outcome before forwarding its alert lifecycle effect.
func (service *integrityService) applyCheckResult(ctx context.Context, result checkResult) {
	switch result.Status {
	case checkStatusNormal:
		if err := service.normalizeActiveIncidents(ctx, aideNormalMessage); err != nil {
			service.logger.Warn("failed to normalize integrity alert", "error", err)
		}
	case checkStatusFailure, checkStatusExecutionError:
		evidence := trimText(result.Output, maxTriggerValueLen, aideFailureFallback)
		service.logger.Warn(
			"AIDE check failed",
			"status", result.Status.String(),
			"evidence", evidence,
		)
		if err := service.recordIntegrityFailure(ctx, evidence); err != nil {
			service.logger.Warn("failed to report AIDE failure to security logging manager", "error", err)
			return
		}
		service.logger.Info("AIDE failure reported to security logging manager", "status", result.Status.String())
	case checkStatusCancelled:
		service.logger.Warn("on-demand AIDE integrity check cancelled")
	}
}

// handleRegenerateBaselineRPC validates one privileged caller and queues
// baseline generation when authorization succeeds.
func (service *integrityService) handleRegenerateBaselineRPC(ctx context.Context, envelope messaging.Envelope) (any, error) {
	var request litenasintegritycontract.RegenerateBaselineRequest
	if !decodeRPCRequest(envelope, &request, service.validator) {
		return litenasintegritycontract.RegenerateBaselineResponse{OK: false}, nil
	}

	username, err := service.authorizeBaselineRequest(ctx, request.AccessToken)
	if err != nil {
		service.logBaselineAuthorizationFailure(err)
		return litenasintegritycontract.RegenerateBaselineResponse{OK: false}, nil
	}

	if err := service.regenerateBaseline(ctx, username); err != nil {
		service.logger.Warn("baseline regeneration failed", "error", err)
		return litenasintegritycontract.RegenerateBaselineResponse{OK: false}, nil
	}

	return litenasintegritycontract.RegenerateBaselineResponse{OK: true}, nil
}

// logBaselineAuthorizationFailure distinguishes denied callers from failed
// authorization dependencies without recording access tokens or request data.
func (service *integrityService) logBaselineAuthorizationFailure(err error) {
	if errors.Is(err, errUnauthorized) {
		service.logger.Warn("security_audit event=authorization_denied")
		return
	}
	service.logger.Error("baseline authorization check failed", "error", err)
}

// authorizeBaselineRequest validates the submitted human access token and
// resolves current caller roles through RBAC.
func (service *integrityService) authorizeBaselineRequest(ctx context.Context, accessToken string) (string, error) {
	var validateResponse authcontract.ValidateAccessTokenResponse
	if err := service.client.Request(
		ctx,
		authcontract.ValidateAccessTokenRPCSubject,
		authcontract.ValidateAccessTokenRequest{AccessToken: accessToken},
		&validateResponse,
	); err != nil {
		return "", err
	}

	if !validateResponse.Valid || validateResponse.Status != authcontract.StatusAuthenticated || strings.TrimSpace(validateResponse.Username) == "" {
		return "", errUnauthorized
	}

	var rolesResponse rbaccontract.GetSubjectRolesResponse
	if err := service.client.Request(
		ctx,
		rbaccontract.GetSubjectRolesRPCSubject,
		rbaccontract.GetSubjectRolesRequest{Username: validateResponse.Username},
		&rolesResponse,
	); err != nil {
		return "", err
	}

	if !roleauth.HasAnyRole(rolesResponse.Groups, roleauth.AllowedRoles(roleauth.RequirementSecurity)) {
		return "", errUnauthorized
	}

	return validateResponse.Username, nil
}

// regenerateBaseline queues `aide --init` through the exclusive task manager.
func (service *integrityService) regenerateBaseline(_ context.Context, requestedBy string) error {
	if service.tasks == nil {
		return errors.New("background task manager unavailable")
	}
	spec := service.baselineGenerationSpec()
	spec.Source = backgroundtasks.SourceUser
	spec.RequestedBy = requestedBy
	_, err := service.tasks.StartExclusive(spec)
	return err
}

// executionFailureEvidence keeps command output and the invocation error available to alert consumers.
func executionFailureEvidence(output string, err error) string {
	if output == "" {
		if err == nil || strings.TrimSpace(err.Error()) == "" {
			return aideExecutionFallback
		}
		return aideExecutionFallback + ": " + err.Error()
	}
	if err == nil || strings.TrimSpace(err.Error()) == "" {
		return trimText(output, maxTriggerValueLen, aideFailureFallback)
	}
	return trimText(output+"; AIDE command error: "+err.Error(), maxTriggerValueLen, output)
}

// aideCommandArgs builds the fixed AIDE argument vector with the configured host root prefix.
func (service *integrityService) aideCommandArgs(subcommand string) []string {
	return []string{
		aideBinary,
		"--config=" + aideConfigPath,
		aideRootPrefixOption + service.hostPrefix,
		subcommand,
	}
}

// replaceActiveDatabase promotes the generated `.new` AIDE database into the
// active database path using the same privileged execution path as AIDE itself.
func (service *integrityService) replaceActiveDatabase(ctx context.Context) error {
	if _, err := service.runner.CombinedOutput(ctx, sudoBinary, moveBinary, aideDatabaseNewPath, aideDatabasePath); err == nil {
		return nil
	}

	output, gzErr := service.runner.CombinedOutput(ctx, sudoBinary, moveBinary, aideDatabaseNewGZ, aideDatabaseGZ)
	if gzErr == nil {
		return nil
	}

	return fmt.Errorf("failed to replace active AIDE database: %w: %s", gzErr, sanitizeCommandOutput(output))
}

// recordIntegrityFailure creates one critical alert for this failed AIDE check.
func (service *integrityService) recordIntegrityFailure(ctx context.Context, output string) error {
	service.mu.Lock()
	defer service.mu.Unlock()

	evidence := trimText(output, maxTriggerValueLen, aideFailureFallback)
	effect, err := integrityTransition(ctx, len(service.active) > 0, integrityFailure)
	if err != nil {
		return err
	}
	if effect != integrityCreate {
		return errors.New("integrity lifecycle did not create an alert for a failed AIDE check")
	}
	eventID := service.nextEventIDLocked()
	payload := loggingmanagercontract.AlertPayload{
		EventID:      eventID,
		Category:     eventCategory,
		Severity:     sharedloggingenum.SeverityCritical,
		Source:       serviceName,
		Message:      trimText(evidence, maxAlertMessageLen, aideAlertMessage),
		TriggerValue: evidence,
		CreatedAt:    service.clock().UTC().Format(time.RFC3339),
		Mitigate:     "Review the AIDE report and verify each changed file against an approved change. Investigate unexpected changes before updating the baseline.",
	}
	if err := service.client.Publish(ctx, securityloggingmanagercontract.AlertSubject, payload); err != nil {
		return err
	}

	service.active = append(service.active, activeIncident{EventID: eventID})
	return nil
}

// normalizeActiveIncidents sets every cached integrity alert to `normal`.
func (service *integrityService) normalizeActiveIncidents(ctx context.Context, message string) error {
	service.mu.Lock()
	defer service.mu.Unlock()

	effect, err := integrityTransition(ctx, len(service.active) > 0, integrityRecovered)
	if err != nil {
		return err
	}
	if effect != integrityNormalize {
		return nil
	}

	for len(service.active) > 0 {
		var response loggingmanagercontract.OKResponse
		request := loggingmanagercontract.UpdateAlertStateInput{
			EventID: service.active[0].EventID,
			Status:  sharedloggingenum.StatusNormal,
			Message: stringPointer(trimText(message, maxAlertMessageLen, message)),
		}
		if err := service.client.Request(ctx, securityloggingmanagercontract.UpdateAlertStateRPCSubject, request, &response); err != nil {
			return err
		}
		if !response.OK {
			return errors.New("security logging manager rejected alert normalization")
		}
		service.active = service.active[1:]
	}

	return nil
}

// nextEventIDLocked increments the local counter and formats the next business
// event ID. The caller must hold `service.mu`.
func (service *integrityService) nextEventIDLocked() string {
	service.counter++
	if service.counter > maxEventCounter {
		service.counter = 1
	}

	return fmt.Sprintf("%s_%08d", eventIDPrefix, service.counter)
}

// decodeRPCRequest unmarshals and validates one RPC request payload.
func decodeRPCRequest(envelope messaging.Envelope, request any, requestValidator *validator.Validate) bool {
	if err := json.Unmarshal(envelope.Payload, request); err != nil {
		return false
	}

	return requestValidator.Struct(request) == nil
}

// initialEventCounter derives a non-negative startup seed from current time.
func initialEventCounter(now time.Time) uint64 {
	seconds := now.Unix()
	if seconds <= 0 {
		return 0
	}

	return uint64(seconds) % maxEventCounter
}

// sanitizeCommandOutput trims command output into a stable one-line log or
// alert payload representation.
func sanitizeCommandOutput(output []byte) string {
	return strings.TrimSpace(string(output))
}

// trimText bounds a text field to the repository contract limit while
// preserving a fallback message when the candidate value is empty.
func trimText(text string, limit int, fallback string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		trimmed = fallback
	}
	if len(trimmed) <= limit {
		return trimmed
	}
	return trimmed[:limit]
}

// stringPointer returns a pointer to one string value.
func stringPointer(value string) *string {
	return &value
}
