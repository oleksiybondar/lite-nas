package sharemanagers

import (
	"bytes"
	"testing"

	nfs "lite-nas/shared/contracts/nfsmanager"
)

// TestAppendNFSExportAccess verifies the Ganesha policy generated for each client scope.
func TestAppendNFSExportAccess(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		clients  []string
		readOnly bool
		want     string
	}{
		{name: "all clients read write", want: " Access_Type = RW;\n FSAL {"},
		{name: "all clients read only", clients: []string{}, readOnly: true, want: " Access_Type = RO;\n FSAL {"},
		{name: "specified clients", clients: []string{"192.0.2.0/24", "2001:db8::1"}, want: " Access_Type = None;\n CLIENT { Clients = 192.0.2.0/24, 2001:db8::1; Access_Type = RW; }"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			config, err := appendNFSExport(nil, 10000, nfs.Export{
				Path: "/shares/photos", Pseudo: "/photos", Clients: testCase.clients, ReadOnly: testCase.readOnly,
			})
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(config, []byte(testCase.want)) {
				t.Fatalf("configuration does not contain expected access policy: %s", config)
			}
		})
	}
}
