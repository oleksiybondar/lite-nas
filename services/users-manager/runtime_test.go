package main

import (
	"testing"

	contract "lite-nas/shared/contracts/usersmanager"
)

// TestValidateAccountRequestRejectsCommandShapedOperands checks the RPC boundary.
func TestValidateAccountRequestRejectsCommandShapedOperands(t *testing.T) {
	for _, request := range []any{
		contract.CreateRequest{Name: "--root", Password: "StrongPass1!"},
		contract.CreateRequest{Name: "alice", FullName: "Name:root", Password: "StrongPass1!"},
		contract.CreateRequest{Name: "alice", Password: "broken\npassword"},
		contract.RemoveRequest{Name: "root"},
		contract.GroupsRequest{Name: "alice", Groups: []string{"--sudo"}},
		contract.PasswordRequest{Name: "alice", Password: "bad\x00password"},
	} {
		if err := validateAccountRequest(request); err == nil {
			t.Fatalf("validateAccountRequest(%#v) accepted invalid input", request)
		}
	}
}
