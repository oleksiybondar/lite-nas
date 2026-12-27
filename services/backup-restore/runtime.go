package backuprestore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-playground/validator/v10"
	"gopkg.in/ini.v1"

	"lite-nas/shared/authtoken"
	"lite-nas/shared/config"
	sharedcontracts "lite-nas/shared/contracts"
	contract "lite-nas/shared/contracts/backuprestore"
	managercontract "lite-nas/shared/contracts/servicesmanager"
	"lite-nas/shared/fileio"
	"lite-nas/shared/logger"
	"lite-nas/shared/messaging"
	"lite-nas/shared/modules"
	"lite-nas/shared/roleauth"
	"lite-nas/shared/workers"
)

// Runtime owns configured backup targets and serialized host mutations.
type Runtime struct {
	specs    map[string]Spec
	store    Store
	verifier authtoken.Verifier
	validate *validator.Validate
	client   messaging.Client
	mutex    sync.Mutex
	session  *mergeSession
	tasks    *backupTaskRunner
	log      logger.Logger
}

// Serve starts the on-demand NATS service and blocks until shutdown.
func Serve(ctx context.Context, configPath string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("backup restore service requires root")
	}
	reader, err := fileio.NewFileReader(configPath)
	if err != nil {
		return err
	}
	configuration, err := config.LoadINI(reader)
	if err != nil {
		return err
	}
	sharedConfig, err := config.LoadSharedAuthTokenConfig(configuration)
	if err != nil {
		return err
	}
	section := configuration.Section("backup")
	if !section.HasKey("host_prefix") {
		prefix := os.Getenv("LITE_NAS_BACKUP_HOST_PREFIX")
		if prefix == "" {
			prefix = "/"
		}
		section.Key("host_prefix").SetValue(prefix)
	}
	hostPrefix, err := config.HostPrefix(section)
	if err != nil {
		return err
	}
	if strings.ContainsAny(hostPrefix, "=\x00") {
		return fmt.Errorf("backup host_prefix cannot contain an equals sign or NUL")
	}
	store := Store{HostPrefix: hostPrefix, UFW: newUFWPlugin(hostPrefix)}
	specDir, storeRoot, err := runtimePaths(configuration)
	if err != nil {
		return err
	}
	store.Root = store.hostPath(storeRoot)
	if err := rejectSymlinkParents(store.Root); err != nil {
		return err
	}
	if err := os.MkdirAll(store.Root, 0o700); err != nil {
		return err
	}
	if info, err := os.Lstat(store.Root); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("backup store must be a directory")
	}
	if err := os.Chmod(store.Root, 0o700); err != nil {
		return err
	}
	specs, err := LoadSpecs(specDir)
	if err != nil {
		return err
	}
	for _, spec := range specs {
		for _, selection := range spec.Selections {
			if selection.Path == storeRoot || strings.HasPrefix(selection.Path, storeRoot+"/") || selection.Directory && strings.HasPrefix(storeRoot, selection.Path+"/") {
				return fmt.Errorf("backup store overlaps application %s selection %s", spec.Application, selection.Path)
			}
		}
	}
	certificate, err := os.ReadFile(sharedConfig.AuthTokens.VerificationCert)
	if err != nil {
		return err
	}
	key, err := authtoken.ParseEd25519CertificatePublicKeyPEM(certificate)
	if err != nil {
		return err
	}
	verifier, err := authtoken.NewVerifier(authtoken.VerifierOptions{
		Issuer: sharedConfig.AuthTokens.Issuer, Audience: sharedConfig.AuthTokens.Audience,
		ClockSkew: sharedConfig.AuthTokens.ClockSkew,
	}, key)
	if err != nil {
		return err
	}
	infra, err := modules.NewCoreClientServerInfra(sharedcontracts.ServiceBackupRestore, sharedConfig.Logging, sharedConfig.Messaging)
	if err != nil {
		return err
	}
	defer infra.Close()
	runtime := &Runtime{specs: specs, store: store, log: infra.Logger, verifier: verifier, validate: validator.New(validator.WithRequiredStructEnabled()), client: infra.Client}
	runtime.tasks, err = newBackupTaskRunner(store.Root, runtime)
	if err != nil {
		return err
	}
	runtime.tasks.onPersistenceError = func(err error) {
		infra.Logger.Error("backup task status persistence failed", "error", err)
	}
	workers.NewBaseWorker(runtime.tasks.Run).Start(ctx)
	if err := runtime.register(infra.Server); err != nil {
		runtime.tasks.Close()
		return err
	}
	infra.Logger.Info("backup restore service started", "applications", len(specs))
	<-ctx.Done()
	if err := infra.Server.Drain(); err != nil {
		infra.Logger.Error("backup restore RPC drain failed", "error", err)
	}
	runtime.tasks.Close()
	return ctx.Err()
}

