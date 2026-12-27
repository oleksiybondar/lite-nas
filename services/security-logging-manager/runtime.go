package main

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"

	"lite-nas/shared/authtoken"
	authcontract "lite-nas/shared/contracts/auth"
	loggingcontract "lite-nas/shared/contracts/loggingmanager"
	"lite-nas/shared/loggingmanager/enum"
	"lite-nas/shared/messaging"

	sharedcontracts "lite-nas/shared/contracts"
	securityloggingmanagercontract "lite-nas/shared/contracts/securityloggingmanager"
	sharedloggingmanagernats "lite-nas/shared/loggingmanager/nats"
	sharedloggingmanagerservice "lite-nas/shared/loggingmanagerservice"
	"lite-nas/shared/roleauth"
)

const (
	packagedConfigPath = "/etc/lite-nas/security-logging-manager.conf"
	serviceName        = sharedcontracts.ServiceSecurityLoggingManager
)

// run assembles and starts the system logging-manager runtime.
func run(ctx context.Context) error {
	infra, err := sharedloggingmanagerservice.NewInfraModule(ctx, packagedConfigPath, serviceName)
	if err != nil {
		return err
	}
	defer infra.Close()

	subjects := buildNATSSubjects()
	return sharedloggingmanagerservice.Run(
		ctx,
		infra,
		subjects,
		buildAuthorizationPolicy(subjects),
		packagedConfigPath,
		"security logging manager",
	)
}

func buildNATSSubjects() sharedloggingmanagernats.Subjects {
	return sharedloggingmanagernats.Subjects{
		AlertSubject:                            securityloggingmanagercontract.AlertSubject,
		AlertOccurrenceSubject:                  securityloggingmanagercontract.AlertOccurrenceSubject,
		GetAlertsRPCSubject:                     securityloggingmanagercontract.GetAlertsRPCSubject,
		GetAlertRPCSubject:                      securityloggingmanagercontract.GetAlertRPCSubject,
		GetAlertOccurrencesRPCSubject:           securityloggingmanagercontract.GetAlertOccurrencesRPCSubject,
		GetActiveAlertsRPCSubject:               securityloggingmanagercontract.GetActiveAlertsRPCSubject,
		GetUnacknowledgedActiveAlertsRPCSubject: securityloggingmanagercontract.GetUnacknowledgedActiveAlertsRPCSubject,
		UpdateAlertStateRPCSubject:              securityloggingmanagercontract.UpdateAlertStateRPCSubject,
		AcknowledgeAlertRPCSubject:              securityloggingmanagercontract.AcknowledgeAlertRPCSubject,
		MuteAlertRPCSubject:                     securityloggingmanagercontract.MuteAlertRPCSubject,
	}
}

func buildAuthorizationPolicy(subjects sharedloggingmanagernats.Subjects) sharedloggingmanagernats.AuthorizationPolicy {
	allowedRoles := roleauth.AllowedRoles(roleauth.RequirementSecurity)

	return sharedloggingmanagernats.AuthorizationPolicy{
		AuthorizeService: authorizeIntegrityAlert,
		RPCRolesBySubject: map[string][]string{
			subjects.GetAlertsRPCSubject:                     allowedRoles,
			subjects.GetAlertRPCSubject:                      allowedRoles,
			subjects.GetAlertOccurrencesRPCSubject:           allowedRoles,
			subjects.GetActiveAlertsRPCSubject:               allowedRoles,
			subjects.GetUnacknowledgedActiveAlertsRPCSubject: allowedRoles,
			subjects.UpdateAlertStateRPCSubject:              allowedRoles,
			subjects.AcknowledgeAlertRPCSubject:              allowedRoles,
			subjects.MuteAlertRPCSubject:                     allowedRoles,
		},
		SubscriptionRolesBySubject: map[string][]string{
			subjects.AlertSubject:           allowedRoles,
			subjects.AlertOccurrenceSubject: allowedRoles,
		},
	}
}

var integrityEventID = regexp.MustCompile(`^integrity_[0-9]{8}$`)

// authorizeIntegrityAlert limits the Integrity token to creating and resolving its own alerts.
// The registered handlers still validate the complete payload before modifying state.
func authorizeIntegrityAlert(claims authtoken.AccessClaims, envelope messaging.Envelope) bool {
	if claims.Login != authcontract.IntegrityServiceLogin || !slices.Contains(claims.Scopes, securityloggingmanagercontract.IntegrityAlertScope) {
		return false
	}
	switch envelope.Subject {
	case securityloggingmanagercontract.AlertSubject:
		var input loggingcontract.AlertPayload
		return json.Unmarshal(envelope.Payload, &input) == nil &&
			input.Category == "integrity" && input.Source == sharedcontracts.ServiceLiteNASIntegrity &&
			integrityEventID.MatchString(input.EventID)
	case securityloggingmanagercontract.UpdateAlertStateRPCSubject:
		var input loggingcontract.UpdateAlertStateInput
		return json.Unmarshal(envelope.Payload, &input) == nil &&
			input.Status == enum.StatusNormal && integrityEventID.MatchString(input.EventID)
	default:
		return false
	}
}
