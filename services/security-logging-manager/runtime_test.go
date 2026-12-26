package main

import (
	"testing"

	"lite-nas/shared/authtoken"
	authcontract "lite-nas/shared/contracts/auth"
	securitycontract "lite-nas/shared/contracts/securityloggingmanager"
	"lite-nas/shared/messaging"
)

func TestAuthorizeIntegrityAlert(t *testing.T) {
	tests := []struct {
		name, login, scope, subject, payload string
		want                                 bool
	}{
		{
			"own alert recovery", authcontract.IntegrityServiceLogin, securitycontract.IntegrityAlertScope,
			securitycontract.UpdateAlertStateRPCSubject, `{"event_id":"integrity_00000042","status":"normal"}`, true,
		},
		{
			"another source", authcontract.IntegrityServiceLogin, securitycontract.IntegrityAlertScope,
			securitycontract.UpdateAlertStateRPCSubject, `{"event_id":"antivirus_00000042","status":"normal"}`, false,
		},
		{
			"non-recovery transition", authcontract.IntegrityServiceLogin, securitycontract.IntegrityAlertScope,
			securitycontract.UpdateAlertStateRPCSubject, `{"event_id":"integrity_00000042","status":"active"}`, false,
		},
		{
			"no scope", authcontract.IntegrityServiceLogin, "",
			securitycontract.UpdateAlertStateRPCSubject, `{"event_id":"integrity_00000042","status":"normal"}`, false,
		},
		{
			"different login", "other-service", securitycontract.IntegrityAlertScope,
			securitycontract.UpdateAlertStateRPCSubject, `{"event_id":"integrity_00000042","status":"normal"}`, false,
		},
		{
			"read alerts", authcontract.IntegrityServiceLogin, securitycontract.IntegrityAlertScope,
			securitycontract.GetAlertsRPCSubject, `{}`, false,
		},
		{
			"own alert publication", authcontract.IntegrityServiceLogin, securitycontract.IntegrityAlertScope,
			securitycontract.AlertSubject, `{"event_id":"integrity_00000042","category":"integrity","source":"litenas-integrity"}`, true,
		},
		{
			"different source publication", authcontract.IntegrityServiceLogin, securitycontract.IntegrityAlertScope,
			securitycontract.AlertSubject, `{"event_id":"integrity_00000042","category":"integrity","source":"antivirus"}`, false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			claims := authtoken.AccessClaims{Login: test.login, Scopes: []string{test.scope}}
			envelope := messaging.Envelope{Subject: test.subject, Payload: []byte(test.payload)}
			if got := authorizeIntegrityAlert(claims, envelope); got != test.want {
				t.Fatalf("authorizeIntegrityAlert() = %v, want %v", got, test.want)
			}
		})
	}
}