// runtimePaths reads the two service-owned directories from validated startup config.
func runtimePaths(configuration *ini.File) (string, string, error) {
	section := configuration.Section("backup")
	specDir := section.Key("spec_dir").String()
	storeRoot := section.Key("store_root").String()
	if !filepath.IsAbs(specDir) || !filepath.IsAbs(storeRoot) || specDir == "/" || storeRoot == "/" || filepath.Clean(specDir) != specDir || filepath.Clean(storeRoot) != storeRoot {
		return "", "", fmt.Errorf("backup directories must be clean absolute paths")
	}
	return specDir, storeRoot, nil
}

// decodeRequest enforces the complete JSON request shape and administrator token.
func decodeRequest[T any](runtime *Runtime, envelope messaging.Envelope) (T, error) {
	var request T
	limit := 16 * 1024
	if _, ok := any(request).(contract.MergeWriteRequest); ok {
		limit = 128 * 1024
	}
	if len(envelope.Payload) > limit {
		return request, fmt.Errorf("request too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(envelope.Payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return request, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return request, fmt.Errorf("unexpected trailing JSON")
	}
	if err := runtime.validate.Struct(request); err != nil {
		return request, err
	}
	token := ""
	switch value := any(request).(type) {
	case contract.ApplicationsRequest:
		token = value.AccessToken
	case contract.ApplicationRequest:
		token = value.AccessToken
	case contract.BackupRequest:
		token = value.AccessToken
	case contract.BackupTaskStartRequest:
		token = value.AccessToken
	case contract.BackupTaskRequest:
		token = value.AccessToken
	case contract.BackupAllRequest:
		token = value.AccessToken
	case contract.RestoreRequest:
		token = value.AccessToken
	case contract.RestoreByNameRequest:
		token = value.AccessToken
	case contract.RestoreAllByNameRequest:
		token = value.AccessToken
	case contract.VersionRequest:
		token = value.AccessToken
	case contract.DeleteAllByNameRequest:
		token = value.AccessToken
	case contract.MergeStartRequest:
		token = value.AccessToken
	case contract.MergeReadRequest:
		token = value.AccessToken
	case contract.MergeWriteRequest:
		token = value.AccessToken
	case contract.MergeActionRequest:
		token = value.AccessToken
	case contract.MergeSaveRequest:
		token = value.AccessToken
	}
	validationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	claims, err := authtoken.VerifyLive(validationCtx, runtime.client, runtime.verifier, token)
	if err != nil || !roleauth.MatchesRequirement(claims.Roles, roleauth.RequirementAdministrator) {
		if runtime.log != nil {
			runtime.log.Warn("security_audit event=backup_restore_authorization_denied")
		}
		return request, fmt.Errorf("administrator authorization required")
	}
	return request, nil
}

// register binds validated RPC operations to the shared messaging server.
func (runtime *Runtime) register(server messaging.Server) error {
	for _, operation := range []struct {
		subject string
		handler messaging.RPCHandler
	}{
		{contract.MergeStartSubject, runtime.mergeStart},
		{contract.MergeReadSubject, runtime.mergeRead},
		{contract.MergeStatusSubject, runtime.mergeStatus},
		{contract.MergeWriteSubject, runtime.mergeWrite},
		{contract.MergeApplySubject, runtime.mergeApply},
		{contract.MergeSaveSubject, runtime.mergeSave},
		{contract.MergeDiscardSubject, runtime.mergeDiscard},
	} {
		if err := server.RegisterRPC(operation.subject, operation.handler); err != nil {
			return err
		}
	}
	if err := server.RegisterRPC(contract.ApplicationsSubject, runtime.applications); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.BackedUpSubject, runtime.backedUp); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.VersionsSubject, runtime.versions); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.MetadataSubject, runtime.metadata); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.DeleteSubject, runtime.deleteBackup); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.DeleteAllByNameSubject, runtime.deleteAllByName); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.BackupSubject, runtime.backup); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.BackupAllSubject, runtime.backupAll); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.BackupTaskStartSubject, runtime.startBackupTask); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.BackupTaskStatusSubject, runtime.backupTaskStatus); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.DiffSubject, runtime.diff); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.RestoreSubject, runtime.restore); err != nil {
		return err
	}
	if err := server.RegisterRPC(contract.RestoreByNameSubject, runtime.restoreByName); err != nil {
		return err
	}
	return server.RegisterRPC(contract.RestoreAllByNameSubject, runtime.restoreAllByName)
}

