package modules

import (
	"lite-nas/services/web-gateway/services"
	"lite-nas/shared/messaging"
)

// Services groups the gateway service-layer dependencies.
//
// The fields are populated once during startup and are expected to be treated
// as logically read-only by the runtime after construction.
type Services struct {
	DockerManagement   services.DockerManagementService
	ZFSManagement      services.ZFSManagementService
	UsersManagement    services.UsersManagementService
	Sharing            services.SharingManagementService
	ServicesManagement services.ServicesManagementService
	SessionsManagement services.SessionsManagementService
	AuthSessions       services.AuthSessionsService
	Journal            services.JournalService
	USBManager         services.USBManagementService
	Auth               services.AuthService
	SystemAlerts       services.AlertsService
	SecurityAlerts     services.AlertsService
	SystemMetrics      services.SystemMetricsService
	SensorMonitor      services.SensorMonitorService
	ProcessMetrics     services.ProcessMetricsService
	ServiceMetrics     services.ServiceMetricsService
	DiskMetrics        services.DiskMetricsService
	NetworkManagement  services.NetworkManagementService
	NetworkMetrics     services.NetworkMetricsService
	ZFSMetrics         services.ZFSMetricsService
	BackupRestore      services.BackupRestoreService
	SecurityTasks      services.SecurityTasksService
	SecurityAutomation services.SecurityAutomationService
	OperationalSafety  services.OperationalSafetyService
	LogAudit           services.LogAuditService
	MomentsQueue       services.MomentsQueueService
}

// NewServicesModule assembles the service-layer dependencies used by the
// gateway runtime.
//
// Parameters:
//   - client: messaging client used by services that call backend modules
//   - authVerifier: local verifier for JWT access tokens
func NewServicesModule(client messaging.Client, authVerifier services.AccessTokenVerifier) Services {
	return Services{
		DockerManagement:   services.NewDockerManagementService(client),
		ZFSManagement:      services.NewZFSManagementService(client),
		UsersManagement:    services.NewUsersManagementService(client),
		Sharing:            services.NewSharingManagementService(client),
		ServicesManagement: services.NewServicesManagementService(client),
		SessionsManagement: services.NewSessionsManagementService(client),
		AuthSessions:       services.NewAuthSessionsService(client),
		Journal:            services.NewJournalService(client),
		USBManager:         services.NewUSBManagementService(client),
		Auth:               services.NewAuthService(client, authVerifier),
		SystemAlerts:       services.NewSystemAlertsService(client),
		SecurityAlerts:     services.NewSecurityAlertsService(client),
		SystemMetrics:      services.NewSystemMetricsService(client),
		SensorMonitor:      services.NewSensorMonitorService(client),
		ProcessMetrics:     services.NewProcessMetricsService(client),
		ServiceMetrics:     services.NewServiceMetricsService(client),
		DiskMetrics:        services.NewDiskMetricsService(client),
		NetworkManagement:  services.NewNetworkManagementService(client),
		NetworkMetrics:     services.NewNetworkMetricsService(client),
		ZFSMetrics:         services.NewZFSMetricsService(client),
		BackupRestore:      services.NewBackupRestoreService(client),
		SecurityTasks:      services.NewSecurityTasksService(client),
		SecurityAutomation: services.NewSecurityAutomationService(client),
		OperationalSafety:  services.NewOperationalSafetyService(client),
		LogAudit:           services.NewLogAuditService(client),
		MomentsQueue:       services.NewMomentsQueueService(client),
	}
}
