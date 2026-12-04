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