// backedUp returns applications with stored history, including removed specs.
func (runtime *Runtime) backedUp(_ context.Context, envelope messaging.Envelope) (any, error) {
	if _, err := decodeRequest[contract.ApplicationsRequest](runtime, envelope); err != nil {
		return nil, err
	}
	applications, err := runtime.store.BackedUpApplications()
	return contract.ApplicationsResponse{Applications: applications}, err
}

// diff compares a stored version with current files without returning content.
func (runtime *Runtime) diff(_ context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.VersionRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	spec, ok := runtime.specs[request.Application]
	if !ok {
		return nil, fmt.Errorf("unknown application")
	}
	runtime.mutex.Lock()
	defer runtime.mutex.Unlock()
	differences, err := runtime.store.Diff(spec, request.Version)
	if err != nil {
		return nil, err
	}
	response := contract.DiffResponse{Differences: make([]contract.Difference, 0, len(differences))}
	for _, difference := range differences {
		response.Differences = append(response.Differences, contract.Difference{Path: difference.Path, Status: difference.Status})
	}
	return response, nil
}

// applications returns the configured application inventory after authorization.
func (runtime *Runtime) applications(_ context.Context, envelope messaging.Envelope) (any, error) {
	if _, err := decodeRequest[contract.ApplicationsRequest](runtime, envelope); err != nil {
		return nil, err
	}
	applications := make([]string, 0, len(runtime.specs))
	for application := range runtime.specs {
		applications = append(applications, application)
	}
	sort.Strings(applications)
	return contract.ApplicationsResponse{Applications: applications}, nil
}

// versions lists completed versions for a configured application.
func (runtime *Runtime) versions(_ context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.ApplicationRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	versions, err := runtime.store.Versions(request.Application)
	if err != nil {
		return nil, err
	}
	snapshots := make([]contract.SnapshotSummary, 0, len(versions))
	for _, version := range versions {
		metadata, err := runtime.store.Metadata(request.Application, version)
		if err != nil {
			return nil, err
		}
		snapshots = append(snapshots, contract.SnapshotSummary{Version: version, Name: metadata.Name})
	}
	return contract.VersionsResponse{Versions: versions, Snapshots: snapshots}, nil
}

