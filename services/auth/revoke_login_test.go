package main

import (
	"encoding/json"
	"testing"

	authcontract "lite-nas/shared/contracts/auth"
	"lite-nas/shared/messaging"
	"lite-nas/shared/pamauth"
)

// TestRevokeLoginSessionsRPCHandlesValidatedRequest checks the restricted RPC.
func TestRevokeLoginSessionsRPCHandlesValidatedRequest(t *testing.T) {
	deps := authRuntimeFixture(t, pamauth.Result{})
	payload, err := json.Marshal(authcontract.RevokeLoginSessionsRequest{Username: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := handleRevokeLoginSessionsRPC(deps, messaging.Envelope{Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	if !response.OK {
		t.Fatal("valid revocation was rejected")
	}
}
