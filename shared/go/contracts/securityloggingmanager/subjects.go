package securityloggingmanager

const (
	// IntegrityAlertScope permits publishing and recovering Integrity-owned alerts.
	IntegrityAlertScope = "security-alerts.integrity.write"

	AlertSubject           = "security-alert"
	AlertOccurrenceSubject = "security-alert-occurrence"

	GetAlertsRPCSubject                     = "security-logging-manager.getAlerts"
	GetAlertRPCSubject                      = "security-logging-manager.getAlert"
	GetAlertOccurrencesRPCSubject           = "security-logging-manager.getAlertOccurrences"
	GetActiveAlertsRPCSubject               = "security-logging-manager.getActiveAlerts"
	GetUnacknowledgedActiveAlertsRPCSubject = "security-logging-manager.getUnacknowledgedActiveAlerts"
	UpdateAlertStateRPCSubject              = "security-logging-manager.updateAlertState"
	AcknowledgeAlertRPCSubject              = "security-logging-manager.acknowledgeAlert"
	MuteAlertRPCSubject                     = "security-logging-manager.muteAlert"
)