// metadata reads details for one configured application's stored version.
func (runtime *Runtime) metadata(_ context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.VersionRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	if _, ok := runtime.specs[request.Application]; !ok {
		return nil, fmt.Errorf("unknown application")
	}
	metadata, err := runtime.store.Metadata(request.Application, request.Version)
	if err != nil {
		return nil, err
	}
	return contract.BackupMetadataResponse(metadata), nil
}

// deleteBackup serializes removal with backup, restore, and merge mutations.
func (runtime *Runtime) deleteBackup(_ context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.VersionRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	if _, ok := runtime.specs[request.Application]; !ok {
		return nil, fmt.Errorf("unknown application")
	}
	runtime.mutex.Lock()
	defer runtime.mutex.Unlock()
	if err := runtime.store.Delete(request.Application, request.Version); err != nil {
		return nil, err
	}
	return contract.DeleteResponse{Deleted: true}, nil
}

// deleteAllByName removes exact-name snapshots across configured applications and records partial failures.
func (runtime *Runtime) deleteAllByName(_ context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.DeleteAllByNameRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	runtime.mutex.Lock()
	defer runtime.mutex.Unlock()
	applications := make([]string, 0, len(runtime.specs))
	for application := range runtime.specs {
		applications = append(applications, application)
	}
	sort.Strings(applications)
	response := contract.DeleteAllByNameResponse{Results: make([]contract.DeleteAllByNameResult, 0)}
	for _, application := range applications {
		versions, err := runtime.store.Versions(application)
		if err != nil {
			return nil, err
		}
		for _, version := range versions {
			metadata, err := runtime.store.Metadata(application, version)
			if err != nil {
				response.Results = append(response.Results, contract.DeleteAllByNameResult{Application: application, Version: version, Status: "failed", Error: err.Error()})
				continue
			}
			if metadata.Name != request.Name {
				continue
			}
			result := contract.DeleteAllByNameResult{Application: application, Version: version, Status: "deleted"}
			if err := runtime.store.Delete(application, version); err != nil {
				result.Status, result.Error = "failed", err.Error()
			}
			response.Results = append(response.Results, result)
		}
	}
	return response, nil
}

// backup serializes snapshot creation with restore operations.
func (runtime *Runtime) backup(_ context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.BackupRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	spec, ok := runtime.specs[request.Application]
	if !ok {
		return nil, fmt.Errorf("unknown application")
	}
	runtime.mutex.Lock()
	defer runtime.mutex.Unlock()
	claims, err := runtime.verifier.Verify(request.AccessToken)
	if err != nil {
		return nil, err
	}
	version, err := runtime.store.BackupWithMetadata(spec, request.Name, request.Description, claims.Login)
	return contract.BackupResponse{Version: version}, err
}

// startBackupTask authenticates and queues one durable asynchronous backup task.
func (runtime *Runtime) startBackupTask(_ context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.BackupTaskStartRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	if !request.All {
		if _, ok := runtime.specs[request.Application]; !ok {
			return nil, fmt.Errorf("unknown application")
		}
	}
	claims, err := runtime.verifier.Verify(request.AccessToken)
	if err != nil {
		return nil, err
	}
	return runtime.tasks.Start(request.Application, request.All, request.Name, request.Description, claims.Login)
}

// backupTaskStatus returns the authenticated caller's pollable task snapshot.
func (runtime *Runtime) backupTaskStatus(_ context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.BackupTaskRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	return runtime.tasks.Status(strings.ToLower(request.TaskID))
}

// backupAll visits configured applications one by one and reports every outcome.
func (runtime *Runtime) backupAll(_ context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.BackupAllRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	claims, err := runtime.verifier.Verify(request.AccessToken)
	if err != nil {
		return nil, err
	}
	runtime.mutex.Lock()
	defer runtime.mutex.Unlock()
	names := make([]string, 0, len(runtime.specs))
	for name := range runtime.specs {
		names = append(names, name)
	}
	sort.Strings(names)
	response := contract.BackupAllResponse{Results: make([]contract.BackupAllResult, 0, len(names))}
	for _, name := range names {
		response.Results = append(response.Results, runtime.backupOne(runtime.specs[name], request.Name, request.Description, claims.Login))
	}
	return response, nil
}

