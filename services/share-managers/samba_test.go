package sharemanagers

import (
	"slices"
	"testing"

	"lite-nas/shared/authtoken"
	samba "lite-nas/shared/contracts/sambamanager"
)

// TestVisibleSambaInventory verifies scope and removal of private account and filesystem details.
func TestVisibleSambaInventory(t *testing.T) {
	inventory := samba.ListResponse{HostRoot: "/mnt/data", Roots: []string{"/shares"}, Users: []string{"alice", "bob"}, Shares: []samba.Share{
		{Name: "alice and bob", Path: "/shares/joint", Users: []string{"alice", "bob"}},
		{Name: "bob only", Path: "/shares/bob", Users: []string{"bob"}},
		{Name: "guest", Path: "/shares/public", Guest: true},
		{Name: "restricted guest", Path: "/shares/restricted", Users: []string{"bob"}, Guest: true},
	}}
	for _, test := range []struct {
		claims        authtoken.AccessClaims
		shares, users []string
	}{
		{authtoken.AccessClaims{Login: "alice"}, []string{"alice and bob", "guest"}, []string{"alice"}},
		{authtoken.AccessClaims{Login: "charlie"}, []string{"guest"}, nil},
		{authtoken.AccessClaims{Login: "admin", Roles: []string{"admin"}}, []string{"alice and bob", "bob only", "guest", "restricted guest"}, []string{"alice", "bob"}},
	} {
		view := visibleSambaInventory(inventory, test.claims)
		var names []string
		for _, share := range view.Shares {
			names = append(names, share.Name)
			if !sharingAdministrator(test.claims) && (share.Path != "" || containsUser(share.Users, "bob")) {
				t.Fatalf("private metadata in user inventory: %+v", share)
			}
		}
		if !slices.Equal(names, test.shares) || !slices.Equal(view.Users, test.users) {
			t.Fatalf("unexpected inventory for %s: %+v", test.claims.Login, view)
		}
	}
}

// TestMergeSambaSharesPreservesConfiguredPrecedence verifies the administrator inventory
// includes file-defined shares and uses the effective definition for a conflicting name.
func TestMergeSambaSharesPreservesConfiguredPrecedence(t *testing.T) {
	registry, err := parseSambaShares([]byte("[Documents]\npath = /shares/old\n[managed]\npath = /shares/managed\n"))
	if err != nil {
		t.Fatal(err)
	}
	configured, err := parseSambaShares([]byte("[global]\n[documents]\npath = /shares/documents\nvalid users = alice\n[photos]\npath = /shares/photos\n"))
	if err != nil {
		t.Fatal(err)
	}
	shares := mergeSambaShares(registry, configured)
	if len(shares) != 3 || shares[0].Path != "/shares/documents" || !slices.Equal(shares[0].Users, []string{"alice"}) ||
		shares[1].Name != "managed" || shares[2].Name != "photos" {
		t.Fatalf("unexpected merged inventory: %+v", shares)
	}
}