// restore serializes privileged writes with backup creation.
func (runtime *Runtime) restore(ctx context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.RestoreRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	spec, ok := runtime.specs[request.Application]
	if !ok {
		return nil, fmt.Errorf("unknown application")
	}
	mode := RestoreMode(request.Mode)
	runtime.mutex.Lock()
	defer runtime.mutex.Unlock()
	return runtime.restoreVersion(ctx, spec, request.Version, mode, request.AccessToken)
}

// restoreVersion applies one selected archive and reports service restart warnings.
// Callers hold runtime.mutex while this operation runs.
func (runtime *Runtime) restoreVersion(ctx context.Context, spec Spec, version string, mode RestoreMode, token string) (contract.RestoreResponse, error) {
	if err := runtime.store.Restore(spec, version, mode); err != nil {
		return contract.RestoreResponse{}, err
	}
	response := contract.RestoreResponse{Restored: true}
	for _, unit := range spec.RestartUnits {
		var result managercontract.ActionResponse
		err := runtime.client.Request(ctx, managercontract.RestartSubject, managercontract.ActionRequest{AccessToken: token, Unit: unit}, &result)
		if err != nil || !result.Completed {
			if err == nil {
				err = fmt.Errorf("restart was not confirmed")
			}
			response.Warnings = append(response.Warnings, fmt.Sprintf("%s: %v", unit, err))
		}
	}
	return response, nil
}

// restoreByName applies the newest matching version for one configured application.
func (runtime *Runtime) restoreByName(ctx context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.RestoreByNameRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	spec, ok := runtime.specs[request.Application]
	if !ok {
		return nil, fmt.Errorf("unknown application")
	}
	runtime.mutex.Lock()
	defer runtime.mutex.Unlock()
	version, err := runtime.store.VersionByName(request.Application, request.Name)
	if err != nil {
		return nil, err
	}
	if version == "" {
		return nil, fmt.Errorf("no backup named %q for %s", request.Name, request.Application)
	}
	result, err := runtime.restoreVersion(ctx, spec, version, RestoreMode(request.Mode), request.AccessToken)
	if err != nil {
		return nil, err
	}
	return contract.RestoreByNameResponse{Version: version, Restored: result.Restored, Warnings: result.Warnings}, nil
}

// restoreAllByName visits configured applications in stable order and skips missing names.
func (runtime *Runtime) restoreAllByName(ctx context.Context, envelope messaging.Envelope) (any, error) {
	request, err := decodeRequest[contract.RestoreAllByNameRequest](runtime, envelope)
	if err != nil {
		return nil, err
	}
	runtime.mutex.Lock()
	defer runtime.mutex.Unlock()
	applications := make([]string, 0, len(runtime.specs))
	for application := range runtime.specs {
		applications = append(applications, application)
	}
	sort.Strings(applications)
	response := contract.RestoreAllByNameResponse{Results: make([]contract.RestoreAllByNameResult, 0, len(applications))}
	for _, application := range applications {
		result := contract.RestoreAllByNameResult{Application: application}
		version, err := runtime.store.VersionByName(application, request.Name)
		if err != nil {
			result.Status, result.Error = "failed", err.Error()
		} else if version == "" {
			result.Status = "skipped"
		} else {
			result.Version = version
			restored, restoreErr := runtime.restoreVersion(ctx, runtime.specs[application], version, RestoreMode(request.Mode), request.AccessToken)
			if restoreErr != nil {
				result.Status, result.Error = "failed", restoreErr.Error()
			} else {
				result.Status, result.Warnings = "completed", restored.Warnings
			}
		}
		response.Results = append(response.Results, result)
	}
	return response, nil
}
